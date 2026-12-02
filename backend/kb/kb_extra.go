package kb

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ── Attachments ─────────────────────────────────────────────────────

type AttDoc struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Pages   []int  `json:"pages,omitempty"`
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

func loadAttachments() {
	if attDocs != nil {
		return
	}
	var idx AttIndex
	if err := json.Unmarshal(readKB("attachments_index.json"), &idx); err == nil {
		for _, a := range idx.Attachments {
			attIndex = append(attIndex, struct {
				Name  string `json:"name"`
				Pages []int  `json:"pages"`
			}{a.Name, a.Pages})
		}
	}
	var docs struct {
		Docs []AttDoc `json:"docs"`
	}
	if err := json.Unmarshal(readKB("attachments_docs.json"), &docs); err == nil {
		attDocs = docs.Docs
	}
}

// DocsSearch searches attachment manual full texts by keyword.
func DocsSearch(query string, limit int) ([]AttDoc, error) {
	loadAttachments()
	terms := expandTerms(query)
	if len(terms) == 0 {
		return nil, fmt.Errorf("query is required")
	}
	var hits []AttDoc
	for _, d := range attDocs {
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
	ID    string `json:"id"`
	Desc  string `json:"desc"`
	Page  int    `json:"page"`
}

var imageDescs []ImageDesc

func loadImages() {
	if imageDescs != nil {
		return
	}
	var data struct {
		Descs map[string]string `json:"descs"`
	}
	if err := json.Unmarshal(readKB("image_desc.json"), &data); err != nil {
		return
	}
	for id, desc := range data.Descs {
		imageDescs = append(imageDescs, ImageDesc{ID: id, Desc: desc})
	}
}

// ImagesSearch finds images by semantic description keywords.
func ImagesSearch(query string, limit int) ([]ImageDesc, error) {
	loadImages()
	terms := expandTerms(query)
	if len(terms) == 0 {
		return nil, fmt.Errorf("query is required")
	}
	var hits []ImageDesc
	for _, im := range imageDescs {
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
	Library  string   `json:"library"` // main / attachments / images
	Section  string   `json:"section,omitempty"`
	Title    string   `json:"title,omitempty"`
	Name     string   `json:"name,omitempty"`
	Desc     string   `json:"desc,omitempty"`
	Snippet  string   `json:"snippet,omitempty"`
	Pages    []int    `json:"pages,omitempty"`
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
