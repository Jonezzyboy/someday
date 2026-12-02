package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx       context.Context
	store     *Store
	configDir string
	trayIcon  []byte

	mu       sync.Mutex
	settings Settings

	issueMu sync.Mutex
}

type SettingsView struct {
	Settings
	HasJiraToken bool `json:"hasJiraToken"`
}

type SettingsInput struct {
	Settings
	JiraToken string `json:"jiraToken"`
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	startTray(a.trayIcon, a.onTray, a.capture)
	a.refreshTray()
}

func (a *App) onTray(action int, ideaID string) {
	switch action {
	case trayShow, trayOpenIdea:
		runtime.Show(a.ctx)
		runtime.WindowShow(a.ctx)
		runtime.WindowUnminimise(a.ctx)
		if action == trayOpenIdea {
			runtime.EventsEmit(a.ctx, "open-idea", ideaID)
		}
	case trayQuit:
		runtime.Quit(a.ctx)
	}
}

// capture saves from the native panel, which runs on the main thread: the emit goes
// to a goroutine because Wails dispatches it back onto that same thread.
func (a *App) capture(title, notes, kind string) error {
	if _, err := a.Add(Idea{Title: title, Notes: notes, Kind: kind}); err != nil {
		return err
	}
	go runtime.EventsEmit(a.ctx, "ideas-changed")
	return nil
}

// refreshTray lists pinned then newest open ideas in the menu bar.
func (a *App) refreshTray() {
	var open []Idea
	for _, i := range a.store.List() {
		if i.Status == "inbox" || i.Status == "someday" || i.Status == "doing" {
			open = append(open, i)
		}
	}
	slices.SortStableFunc(open, func(x, y Idea) int {
		if x.Pinned != y.Pinned {
			if x.Pinned {
				return -1
			}
			return 1
		}
		return y.Updated.Compare(x.Updated)
	})
	setTrayIdeas(open[:min(len(open), 5)])
}

func (a *App) List() []Idea { return a.store.List() }

func (a *App) Reload() ([]Idea, error) {
	ideas, err := a.store.Reload()
	if err == nil {
		a.refreshTray()
	}
	return ideas, err
}

func (a *App) Add(in Idea) (Idea, error) {
	out, err := a.store.Add(in)
	a.refreshTray()
	return out, err
}

func (a *App) Update(in Idea) (Idea, error) {
	out, err := a.store.Update(in)
	a.refreshTray()
	return out, err
}

func (a *App) Delete(id string) error {
	err := a.store.Delete(id)
	a.refreshTray()
	return err
}

func (a *App) OpenLink(link string) error {
	target, isPath, err := linkTarget(link, a.currentSettings().JiraSite)
	if err != nil {
		return err
	}
	if isPath {
		return exec.Command("/usr/bin/open", openArgs(target)...).Run()
	}
	runtime.BrowserOpenURL(a.ctx, target)
	return nil
}

func (a *App) CreateGitHubIssue(id string) (Idea, error) {
	return a.createIssue(id, createGitHubIssue)
}

func (a *App) CreateJiraIssue(id string) (Idea, error) {
	s := a.currentSettings()
	return a.createIssue(id, func(idea Idea) (string, error) {
		return createJiraIssue(idea, s, jiraToken(s.JiraEmail))
	})
}

// createIssue is serialised so a double press sees the first issue instead of filing a second.
func (a *App) createIssue(id string, create func(Idea) (string, error)) (Idea, error) {
	a.issueMu.Lock()
	defer a.issueMu.Unlock()
	idea, err := a.store.Get(id)
	if err != nil {
		return Idea{}, err
	}
	if idea.Issue != "" {
		return Idea{}, fmt.Errorf("already tracked at %s", idea.Issue)
	}
	if idea.Issue, err = create(idea); err != nil {
		return Idea{}, err
	}
	if idea.Status == "inbox" || idea.Status == "someday" {
		idea.Status = "doing"
	}
	return a.Update(idea)
}

func (a *App) SaveAttachment(dataURL string) (string, error) {
	return saveAttachment(a.store.AttachmentsDir(), dataURL)
}

// Export returns the written path, or "" when the dialog is cancelled.
func (a *App) Export() (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		DefaultFilename: "Someday.md",
		Filters: []runtime.FileFilter{
			{DisplayName: "Markdown (*.md)", Pattern: "*.md"},
			{DisplayName: "JSON (*.json)", Pattern: "*.json"},
		},
	})
	if err != nil || path == "" {
		return "", err
	}
	ideas := a.store.List()
	var data []byte
	if strings.EqualFold(filepath.Ext(path), ".json") {
		data, err = json.MarshalIndent(ideas, "", "  ")
	} else {
		data, err = exportMarkdown(ideas)
	}
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o644)
}

// Import returns a human summary, or "" when the dialog is cancelled.
func (a *App) Import() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Filters: []runtime.FileFilter{{DisplayName: "Someday export (*.md, *.json)", Pattern: "*.md;*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	ideas, err := importIdeas(path, data)
	if err != nil {
		return "", err
	}
	added, updated, err := a.store.Import(ideas)
	a.refreshTray()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Imported %d new, %d updated", added, updated), nil
}

func (a *App) currentSettings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

func (a *App) GetSettings() SettingsView {
	s := a.currentSettings()
	s.DataDir = filepath.Dir(a.store.Path())
	return SettingsView{Settings: s, HasJiraToken: s.JiraEmail != "" && jiraToken(s.JiraEmail) != ""}
}

// SaveSettings keeps the stored Jira token when the input leaves it blank.
func (a *App) SaveSettings(in SettingsInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := in.Settings
	next.DataDir = a.settings.DataDir
	next.JiraSite = strings.TrimRight(strings.TrimSpace(next.JiraSite), "/")
	next.JiraEmail = strings.TrimSpace(next.JiraEmail)
	next.JiraProject = strings.ToUpper(strings.TrimSpace(next.JiraProject))
	if next.JiraIssueType = strings.TrimSpace(next.JiraIssueType); next.JiraIssueType == "" {
		next.JiraIssueType = "Task"
	}
	if token := strings.TrimSpace(in.JiraToken); token != "" {
		if next.JiraEmail == "" {
			return errors.New("enter your Jira email before the token")
		}
		if err := setJiraToken(next.JiraEmail, token); err != nil {
			return err
		}
	}
	if err := saveSettings(a.configDir, next); err != nil {
		return err
	}
	a.settings = next
	return nil
}

// ChooseDataDir returns a summary of the switch, or "" when the dialog is cancelled.
func (a *App) ChooseDataDir() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "Choose a folder for your ideas (iCloud Drive, Dropbox, a git repo…)",
		CanCreateDirectories: true,
	})
	if err != nil || dir == "" {
		return "", err
	}
	adopted, err := a.store.MoveTo(dir)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	a.settings.DataDir = dir
	err = saveSettings(a.configDir, a.settings)
	a.mu.Unlock()
	a.refreshTray()
	if err != nil {
		return "", err
	}
	if adopted {
		return "Opened the ideas already in " + dir, nil
	}
	return "Moved your ideas to " + dir, nil
}
