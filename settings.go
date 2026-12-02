package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Settings struct {
	DataDir       string `json:"dataDir"`
	JiraSite      string `json:"jiraSite"`
	JiraEmail     string `json:"jiraEmail"`
	JiraProject   string `json:"jiraProject"`
	JiraIssueType string `json:"jiraIssueType"`
}

const keychainService = "someday-jira"

func settingsPath(configDir string) string {
	return filepath.Join(configDir, "someday", "settings.json")
}

func loadSettings(configDir string) (Settings, error) {
	s := Settings{DataDir: filepath.Join(configDir, "someday"), JiraIssueType: "Task"}
	data, err := os.ReadFile(settingsPath(configDir))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(data, &s)
}

func saveSettings(configDir string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath(configDir)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(settingsPath(configDir), data, 0o600)
}

// shortcut: `security -w <token>` puts the token on argv for the life of the call; move to the Security framework via cgo if that matters.
func setJiraToken(account, token string) error {
	out, err := exec.Command("/usr/bin/security", "add-generic-password", "-U", "-s", keychainService, "-a", account, "-w", token).CombinedOutput()
	if err != nil {
		return errors.New("keychain: " + strings.TrimSpace(string(out)))
	}
	return nil
}

func jiraToken(account string) string {
	out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", keychainService, "-a", account, "-w").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
