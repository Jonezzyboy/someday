package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxAttachmentBytes = 10 << 20

var attachmentTypes = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// saveAttachment writes a pasted image data: URL into dir and returns its markdown-relative path.
func saveAttachment(dir, dataURL string) (string, error) {
	meta, payload, ok := strings.Cut(dataURL, ",")
	mime, isBase64 := strings.CutSuffix(strings.TrimPrefix(meta, "data:"), ";base64")
	ext, allowed := attachmentTypes[mime]
	if !ok || !isBase64 || !allowed {
		return "", errors.New("only pasted PNG, JPEG, GIF or WebP images can be attached")
	}
	if base64.StdEncoding.DecodedLen(len(payload)) > maxAttachmentBytes {
		return "", errors.New("image is larger than 10 MB")
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", fmt.Errorf("decode image: %w", err)
	}
	name, err := randomHex(8)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, name+ext), data, 0o644); err != nil {
		return "", err
	}
	return "attachments/" + name + ext, nil
}

// attachmentHandler serves /attachments/<name> from the store's current folder; Base() blocks traversal.
func attachmentHandler(dir func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := strings.CutPrefix(r.URL.Path, "/attachments/")
		if !ok || name == "" || filepath.Base(name) != name {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dir(), name))
	})
}

var exportMarkerRe = regexp.MustCompile(`<!-- someday (\{.*\}) -->`)

// exportMarkdown is readable on its own and round-trips through importIdeas via a JSON comment per idea.
func exportMarkdown(ideas []Idea) ([]byte, error) {
	var b strings.Builder
	b.WriteString("# Someday\n")
	for _, idea := range ideas {
		meta, err := json.Marshal(idea)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "\n## %s\n\n`%s` · `%s`", idea.Title, idea.Kind, idea.Status)
		for _, t := range idea.Tags {
			fmt.Fprintf(&b, " · #%s", t)
		}
		if idea.Link != "" {
			fmt.Fprintf(&b, " · %s", idea.Link)
		}
		b.WriteString("\n")
		if idea.Notes != "" {
			fmt.Fprintf(&b, "\n%s\n", strings.TrimSpace(idea.Notes))
		}
		fmt.Fprintf(&b, "\n<!-- someday %s -->\n", meta)
	}
	return []byte(b.String()), nil
}

func importIdeas(name string, data []byte) ([]Idea, error) {
	if strings.EqualFold(filepath.Ext(name), ".json") {
		return decodeIdeas(data)
	}
	var ideas []Idea
	for _, m := range exportMarkerRe.FindAllSubmatch(data, -1) {
		var idea Idea
		if err := json.Unmarshal(m[1], &idea); err != nil {
			return nil, err
		}
		ideas = append(ideas, idea)
	}
	if ideas == nil {
		return nil, errors.New("no Someday ideas found in that file")
	}
	return ideas, nil
}
