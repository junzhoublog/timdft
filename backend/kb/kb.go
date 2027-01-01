// Package kb embeds the telecom installation & maintenance knowledge base
// (274-page survey/delivery/fault library + 83 attachment manuals + 375 image
// semantic descriptions) and exposes keyword search, section reads and
// three-library queries. Pure data + logic, no terminal dependency.
//
// Data layering: the embedded JSONs are the shipping baseline. On first use
// they are materialized into <dataDir>/kb/ (see SetDataDir), and from then on
// the disk copy is authoritative — external updates drop new JSONs there and
// take effect without recompiling the binary.
package kb

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

//go:embed kb_data.json
var kbDataJSON []byte

//go:embed attachments_index.json
var attachmentsIndexJSON []byte

//go:embed attachments_docs.json
var attachmentsDocsJSON []byte

//go:embed images_index.json
var imagesIndexJSON []byte

//go:embed image_desc.json
var imageDescJSON []byte

//go:embed synonyms.json
var synonymsJSON []byte

// kbFiles maps the six data file names to their embedded baselines.
var kbFiles = map[string][]byte{
	"kb_data.json":           kbDataJSON,
	"attachments_index.json": attachmentsIndexJSON,
	"attachments_docs.json":  attachmentsDocsJSON,
	"images_index.json":      imagesIndexJSON,
	"image_desc.json":        imageDescJSON,
	"synonyms.json":          synonymsJSON,
}

// dataDir is the runtime knowledge-base directory (disk layer). Empty means
// "embedded only" (tests, or the app before SetDataDir).
var (
	dataMu   sync.Mutex
	dataDir  string
	material bool // materialize the baseline into dataDir on first use
)

// SetDataDir points the package at its runtime directory. On first use (or
// when a file is missing) the embedded baseline is materialized there; the
// disk copy is then authoritative. Passing an empty dir returns to
// embedded-only mode. Safe to call once at startup.
func SetDataDir(dir string) {
	dataMu.Lock()
	defer dataMu.Unlock()
	dataDir = dir
	material = dir != ""
}

// readKB returns the raw bytes of one knowledge-base file: the disk copy
// when present, otherwise the embedded baseline (materializing first when
// a data dir is set).
// readKB returns the raw bytes of one knowledge-base file.
// Embedded is the source of truth (always present, survives disk deletion);
// the disk copy is an override layer for the update chain (new JSON dropped
// before the next rebuild takes effect).
func readKB(name string) []byte {
	if b, ok := kbFiles[name]; ok {
		dataMu.Lock()
		dir := dataDir
		dataMu.Unlock()
		if dir != "" {
			p := filepath.Join(dir, name)
			if b2, err := os.ReadFile(p); err == nil {
				// Disk has content — use it if it differs from embedded AND is
				// valid JSON. A truncated/corrupt disk copy (interrupted write)
				// must not break retrieval: fall back to the embedded baseline.
				if string(b2) != string(b) && json.Valid(b2) {
					return b2
				}
			}
		}
		return b
	}
	return nil
}

// KBVersion returns the loaded library's build marker (meta.built) and the
// effective layer ("disk" / "embedded") — shown in settings for update
// visibility.
func KBVersion() (built string, layer string) {
	var data KBData
	if err := json.Unmarshal(readKB("kb_data.json"), &data); err == nil {
		if v, ok := data.Meta["built"].(string); ok {
			built = v
		}
	}
	dataMu.Lock()
	dir := dataDir
	dataMu.Unlock()
	if dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "kb_data.json")); err == nil {
			return built, "disk"
		}
	}
	return built, "embedded"
}

// ── Main library ─────────────────────────────────────────────────────

type Line struct {
	P int    `json:"p"`
	T string `json:"t"`
}

type Subsection struct {
	ID          string   `json:"id"`
	Chapter     string   `json:"chapter"`
	Title       string   `json:"title"`
	Pages       []int    `json:"pages"`
	Lines       []Line   `json:"lines"`
	Attachments []string `json:"attachments"`
}

