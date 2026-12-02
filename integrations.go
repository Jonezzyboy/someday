package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	jiraKeyRe    = regexp.MustCompile(`^[A-Z][A-Z0-9]+-\d+$`)
	githubRepoRe = regexp.MustCompile(`^https?://github\.com/([\w.-]+/[\w.-]+?)(?:\.git)?(?:/.*)?$`)
)

// linkTarget resolves an idea's link to a URL to open in the browser, or a local path to open in Finder.
func linkTarget(link, jiraSite string) (target string, isPath bool, err error) {
	switch {
	case link == "":
		return "", false, errors.New("no link set")
	case strings.HasPrefix(link, "http://"), strings.HasPrefix(link, "https://"):
		return link, false, nil
	case jiraKeyRe.MatchString(link):
		if jiraSite == "" {
			return "", false, errors.New("set your Jira site in Settings to open " + link)
		}
		return strings.TrimRight(jiraSite, "/") + "/browse/" + link, false, nil
	}
	path := expandHome(link)
	if _, err := os.Stat(path); err != nil {
		return "", false, fmt.Errorf("link %q is not a URL, Jira key or existing path", link)
	}
	return path, true, nil
}

// openArgs opens plain folders but only reveals everything else in Finder:
// `open` would launch an .app or run a .command script.
func openArgs(path string) []string {
	if info, err := os.Stat(path); err == nil && info.IsDir() && filepath.Ext(path) == "" {
		return []string{path}
	}
	return []string{"-R", path}
}

func expandHome(p string) string {
	if rest, ok := strings.CutPrefix(p, "~"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return p
}

// GUI apps launched from Finder get a bare PATH, so look where Homebrew puts gh too.
func findGh() (string, error) {
	if p, err := exec.LookPath("gh"); err == nil {
		return p, nil
	}
	for _, p := range []string{"/opt/homebrew/bin/gh", "/usr/local/bin/gh"} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("GitHub CLI (gh) not found; install it and run `gh auth login`")
}

// ghIssueArgs picks the repo from a github.com link, or runs inside a local checkout so gh infers it.
func ghIssueArgs(idea Idea) (args []string, dir string, err error) {
	args = []string{"issue", "create", "--title", idea.Title, "--body", issueBody(idea)}
	if m := githubRepoRe.FindStringSubmatch(idea.Link); m != nil {
		return append(args, "--repo", m[1]), "", nil
	}
	if idea.Link != "" {
		path := expandHome(idea.Link)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return args, path, nil
		}
	}
	return nil, "", errors.New("link the idea to a GitHub repo URL or a local checkout first")
}

var attachmentRefRe = regexp.MustCompile(`!\[[^\]]*\]\(attachments/[^)\s]+\)`)

// shareableNotes swaps local screenshot links, which GitHub and Jira can't reach, for a plain note.
func shareableNotes(notes string) string {
	return attachmentRefRe.ReplaceAllString(notes, "(screenshot kept in Someday)")
}

func issueBody(idea Idea) string {
	body := shareableNotes(idea.Notes)
	if len(idea.Tags) > 0 {
		body += "\n\nTags: " + strings.Join(idea.Tags, ", ")
	}
	return strings.TrimSpace(body + "\n\n_Captured in Someday._")
}

func createGitHubIssue(idea Idea) (string, error) {
	gh, err := findGh()
	if err != nil {
		return "", err
	}
	args, dir, err := ghIssueArgs(idea)
	if err != nil {
		return "", err
	}
	cmd := exec.Command(gh, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin", "GH_PROMPT_DISABLED=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("gh: %s", strings.TrimSpace(stderr.String()))
	}
	lines := strings.Fields(string(out))
	if len(lines) == 0 {
		return "", errors.New("gh returned no issue URL")
	}
	return lines[len(lines)-1], nil
}

func jiraPayload(idea Idea, project, issueType string) ([]byte, error) {
	var content []map[string]any
	for _, para := range strings.Split(strings.TrimSpace(shareableNotes(idea.Notes)), "\n\n") {
		if para = strings.TrimSpace(para); para != "" {
			content = append(content, map[string]any{
				"type":    "paragraph",
				"content": []map[string]any{{"type": "text", "text": para}},
			})
		}
	}
	fields := map[string]any{
		"project":   map[string]string{"key": project},
		"summary":   idea.Title,
		"issuetype": map[string]string{"name": issueType},
		"labels":    append([]string{}, idea.Tags...),
	}
	if content != nil {
		fields["description"] = map[string]any{"type": "doc", "version": 1, "content": content}
	}
	return json.Marshal(map[string]any{"fields": fields})
}

func createJiraIssue(idea Idea, s Settings, token string) (string, error) {
	if s.JiraSite == "" || s.JiraEmail == "" || s.JiraProject == "" || token == "" {
		return "", errors.New("fill in the Jira site, email, project and API token in Settings")
	}
	body, err := jiraPayload(idea, s.JiraProject, s.JiraIssueType)
	if err != nil {
		return "", err
	}
	site := strings.TrimRight(s.JiraSite, "/")
	// Basic auth carries the API token, so never send it over plain http.
	if u, err := url.ParseRequestURI(site); err != nil || u.Scheme != "https" {
		return "", fmt.Errorf("jira site %q must be an https:// URL", s.JiraSite)
	}
	req, err := http.NewRequest(http.MethodPost, site+"/rest/api/3/issue", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(s.JiraEmail, token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("jira %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}
	var created struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || created.Key == "" {
		return "", errors.New("jira returned no issue key")
	}
	return site + "/browse/" + created.Key, nil
}
