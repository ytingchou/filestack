package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makePptx(t *testing.T, path string, titles []string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i, title := range titles {
		w, err := zw.Create("ppt/slides/slide" + itoa(i+1) + ".xml")
		if err != nil {
			t.Fatal(err)
		}
		xml := `<?xml version="1.0"?><p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>` +
			title + `</a:t></a:r></a:p><a:p><a:r><a:t>內文重點</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
		if _, err := w.Write([]byte(xml)); err != nil {
			t.Fatal(err)
		}
	}
	// Non-slide entries must be ignored.
	w, _ := zw.Create("ppt/presentation.xml")
	_, _ = w.Write([]byte("<p:presentation/>"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func TestPptxInfoOp(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "簡報_20261213_v3.pptx")
	makePptx(t, p, []string{"封面", "本週進度", "下週計畫"})
	res := decodeOp(t, pptxInfoOp(p))
	if res["ok"] != true || res["parseable"] != true {
		t.Fatalf("pptx should parse: %v", res)
	}
	if res["count"].(float64) != 3 {
		t.Fatalf("slide count = %v, want 3", res["count"])
	}
	slides := res["slides"].([]interface{})
	first := slides[0].(map[string]interface{})
	if first["title"] != "封面" {
		t.Fatalf("first title = %v", first["title"])
	}
	third := slides[2].(map[string]interface{})
	if third["title"] != "下週計畫" {
		t.Fatalf("third title = %v", third["title"])
	}
	// Corrupt file degrades gracefully.
	bad := filepath.Join(dir, "bad.pptx")
	_ = os.WriteFile(bad, []byte("not a zip"), 0o644)
	res = decodeOp(t, pptxInfoOp(bad))
	if res["ok"] != true || res["parseable"] != false {
		t.Fatalf("corrupt pptx should degrade: %v", res)
	}
	// Missing file errors.
	if decodeOp(t, pptxInfoOp(filepath.Join(dir, "nope.pptx")))["ok"] == true {
		t.Fatal("missing pptx should error")
	}
}

func TestExtractSlideTexts(t *testing.T) {
	texts := extractSlideTexts([]byte(
		`<a:p><a:r><a:t>標題</a:t></a:r></a:p><a:p><a:r><a:t>  </a:t></a:r><a:r><a:t>重點一</a:t></a:r></a:p>`))
	if len(texts) != 2 || texts[0] != "標題" || !strings.Contains(texts[1], "重點") {
		t.Fatalf("unexpected texts: %v", texts)
	}
}
