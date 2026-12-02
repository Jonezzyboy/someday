package main

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"testing"
)

func TestRunAdd(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "ideas.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runAdd(s, []string{"-kind", "bug", "-tags", "go,CLI", "-priority", "2", "-notes", "line1\nline2", "flaky", "test"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var got Idea
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "flaky test" || got.Kind != "bug" || got.Priority != 2 || got.Notes != "line1\nline2" || !slices.Equal(got.Tags, []string{"cli", "go"}) || got.ID == "" {
		t.Fatalf("unexpected idea: %+v", got)
	}
	if len(s.List()) != 1 {
		t.Fatal("idea not stored")
	}
	if err := runAdd(s, nil, io.Discard, io.Discard); err == nil {
		t.Fatal("accepted empty title")
	}
}

func runJSON[T any](t *testing.T, s *Store, cmd string, args ...string) T {
	t.Helper()
	var out bytes.Buffer
	if err := commands[cmd](s, args, &out, io.Discard); err != nil {
		t.Fatalf("%s %v: %v", cmd, args, err)
	}
	var v T
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCLIListGetUpdateDelete(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "ideas.json"))
	if err != nil {
		t.Fatal(err)
	}
	bug := runJSON[Idea](t, s, "add", "-kind", "bug", "-tags", "go,cli", "-priority", "2", "flaky test")
	runJSON[Idea](t, s, "add", "-tags", "go", "-notes", "uses Wails", "desktop app")
	runJSON[Idea](t, s, "add", "-status", "someday", "-kind", "code", "snippet")

	titles := func(args ...string) []string {
		var out []string
		for _, i := range runJSON[[]Idea](t, s, "list", args...) {
			out = append(out, i.Title)
		}
		return out
	}
	for _, c := range []struct {
		args []string
		want []string
	}{
		{nil, []string{"snippet", "desktop app", "flaky test"}},
		{[]string{"-tag", "go"}, []string{"desktop app", "flaky test"}},
		{[]string{"-tag", "go,CLI"}, []string{"flaky test"}},
		{[]string{"-kind", "app,code"}, []string{"snippet", "desktop app"}},
		{[]string{"-status", "inbox"}, []string{"desktop app", "flaky test"}},
		{[]string{"-q", "WAILS"}, []string{"desktop app"}},
		{[]string{"-min-priority", "1"}, []string{"flaky test"}},
		{[]string{"-limit", "1"}, []string{"snippet"}},
		{[]string{"-pinned"}, nil},
	} {
		if got := titles(c.args...); !slices.Equal(got, c.want) {
			t.Errorf("list %v = %v, want %v", c.args, got, c.want)
		}
	}

	got := runJSON[Idea](t, s, "update", bug.ID, "-status", "doing", "-pinned")
	if got.Status != "doing" || !got.Pinned || got.Title != "flaky test" || got.Priority != 2 || !slices.Equal(got.Tags, []string{"cli", "go"}) {
		t.Fatalf("update changed more than asked: %+v", got)
	}
	if got := runJSON[Idea](t, s, "get", bug.ID); got.Status != "doing" {
		t.Fatalf("get after update: %+v", got)
	}
	if err := runUpdate(s, []string{bug.ID, "-status", "nope"}, io.Discard, io.Discard); err == nil {
		t.Fatal("accepted unknown status")
	}

	runJSON[Idea](t, s, "delete", bug.ID)
	if err := runGet(s, []string{bug.ID}, io.Discard, io.Discard); err == nil {
		t.Fatal("deleted idea still found")
	}
	if err := runDelete(s, []string{bug.ID}, io.Discard, io.Discard); err == nil {
		t.Fatal("deleting a missing idea succeeded")
	}
	if err := runGet(s, nil, io.Discard, io.Discard); err == nil {
		t.Fatal("get accepted no id")
	}
}
