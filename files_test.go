package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveAttachmentAndServe(t *testing.T) {
	dir := t.TempDir()
	rel, err := saveAttachment(dir, "data:image/png;base64,iVBORw0KGgo=")
	if err != nil || !strings.HasPrefix(rel, "attachments/") || !strings.HasSuffix(rel, ".png") {
		t.Fatalf("rel=%q err=%v", rel, err)
	}
	for _, bad := range []string{"data:text/html;base64,PGI+", "data:image/png,raw", "nonsense"} {
		if _, err := saveAttachment(dir, bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}

	h := attachmentHandler(func() string { return dir })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/"+rel, nil))
	if rec.Code != 200 {
		t.Fatalf("serve: %d", rec.Code)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "secret"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/attachments/../secret", "/attachments/%2e%2e%2fsecret", "/other/x.png"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code == 200 {
			t.Fatalf("served %s", p)
		}
	}
}

func TestMarkdownExportRoundTrips(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	in := []Idea{
		{ID: "a", Title: "Retry helper", Notes: "```go\nfunc x() {}\n```\n<!-- trap -->", Kind: "code", Status: "someday",
			Tags: []string{"go"}, Priority: 2, Link: "~/code/x", Created: created, Updated: created},
		{ID: "b", Title: "Bug", Kind: "bug", Status: "inbox", Created: created, Updated: created},
	}
	md, err := exportMarkdown(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "## Retry helper") {
		t.Fatalf("not human readable:\n%s", md)
	}
	out, err := importIdeas("x.md", md)
	if err != nil || len(out) != 2 || out[0].Notes != in[0].Notes || out[0].Priority != 2 || out[1].ID != "b" {
		t.Fatalf("round trip: %+v err=%v", out, err)
	}
	if _, err := importIdeas("x.md", []byte("# just notes")); err == nil {
		t.Fatal("imported a file with no ideas")
	}
}

func TestImportJSONMigratesDoneFlag(t *testing.T) {
	ideas, err := importIdeas("backup.json", []byte(`[{"id":"a","title":"old","kind":"app","done":true}]`))
	if err != nil || ideas[0].Status != "shipped" {
		t.Fatalf("got %+v err=%v", ideas, err)
	}
}
