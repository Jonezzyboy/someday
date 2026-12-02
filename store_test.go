package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "ideas.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.List() == nil {
		t.Fatal("empty store listed as nil")
	}

	for _, bad := range []Idea{
		{Title: "  ", Kind: "app"},
		{Title: "x", Kind: "nope"},
		{Title: "x", Kind: "app", Status: "nope"},
		{Title: "x", Kind: "app", Priority: 4},
	} {
		if _, err := s.Add(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}

	a, err := s.Add(Idea{Title: " ideas app ", Kind: "app", Tags: []string{"#Go", "go", " Side Project ", ""}})
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != "inbox" || !slices.Equal(a.Tags, []string{"go", "side-project"}) {
		t.Fatalf("defaults/tags wrong: %+v", a)
	}
	b, _ := s.Add(Idea{Title: "flaky test", Kind: "bug"})
	b.Status, b.Pinned, b.Priority = "shipped", true, 3
	time.Sleep(time.Millisecond)
	b2, err := s.Update(b)
	if err != nil {
		t.Fatal(err)
	}
	if !b2.Updated.After(b2.Created) {
		t.Fatal("update did not bump Updated")
	}
	if _, err := s.Update(Idea{ID: "missing", Title: "x", Kind: "bug", Status: "inbox"}); err == nil {
		t.Fatal("update of missing id succeeded")
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.List()
	if len(got) != 2 || got[0].ID != b.ID || got[0].Status != "shipped" || !got[0].Pinned || got[1].Title != "ideas app" {
		t.Fatalf("unexpected after reopen: %+v", got)
	}

	if err := reopened.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	if got := reopened.List(); len(got) != 1 {
		t.Fatalf("delete left %d ideas", len(got))
	}
}

func TestOpenStoreMigratesDoneFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ideas.json")
	legacy := `[{"id":"a","title":"old","kind":"app","done":true,"created":"2026-01-01T00:00:00Z"},
	            {"id":"b","title":"open","kind":"bug","done":false,"created":"2026-01-02T00:00:00Z"}]`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got := s.List()
	if got[0].Status != "shipped" || got[1].Status != "inbox" || !got[0].Updated.Equal(got[0].Created) {
		t.Fatalf("migration wrong: %+v", got)
	}
}

func TestOpenStoreRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ideas.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("corrupt store opened")
	}
}

func TestImportMergesByIDAndRecency(t *testing.T) {
	s, _ := OpenStore(filepath.Join(t.TempDir(), "ideas.json"))
	mine, _ := s.Add(Idea{Title: "mine", Kind: "app"})

	older, newer := mine, mine
	older.Title, older.Updated = "stale copy", mine.Updated.Add(-time.Hour)
	newer.Title, newer.Updated = "fresher copy", mine.Updated.Add(time.Hour)

	added, updated, err := s.Import([]Idea{older, {Title: "brand new", Kind: "code"}})
	if err != nil || added != 1 || updated != 0 {
		t.Fatalf("first import: added=%d updated=%d err=%v", added, updated, err)
	}
	if _, updated, _ := s.Import([]Idea{newer}); updated != 1 {
		t.Fatal("newer copy not applied")
	}
	if got, _ := s.Get(mine.ID); got.Title != "fresher copy" {
		t.Fatalf("got %q", got.Title)
	}
	if _, _, err := s.Import([]Idea{{Title: "", Kind: "app"}}); err == nil {
		t.Fatal("invalid import accepted")
	}
}

