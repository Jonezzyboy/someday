package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Idea struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Notes    string    `json:"notes"`
	Kind     string    `json:"kind"`
	Status   string    `json:"status"`
	Tags     []string  `json:"tags"`
	Pinned   bool      `json:"pinned"`
	Priority int       `json:"priority"`
	Link     string    `json:"link"`
	Issue    string    `json:"issue"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
}

var (
	kinds    = []string{"app", "code", "bug"}
	statuses = []string{"inbox", "someday", "doing", "shipped", "dropped"}
)

type Store struct {
	mu      sync.Mutex
	path    string
	modTime time.Time
	ideas   []Idea
}

// OpenStore refuses to start on an unreadable file rather than overwrite the user's ideas with an empty list.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.ideas, s.modTime = nil, time.Time{}
		return nil
	}
	if err != nil {
		return err
	}
	ideas, err := decodeIdeas(data)
	if err != nil {
		return fmt.Errorf("parse %s: %w", s.path, err)
	}
	s.ideas = ideas
	if info, err := os.Stat(s.path); err == nil {
		s.modTime = info.ModTime()
	}
	return nil
}

// decodeIdeas reads the store's JSON, migrating the pre-status "done" flag.
func decodeIdeas(data []byte) ([]Idea, error) {
	var raw []struct {
		Idea
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	ideas := make([]Idea, len(raw))
	for i, r := range raw {
		ideas[i] = r.Idea
		if ideas[i].Status == "" {
			ideas[i].Status = "inbox"
			if r.Done {
				ideas[i].Status = "shipped"
			}
		}
		if ideas[i].Updated.IsZero() {
			ideas[i].Updated = ideas[i].Created
		}
	}
	return ideas, nil
}

// reloadIfChanged picks up a file another machine wrote through a synced folder,
// so the next save can't overwrite it with a stale list. Callers hold s.mu.
func (s *Store) reloadIfChanged() error {
	info, err := os.Stat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.ModTime().Equal(s.modTime) {
		return err
	}
	return s.load()
}

func (s *Store) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.path
}

func (s *Store) AttachmentsDir() string {
	return filepath.Join(filepath.Dir(s.Path()), "attachments")
}

func (s *Store) List() []Idea {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Non-nil so an empty store reaches the frontend as [] not null.
	return append([]Idea{}, s.ideas...)
}

func (s *Store) Reload() ([]Idea, error) {
	s.mu.Lock()
	err := s.reloadIfChanged()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.List(), nil
}

func (s *Store) Get(id string) (Idea, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadIfChanged(); err != nil {
		return Idea{}, err
	}
	i := slices.IndexFunc(s.ideas, func(x Idea) bool { return x.ID == id })
	if i < 0 {
		return Idea{}, errors.New("idea not found")
	}
	return s.ideas[i], nil
}

func (s *Store) Add(in Idea) (Idea, error) {
	if in.Status == "" {
		in.Status = "inbox"
	}
	if err := validate(&in); err != nil {
		return Idea{}, err
	}
	id, err := randomHex(8)
	if err != nil {
		return Idea{}, err
	}
	now := time.Now()
	in.ID, in.Created, in.Updated = id, now, now

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadIfChanged(); err != nil {
		return Idea{}, err
	}
	if err := s.save(append([]Idea{in}, s.ideas...)); err != nil {
		return Idea{}, err
	}
	return in, nil
}

func (s *Store) Update(in Idea) (Idea, error) {
	if err := validate(&in); err != nil {
		return Idea{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadIfChanged(); err != nil {
		return Idea{}, err
	}
	i := slices.IndexFunc(s.ideas, func(x Idea) bool { return x.ID == in.ID })
	if i < 0 {
		return Idea{}, errors.New("idea not found")
	}
	// The caller's copy is whole, so saving it over a newer one would undo that edit.
	if s.ideas[i].Updated.After(in.Updated) {
		return Idea{}, ErrChangedElsewhere
	}
	next := slices.Clone(s.ideas)
	in.Created, in.Updated = next[i].Created, time.Now()
	next[i] = in
	if err := s.save(next); err != nil {
		return Idea{}, err
	}
	s.pruneAttachments()
	return in, nil
}

var ErrChangedElsewhere = errors.New("this idea changed on another Mac; reloaded, please try again")

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadIfChanged(); err != nil {
		return err
	}
	if err := s.save(slices.DeleteFunc(slices.Clone(s.ideas), func(x Idea) bool { return x.ID == id })); err != nil {
		return err
	}
	s.pruneAttachments()
	return nil
}

// orphanAge spares fresh files: a screenshot is written the moment it is pasted, before its idea is saved.
const orphanAge = 24 * time.Hour

// pruneAttachments best-effort removes images no idea's notes reference any more. Callers hold s.mu.
func (s *Store) pruneAttachments() {
	dir := filepath.Join(filepath.Dir(s.path), "attachments")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var notes strings.Builder
	for _, i := range s.ideas {
		notes.WriteString(i.Notes)
	}
	all := notes.String()
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || e.IsDir() || time.Since(info.ModTime()) < orphanAge || strings.Contains(all, "attachments/"+e.Name()) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
}

// Import merges by ID: unknown ideas are added, known ones are replaced only when the incoming copy is newer.
func (s *Store) Import(in []Idea) (added, updated int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadIfChanged(); err != nil {
		return 0, 0, err
	}
	next := slices.Clone(s.ideas)
	for _, idea := range in {
		if idea.Status == "" {
			idea.Status = "inbox"
		}
		if err := validate(&idea); err != nil {
			return 0, 0, fmt.Errorf("%q: %w", idea.Title, err)
		}
		if idea.ID == "" {
			if idea.ID, err = randomHex(8); err != nil {
				return 0, 0, err
			}
		}
		if idea.Created.IsZero() {
			idea.Created = time.Now()
		}
		if idea.Updated.IsZero() {
			idea.Updated = idea.Created
		}
		i := slices.IndexFunc(next, func(x Idea) bool { return x.ID == idea.ID })
		switch {
		case i < 0:
			next = append(next, idea)
			added++
		case idea.Updated.After(next[i].Updated):
			next[i] = idea
			updated++
		}
	}
	slices.SortStableFunc(next, func(a, b Idea) int { return b.Created.Compare(a.Created) })
	return added, updated, s.save(next)
}

// MoveTo switches to dir/ideas.json: an existing file there wins (another machine's synced copy),
// otherwise the current ideas and attachments are copied over.
func (s *Store) MoveTo(dir string) (adopted bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	target := filepath.Join(dir, "ideas.json")
	if target == s.path {
		return false, nil
	}
	if _, err := os.Stat(target); err == nil {
		prev := s.path
		s.path = target
		if err := s.load(); err != nil {
			s.path = prev
			_ = s.load()
			return false, err
		}
		return true, nil
	}
	oldAttachments := filepath.Join(filepath.Dir(s.path), "attachments")
	s.path = target
	if err := s.save(s.ideas); err != nil {
		return false, err
	}
	return false, copyDir(oldAttachments, filepath.Join(dir, "attachments"))
}

// save writes via temp file + rename so a crash mid-write can't truncate the store.
func (s *Store) save(next []Idea) error {
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.ideas = next
	if info, err := os.Stat(s.path); err == nil {
		s.modTime = info.ModTime()
	}
	return nil
}

func validate(in *Idea) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Link = strings.TrimSpace(in.Link)
	if in.Title == "" {
		return errors.New("title is required")
	}
	if !slices.Contains(kinds, in.Kind) {
		return fmt.Errorf("unknown kind %q", in.Kind)
	}
	if !slices.Contains(statuses, in.Status) {
		return fmt.Errorf("unknown status %q", in.Status)
	}
	if in.Priority < 0 || in.Priority > 3 {
		return fmt.Errorf("priority %d out of range 0-3", in.Priority)
	}
	in.Tags = normalizeTags(in.Tags)
	return nil
}

// normalizeTags returns [] rather than nil so the frontend never sees "tags": null.
func normalizeTags(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		t = strings.Join(strings.Fields(strings.ToLower(strings.TrimLeft(strings.TrimSpace(t), "#"))), "-")
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
