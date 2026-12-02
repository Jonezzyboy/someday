package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
)

type command func(store *Store, args []string, stdout, stderr io.Writer) error

// commands are the CLI subcommands; each prints JSON so scripts and agents can parse it.
var commands = map[string]command{
	"add":    runAdd,
	"list":   runList,
	"get":    runGet,
	"update": runUpdate,
	"delete": runDelete,
}

func newFlagSet(name, usage string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: someday "+name+" "+usage)
		fs.PrintDefaults()
	}
	return fs
}

// ideaFlags binds the editable fields to fs, defaulting to in's current values, and returns
// a func that applies -tags after parsing.
func ideaFlags(fs *flag.FlagSet, in *Idea) func() {
	fs.StringVar(&in.Kind, "kind", in.Kind, "app, code or bug")
	fs.StringVar(&in.Notes, "notes", in.Notes, "Markdown notes")
	fs.IntVar(&in.Priority, "priority", in.Priority, "0-3")
	fs.StringVar(&in.Link, "link", in.Link, "URL, local path or Jira key")
	fs.StringVar(&in.Status, "status", in.Status, strings.Join(statuses, ", "))
	fs.BoolVar(&in.Pinned, "pinned", in.Pinned, "pin to the top")
	tags := fs.String("tags", strings.Join(in.Tags, ","), "comma-separated tags (replaces existing)")
	return func() { in.Tags = splitList(*tags) }
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// runAdd handles `someday add [flags] <title...>`, printing the saved idea.
func runAdd(store *Store, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("add", "[flags] <title...>", stderr)
	in := Idea{Kind: "app", Status: "inbox"}
	applyTags := ideaFlags(fs, &in)
	if err := fs.Parse(args); err != nil {
		return err
	}
	applyTags()
	in.Title = strings.Join(fs.Args(), " ")
	out, err := store.Add(in)
	if err != nil {
		return err
	}
	return printJSON(stdout, out)
}

// runList handles `someday list [filters]`, printing matching ideas newest first.
func runList(store *Store, args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("list", "[filters]", stderr)
	kind := fs.String("kind", "", "comma-separated kinds to include")
	status := fs.String("status", "", "comma-separated statuses to include (default all)")
	tag := fs.String("tag", "", "comma-separated tags an idea must all have")
	query := fs.String("q", "", "case-insensitive text to find in title, notes or link")
	minPriority := fs.Int("min-priority", 0, "only ideas at or above this priority")
	pinned := fs.Bool("pinned", false, "only pinned ideas")
	limit := fs.Int("limit", 0, "maximum ideas to print (0 = all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	kinds, statuses, tags := splitList(*kind), splitList(*status), normalizeTags(splitList(*tag))
	q := strings.ToLower(*query)
	ideas := slices.DeleteFunc(store.List(), func(i Idea) bool {
		return (len(kinds) > 0 && !slices.Contains(kinds, i.Kind)) ||
			(len(statuses) > 0 && !slices.Contains(statuses, i.Status)) ||
			slices.ContainsFunc(tags, func(t string) bool { return !slices.Contains(i.Tags, t) }) ||
			(q != "" && !strings.Contains(strings.ToLower(i.Title+"\n"+i.Notes+"\n"+i.Link), q)) ||
			i.Priority < *minPriority ||
			(*pinned && !i.Pinned)
	})
	if *limit > 0 && len(ideas) > *limit {
		ideas = ideas[:*limit]
	}
	return printJSON(stdout, ideas)
}

// idArg takes the leading <id> so flags can follow it, which flag.Parse alone doesn't allow.
func idArg(name, usage string, args []string, stderr io.Writer) (string, []string, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(stderr, "usage: someday "+name+" "+usage)
		return "", nil, errors.New("idea id is required")
	}
	return args[0], args[1:], nil
}

// runGet handles `someday get <id>`.
func runGet(store *Store, args []string, stdout, stderr io.Writer) error {
	id, _, err := idArg("get", "<id>", args, stderr)
	if err != nil {
		return err
	}
	idea, err := store.Get(id)
	if err != nil {
		return err
	}
	return printJSON(stdout, idea)
}

// runUpdate handles `someday update <id> [flags]`; only the flags given change, and the result is printed.
func runUpdate(store *Store, args []string, stdout, stderr io.Writer) error {
	id, args, err := idArg("update", "<id> [flags]", args, stderr)
	if err != nil {
		return err
	}
	idea, err := store.Get(id)
	if err != nil {
		return err
	}
	fs := newFlagSet("update", "<id> [flags]", stderr)
	fs.StringVar(&idea.Title, "title", idea.Title, "title")
	applyTags := ideaFlags(fs, &idea)
	if err := fs.Parse(args); err != nil {
		return err
	}
	applyTags()
	out, err := store.Update(idea)
	if err != nil {
		return err
	}
	return printJSON(stdout, out)
}

// runDelete handles `someday delete <id>`, printing the removed idea.
func runDelete(store *Store, args []string, stdout, stderr io.Writer) error {
	id, _, err := idArg("delete", "<id>", args, stderr)
	if err != nil {
		return err
	}
	idea, err := store.Get(id)
	if err != nil {
		return err
	}
	if err := store.Delete(id); err != nil {
		return err
	}
	return printJSON(stdout, idea)
}
