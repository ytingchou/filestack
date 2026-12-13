package main

// 簡報差異摘要: parse .pptx (a zip) slide titles for version comparison.
// Best-effort text extraction from slide XML <a:t> nodes; any failure
// degrades gracefully to size/date comparison in the UI.

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type pptxSlide struct {
	N     int      `json:"n"`
	Title string   `json:"title"`
	Texts []string `json:"texts,omitempty"`
}

var slideNameRe = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

// extractSlideTexts pulls <a:t> text runs from slide XML in order.
func extractSlideTexts(data []byte) []string {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	texts := []string{}
	inT := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break // best effort: return what we have
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inT = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			}
		case xml.CharData:
			if inT {
				s := strings.TrimSpace(string(t))
				if s != "" {
					texts = append(texts, s)
				}
			}
		}
	}
	return texts
}

func pptxInfoOp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return errJSON("%s", friendlyErr(err, path))
	}
	r, err := zip.OpenReader(path)
	if err != nil {
		return okJSON(map[string]interface{}{
			"ok": true, "parseable": false, "size": info.Size(),
			"mtime": info.ModTime().UnixMilli(),
			"error": "無法解析 pptx（可能損壞或非標準格式）"})
	}
	defer r.Close()
	type slideFile struct {
		n int
		f *zip.File
	}
	var files []slideFile
	for _, f := range r.File {
		if m := slideNameRe.FindStringSubmatch(f.Name); m != nil {
			n, _ := strconv.Atoi(m[1])
			files = append(files, slideFile{n, f})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].n < files[j].n })
	slides := []pptxSlide{}
	for _, sf := range files {
		rc, err := sf.f.Open()
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(rc, 4<<20))
		rc.Close()
		texts := extractSlideTexts(data)
		title := ""
		if len(texts) > 0 {
			title = texts[0]
		}
		if len(texts) > 12 {
			texts = texts[:12]
		}
		slides = append(slides, pptxSlide{N: sf.n, Title: title, Texts: texts})
	}
	return okJSON(map[string]interface{}{
		"ok": true, "parseable": true, "size": info.Size(),
		"mtime": info.ModTime().UnixMilli(),
		"count": len(slides), "slides": slides})
}