type Chapter struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Pages       []int        `json:"pages"`
	Subsections []Subsection `json:"subsections"`
}

type KBData struct {
	Meta     map[string]any `json:"meta"`
	Chapters []Chapter      `json:"chapters"`
}

type Section struct {
	ID          string   `json:"id"`
	Chapter     string   `json:"chapter"`
	ChapterID   string   `json:"chapter_id"`
	Title       string   `json:"title"`
	Pages       []int    `json:"pages"`
	Text        string   `json:"text"` // full section text, one line per row
	Attachments []string `json:"attachments"`
}

// loaded is an immutable snapshot. Every Load checks the effective raw JSON so
// a valid disk override can replace it without restarting the application.
var loaded *KBData
var loadedRaw []byte
var loadedMu sync.RWMutex

// Load parses the effective main library and refreshes only changed content.
func Load() error {
	raw := readKB("kb_data.json")
	loadedMu.RLock()
	unchanged := loaded != nil && bytes.Equal(raw, loadedRaw)
	loadedMu.RUnlock()
	if unchanged {
		return nil
	}
	var data KBData
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("parse kb_data.json: %w", err)
	}
	loadedMu.Lock()
	loaded = &data
	loadedRaw = append([]byte(nil), raw...)
	loadedMu.Unlock()
	return nil
}

// Sections returns every subsection as a flat searchable record.
func Sections() ([]Section, error) {
	if err := Load(); err != nil {
		return nil, err
	}
	loadedMu.RLock()
	data := loaded
	loadedMu.RUnlock()
	var out []Section
	for _, ch := range data.Chapters {
		for _, ss := range ch.Subsections {
			var b strings.Builder
			for _, ln := range ss.Lines {
				b.WriteString(ln.T)
				b.WriteByte('\n')
			}
			out = append(out, Section{
				ID: ss.ID, Chapter: ss.Chapter, ChapterID: ch.ID,
				Title: ss.Title, Pages: ss.Pages,
				Text: b.String(), Attachments: ss.Attachments,
			})
		}
	}
	return out, nil
}

// Show returns one section's full text by id ("13-05" or chapter "13").
func Show(id string) (Section, error) {
	secs, err := Sections()
	if err != nil {
		return Section{}, err
	}
	if len(secs) == 0 {
		return Section{}, fmt.Errorf("knowledge base empty")
	}
	// Whole-chapter read: id is a two-digit chapter number.
	if len(id) == 2 {
		var b strings.Builder
		for _, s := range secs {
			if s.ChapterID == id {
				b.WriteString(fmt.Sprintf("【%s】%s\n", s.Title, s.Text))
			}
		}
		if b.Len() == 0 {
			return Section{}, fmt.Errorf("chapter %s not found", id)
		}
		s := Section{ID: id, Title: "整章", Text: b.String()}
		return s, nil
	}
	for _, s := range secs {
		if s.ID == id {
			s.Pages = cleanPages(s.Pages)
			return s, nil
		}
	}
	return Section{}, fmt.Errorf("section %s not found", id)
}

// cleanPages normalizes a missing page range ([0,0]) to nil so MCP/JSON 输出
// 不再出现误导性的「[0,0]」（F5：页码缺失而非第 0 页）。
func cleanPages(p []int) []int {
	if len(p) == 2 && p[0] == 0 && p[1] == 0 {
		return nil
	}
	return p
}

// ── Synonyms ─────────────────────────────────────────────────────────

var synonymIndex = map[string][]string{}
var synonymRaw []byte
var synonymMu sync.RWMutex

func loadSynonyms() {
	raw := readKB("synonyms.json")
	synonymMu.RLock()
	unchanged := synonymIndex != nil && bytes.Equal(raw, synonymRaw)
	synonymMu.RUnlock()
	if unchanged {
		return
	}
	var syn map[string][]string
	if err := json.Unmarshal(raw, &syn); err != nil {
		return
	}
	synonymMu.Lock()
	synonymIndex = syn
	synonymRaw = append([]byte(nil), raw...)
	synonymMu.Unlock()
}

