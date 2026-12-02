package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLinkTarget(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		link, site, want string
		isPath, fails    bool
	}{
		{link: "https://github.com/a/b", want: "https://github.com/a/b"},
		{link: "DEV-123", site: "https://x.atlassian.net/", want: "https://x.atlassian.net/browse/DEV-123"},
		{link: "DEV-123", fails: true},
		{link: dir, want: dir, isPath: true},
		{link: "/no/such/path", fails: true},
		{link: "", fails: true},
	}
	for _, c := range cases {
		got, isPath, err := linkTarget(c.link, c.site)
		if (err != nil) != c.fails || got != c.want || isPath != c.isPath {
			t.Errorf("%q: got %q path=%v err=%v", c.link, got, isPath, err)
		}
	}
}

func TestGhIssueArgs(t *testing.T) {
	args, dir, err := ghIssueArgs(Idea{Title: "t", Link: "https://github.com/owner/repo.git"})
	if err != nil || dir != "" || !slices.Contains(args, "owner/repo") {
		t.Fatalf("url: args=%v dir=%q err=%v", args, dir, err)
	}
	args, _, _ = ghIssueArgs(Idea{Title: "t", Link: "https://github.com/owner/repo/issues/3"})
	if !slices.Contains(args, "owner/repo") {
		t.Fatalf("deep url: %v", args)
	}
	local := t.TempDir()
	if _, dir, err := ghIssueArgs(Idea{Title: "t", Link: local}); err != nil || dir != local {
		t.Fatalf("local: dir=%q err=%v", dir, err)
	}
	if _, _, err := ghIssueArgs(Idea{Title: "t"}); err == nil {
		t.Fatal("no link accepted")
	}
}

func TestJiraPayload(t *testing.T) {
	raw, err := jiraPayload(Idea{Title: "Fix it", Notes: "first\n\nsecond", Tags: []string{"go"}}, "DEV", "Task")
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Fields struct {
			Project     struct{ Key string }
			Summary     string
			Labels      []string
			Description struct{ Content []any }
		}
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	f := p.Fields
	if f.Project.Key != "DEV" || f.Summary != "Fix it" || len(f.Description.Content) != 2 || f.Labels[0] != "go" {
		t.Fatalf("payload: %s", raw)
	}
	if raw, _ := jiraPayload(Idea{Title: "x"}, "DEV", "Task"); strings.Contains(string(raw), "description") {
		t.Fatal("empty notes produced a description")
	}
}

func TestOpenArgsOnlyOpensPlainFolders(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "Evil.app")
	script := filepath.Join(dir, "setup.command")
	if err := os.Mkdir(app, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := openArgs(dir); !slices.Equal(got, []string{dir}) {
		t.Fatalf("folder: %v", got)
	}
	for _, p := range []string{app, script} {
		if got := openArgs(p); got[0] != "-R" {
			t.Fatalf("%s would be launched: %v", p, got)
		}
	}
}

func TestJiraRefusesPlainHTTP(t *testing.T) {
	s := Settings{JiraSite: "http://acme.atlassian.net", JiraEmail: "me@example.com", JiraProject: "DEV", JiraIssueType: "Task"}
	if _, err := createJiraIssue(Idea{Title: "x"}, s, "token"); err == nil {
		t.Fatal("token would be sent over http")
	}
}

func TestIssueTextDropsLocalScreenshots(t *testing.T) {
	idea := Idea{Title: "x", Notes: "Crash:\n\n![screenshot](attachments/ab12.png)\n\n[docs](https://example.com)"}
	if body := issueBody(idea); strings.Contains(body, "attachments/") || !strings.Contains(body, "https://example.com") {
		t.Fatalf("github body: %s", body)
	}
	if raw, _ := jiraPayload(idea, "DEV", "Task"); strings.Contains(string(raw), "attachments/") {
		t.Fatalf("jira payload: %s", raw)
	}
}