func TestMoveToCopiesOrAdopts(t *testing.T) {
	root := t.TempDir()
	s, _ := OpenStore(filepath.Join(root, "a", "ideas.json"))
	if _, err := s.Add(Idea{Title: "carry me", Kind: "app"}); err != nil {
		t.Fatal(err)
	}
	if _, err := saveAttachment(s.AttachmentsDir(), "data:image/png;base64,iVBORw0KGgo="); err != nil {
		t.Fatal(err)
	}

	empty := filepath.Join(root, "b")
	if adopted, err := s.MoveTo(empty); err != nil || adopted {
		t.Fatalf("move to empty: adopted=%v err=%v", adopted, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(empty, "attachments")); len(entries) != 1 {
		t.Fatal("attachments not copied")
	}

	synced := filepath.Join(root, "c")
	other, _ := OpenStore(filepath.Join(synced, "ideas.json"))
	if _, err := other.Add(Idea{Title: "from laptop", Kind: "bug"}); err != nil {
		t.Fatal(err)
	}
	if adopted, err := s.MoveTo(synced); err != nil || !adopted {
		t.Fatalf("move to synced: adopted=%v err=%v", adopted, err)
	}
	if got := s.List(); len(got) != 1 || got[0].Title != "from laptop" {
		t.Fatalf("did not adopt existing file: %+v", got)
	}
}

func TestReloadPicksUpExternalWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ideas.json")
	s, _ := OpenStore(path)
	if _, err := s.Add(Idea{Title: "one", Kind: "app"}); err != nil {
		t.Fatal(err)
	}
	other, _ := OpenStore(path)
	time.Sleep(10 * time.Millisecond)
	if _, err := other.Add(Idea{Title: "two", Kind: "app"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Reload()
	if err != nil || len(got) != 2 {
		t.Fatalf("reload: %d ideas, err=%v", len(got), err)
	}
}

func TestWriteKeepsIdeasAnotherMachineSynced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ideas.json")
	thisMac, _ := OpenStore(path)
	otherMac, _ := OpenStore(path)
	time.Sleep(10 * time.Millisecond)
	if _, err := otherMac.Add(Idea{Title: "from the laptop", Kind: "app"}); err != nil {
		t.Fatal(err)
	}
	if _, err := thisMac.Add(Idea{Title: "from the desktop", Kind: "app"}); err != nil {
		t.Fatal(err)
	}
	reopened, _ := OpenStore(path)
	if got := reopened.List(); len(got) != 2 {
		t.Fatalf("synced idea overwritten: %+v", got)
	}
}

func TestUpdateRejectsOverwritingANewerEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ideas.json")
	laptop, _ := OpenStore(path)
	idea, _ := laptop.Add(Idea{Title: "x", Kind: "app"})
	desktop, _ := OpenStore(path)
	staleCopy, _ := desktop.Get(idea.ID)

	time.Sleep(10 * time.Millisecond)
	idea.Notes = "laptop edit"
	if _, err := laptop.Update(idea); err != nil {
		t.Fatal(err)
	}
	staleCopy.Pinned = true
	if _, err := desktop.Update(staleCopy); !errors.Is(err, ErrChangedElsewhere) {
		t.Fatalf("stale save accepted: %v", err)
	}
	fresh, _ := desktop.Get(idea.ID)
	fresh.Pinned = true
	if got, err := desktop.Update(fresh); err != nil || got.Notes != "laptop edit" {
		t.Fatalf("retry on fresh copy: %+v err=%v", got, err)
	}
}

func TestPruneAttachmentsKeepsReferencedAndFreshFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ideas.json")
	s, _ := OpenStore(path)
	dir := s.AttachmentsDir()
	kept, _ := saveAttachment(dir, "data:image/png;base64,iVBORw0KGgo=")
	orphan, _ := saveAttachment(dir, "data:image/png;base64,iVBORw0KGgo=")
	fresh, _ := saveAttachment(dir, "data:image/png;base64,iVBORw0KGgo=")
	old := time.Now().Add(-2 * orphanAge)
	for _, rel := range []string{kept, orphan} {
		if err := os.Chtimes(filepath.Join(filepath.Dir(path), rel), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Add(Idea{Title: "keeps one", Kind: "bug", Notes: "![s](" + kept + ")"}); err != nil {
		t.Fatal(err)
	}
	b, _ := s.Add(Idea{Title: "throwaway", Kind: "app"})
	if err := s.Delete(b.ID); err != nil {
		t.Fatal(err)
	}
	exists := func(rel string) bool { _, err := os.Stat(filepath.Join(filepath.Dir(path), rel)); return err == nil }
	if !exists(kept) || exists(orphan) || !exists(fresh) {
		t.Fatalf("kept=%v orphan=%v fresh=%v", exists(kept), exists(orphan), exists(fresh))
	}
}
