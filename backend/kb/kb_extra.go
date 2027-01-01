package kb

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// ── Attachments ─────────────────────────────────────────────────────

// AttDocLine is one parsed attachment-document line: the source page number
// and its text. attachments_docs.json stores document bodies as lines[]; the
// older shape carried a flat content string.
type AttDocLine struct {
	P int    `json:"p"`
	T string `json:"t"`
}

type AttDoc struct {
	Name    string       `json:"name"`
	Content string       `json:"content"`
	Pages   []int        `json:"pages,omitempty"`
	KbPages []int        `json:"kb_pages,omitempty"`
	Lines   []AttDocLine `json:"lines,omitempty"`
}

// normalize fills Content from Lines when the data uses the lines[] shape and
// Pages from kb_pages. Both shapes stay supported: a document carrying a flat
// content string is left untouched. Without this the embedded data (107 docs,
// all lines[]) unmarshalled to an empty Content, so DocsSearch only ever
// matched attachment NAMES and the snippets came back blank (F29).
func (d *AttDoc) normalize() {
	if d.Content == "" && len(d.Lines) > 0 {
		var b strings.Builder
		for i, ln := range d.Lines {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(ln.T)
		}
		d.Content = b.String()
	}
	if len(d.Pages) == 0 && len(d.KbPages) > 0 {
		d.Pages = d.KbPages
	}
}

type AttIndex struct {
	Meta struct {
		Title string `json:"title"`
	} `json:"meta"`
	Attachments []struct {
		Name  string `json:"name"`
		Pages []int  `json:"pages"`
	} `json:"attachments"`
}

var attDocs []AttDoc
var attIndex []struct {
	Name  string `json:"name"`
	Pages []int  `json:"pages"`
}
var attRawIndex []byte
var attRawDocs []byte
var attMu sync.RWMutex

func loadAttachments() {
	rawIndex := readKB("attachments_index.json")
	rawDocs := readKB("attachments_docs.json")
	attMu.RLock()
	unchanged := attDocs != nil && bytes.Equal(rawIndex, attRawIndex) && bytes.Equal(rawDocs, attRawDocs)
	attMu.RUnlock()
	if unchanged {
		return
	}
	var idx AttIndex
	var nextIndex []struct {
		Name  string `json:"name"`
		Pages []int  `json:"pages"`
	}
	if err := json.Unmarshal(rawIndex, &idx); err == nil {
		for _, a := range idx.Attachments {
			nextIndex = append(nextIndex, struct {
				Name  string `json:"name"`
				Pages []int  `json:"pages"`
			}{a.Name, a.Pages})
		}
	}
	var docs struct {
		Docs []AttDoc `json:"docs"`
	}
	var nextDocs []AttDoc
	if err := json.Unmarshal(rawDocs, &docs); err == nil {
		nextDocs = docs.Docs
		for i := range nextDocs {
			nextDocs[i].normalize()
		}
	}
	attMu.Lock()
	attIndex = nextIndex
	attDocs = nextDocs
	attRawIndex = append([]byte(nil), rawIndex...)
	attRawDocs = append([]byte(nil), rawDocs...)
	attMu.Unlock()
}

// DocsSearch searches attachment manual full texts by keyword.
func DocsSearch(query string, limit int) ([]AttDoc, error) {
	loadAttachments()
	attMu.RLock()
	docs := append([]AttDoc(nil), attDocs...)
	attMu.RUnlock()
	terms := expandTerms(query)
	if len(terms) == 0 {
		return nil, fmt.Errorf("query is required")
	}
	var hits []AttDoc
	for _, d := range docs {
		low := strings.ToLower(d.Name + "\n" + d.Content)
		matched := 0
		for _, t := range terms {
			if strings.Contains(low, t) {
				matched++
			}
		}
		if matched == 0 {
			continue
		}
		hits = append(hits, d)
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Name < hits[j].Name })
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// AttachmentNames returns the attachment names referenced by a section.
func AttachmentNames(id string) []string {
	secs, err := Sections()
	if err != nil {
		return nil
	}
	for _, s := range secs {
		if s.ID == id {
			return s.Attachments
		}
	}
	return nil
}

// ── Images ──────────────────────────────────────────────────────────

type ImageDesc struct {
	ID   string `json:"id"`
	Desc string `json:"desc"`
	Page int    `json:"page"`
}

var imageDescs []ImageDesc
var imageDescRaw []byte
var imageMu sync.RWMutex

func loadImages() {
	raw := readKB("image_desc.json")
	imageMu.RLock()
	unchanged := imageDescs != nil && bytes.Equal(raw, imageDescRaw)
	imageMu.RUnlock()
	if unchanged {
		return
	}
	var data struct {
		Descs map[string]string `json:"descs"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return
	}
	var next []ImageDesc
	for id, desc := range data.Descs {
		next = append(next, ImageDesc{ID: id, Desc: desc})
	}
	imageMu.Lock()
	imageDescs = next
	imageDescRaw = append([]byte(nil), raw...)
	imageMu.Unlock()
}

// ImagesSearch finds images by semantic description keywords.
func ImagesSearch(query string, limit int) ([]ImageDesc, error) {
	loadImages()
	imageMu.RLock()
	images := append([]ImageDesc(nil), imageDescs...)
	imageMu.RUnlock()
	terms := expandTerms(query)
	if len(terms) == 0 {
		return nil, fmt.Errorf("query is required")
	}
	var hits []ImageDesc
	for _, im := range images {
		low := strings.ToLower(im.Desc)
		for _, t := range terms {
			if strings.Contains(low, t) {
				hits = append(hits, im)
				break
			}
		}
	}
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// ── Three-library query ──────────────────────────────────────────────

// QueryHit groups one query's hits across the three libraries.
type QueryHit struct {
	Library string `json:"library"` // main / attachments / images
	Section string `json:"section,omitempty"`
	Title   string `json:"title,omitempty"`
	Name    string `json:"name,omitempty"`
	Desc    string `json:"desc,omitempty"`
	Snippet string `json:"snippet,omitempty"`
	Pages   []int  `json:"pages,omitempty"`
}

// Query runs one keyword across main + attachments + images.
func Query(query string, limit int) ([]QueryHit, error) {
	terms := expandTerms(query)
	if len(terms) == 0 {
		return nil, fmt.Errorf("query is required")
	}
	var out []QueryHit

	// Main library.
	if hits, err := Search(query, "or", "", limit); err == nil {
		for _, h := range hits {
			out = append(out, QueryHit{
				Library: "main", Section: h.SectionID, Title: h.Title,
				Snippet: h.Snippet, Pages: h.Pages,
			})
		}
	}

	// Attachments full text.
	if docs, err := DocsSearch(query, limit); err == nil {
		for _, d := range docs {
			out = append(out, QueryHit{
				Library: "attachments", Name: d.Name,
				Snippet: snippet(d.Content, terms), Pages: d.Pages,
			})
		}
	}

	// Images semantic.
	if imgs, err := ImagesSearch(query, limit); err == nil {
		for _, im := range imgs {
			out = append(out, QueryHit{
				Library: "images", Name: im.ID, Desc: im.Desc,
			})
		}
	}
	return out, nil
}