// expandTermGroups keeps each original term's synonyms in one OR group, so AND
// search requires every user-supplied concept, not every possible synonym.
func expandTermGroups(query string) [][]string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	loadSynonyms()
	synonymMu.RLock()
	defer synonymMu.RUnlock()
	var groups [][]string
	for _, term := range strings.Fields(q) {
		group := []string{}
		seen := map[string]bool{}
		add := func(value string) {
			value = strings.TrimSpace(value)
			if value != "" && !seen[value] {
				seen[value] = true
				group = append(group, value)
			}
		}
		add(term)
		for _, words := range synonymIndex {
			for _, word := range words {
				if strings.Contains(strings.ToLower(term), strings.ToLower(word)) || strings.Contains(strings.ToLower(word), strings.ToLower(term)) {
					for _, variant := range words {
						add(variant)
					}
					break
				}
			}
		}
		groups = append(groups, group)
	}
	return groups
}

func flattenTermGroups(groups [][]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, group := range groups {
		for _, term := range group {
			if !seen[term] {
				seen[term] = true
				out = append(out, term)
			}
		}
	}
	return out
}

func expandTerms(query string) []string {
	return flattenTermGroups(expandTermGroups(query))
}

// ── Search ───────────────────────────────────────────────────────────

// SearchHit is one search result.
type SearchHit struct {
	SectionID string `json:"section_id"`
	Chapter   string `json:"chapter"`
	Title     string `json:"title"`
	Pages     []int  `json:"pages"`
	Snippet   string `json:"snippet"`
	Matched   int    `json:"matched"` // number of query terms matched
}

// Search runs a keyword search over the main library.
//   - mode "and" (default): every term must appear somewhere in the section
//   - mode "or": any term matches
//   - chapter: optional chapter id ("13") or title fragment filter
func Search(query, mode, chapter string, limit int) ([]SearchHit, error) {
	secs, err := Sections()
	if err != nil {
		return nil, err
	}
	groups := expandTermGroups(query)
	terms := flattenTermGroups(groups)
	if len(terms) == 0 {
		return nil, fmt.Errorf("query is required")
	}
	hits := []SearchHit{}
	for _, s := range secs {
		if chapter != "" && !strings.Contains(strings.ToLower(s.Chapter+s.ChapterID+s.Title), strings.ToLower(chapter)) {
			continue
		}
		low := strings.ToLower(s.Title + "\n" + s.Text)
		matched := 0
		matchedGroups := 0
		for _, group := range groups {
			groupMatched := false
			for _, t := range group {
				if strings.Contains(low, t) {
					matched++
					groupMatched = true
				}
			}
			if groupMatched {
				matchedGroups++
			}
		}
		ok := false
		if strings.EqualFold(mode, "or") {
			ok = matchedGroups > 0
		} else {
			ok = matchedGroups == len(groups)
		}
		if !ok {
			continue
		}
		hits = append(hits, SearchHit{
			SectionID: s.ID, Chapter: s.Chapter, Title: s.Title,
			Pages: cleanPages(s.Pages), Matched: matched, Snippet: snippet(s.Text, terms),
		})
	}
	// F4：多关键词 AND 在自然短语下容易 0 命中（如「FTTR-B 收编」），
	// 未显式指定 or 时按 OR 重试一次，避免用户误以为知识库没有该主题。
	if len(hits) == 0 && !strings.EqualFold(mode, "or") && len(terms) > 1 {
		return Search(query, "or", chapter, limit)
	}
	// Rank: more matched terms first, then shorter sections (denser match).
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Matched != hits[j].Matched {
			return hits[i].Matched > hits[j].Matched
		}
		return len(hits[i].Snippet) < len(hits[j].Snippet)
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// snippet returns the first lines containing any term, capped at ~180 chars.
func snippet(text string, terms []string) string {
	var b strings.Builder
	for _, ln := range strings.Split(text, "\n") {
		low := strings.ToLower(ln)
		for _, t := range terms {
			if strings.Contains(low, t) {
				b.WriteString(ln)
				b.WriteByte('\n')
				break
			}
		}
		if b.Len() > 180 {
			break
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
