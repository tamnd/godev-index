// Package main generates the godev-index README.md from curated section
// definitions (sections.json, embedded at build time) and optionally a
// local clone of golang.org/x/website for live title/date lookups.
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

//go:embed sections.json
var sectionsJSON []byte

const godevURL = "https://go.dev"

// ── Data types ──────────────────────────────────────────────────────

// Item represents a single article or resource.
type Item struct {
	Path        string `json:"path,omitempty"`         // content-repo relative path (e.g. "blog/go1.24")
	URL         string `json:"url,omitempty"`          // full URL for external links
	Title       string `json:"title,omitempty"`        // title (override or explicit)
	Desc        string `json:"desc,omitempty"`         // one-line description
	Date        string `json:"date,omitempty"`         // YYYY-MM-DD (override or fallback)
	Version     string `json:"version,omitempty"`      // release table: "Go 1.24"
	DateDisplay string `json:"date_display,omitempty"` // release table: "2025-02"
}

// SubSection is a named group (### header) within a section.
type SubSection struct {
	Label string   `json:"label"`
	Items []Item   `json:"items,omitempty"`
	Lines []string `json:"lines,omitempty"` // raw markdown lines
}

// Section is a top-level ## section of the README.
type Section struct {
	Label       string       `json:"label"`
	Desc        string       `json:"description,omitempty"`
	Format      string       `json:"format"`                           // list|blog|release-table|grouped|raw
	TOC         *bool        `json:"toc,omitempty"`                    // in table-of-contents? (default true)
	Sep         string       `json:"separator,omitempty"`              // " - " (default) or " — "
	SpaceHeader bool         `json:"space_after_sub_header,omitempty"` // blank line after ### headers
	Items       []Item       `json:"items,omitempty"`
	Subs        []SubSection `json:"subsections,omitempty"`
	Lines       []string     `json:"lines,omitempty"` // raw format: section-level lines
	Footer      string       `json:"footer,omitempty"`
}

func (s *Section) inTOC() bool    { return s.TOC == nil || *s.TOC }
func (s *Section) separator() string {
	if s.Sep != "" {
		return s.Sep
	}
	return " - "
}

// Config is the top-level structure of sections.json.
type Config struct {
	Title    string    `json:"title"`
	Intro    string    `json:"intro"`
	Sections []Section `json:"sections"`
}

// ── Content metadata ────────────────────────────────────────────────

type meta struct {
	Title string
	Date  string
}

var (
	reYAMLTitle = regexp.MustCompile(`(?m)^title:\s*["']?(.+?)["']?\s*$`)
	reYAMLDate  = regexp.MustCompile(`(?m)^date:\s*["']?(\d{4}-\d{1,2}-\d{1,2})`)
	reLinkTitle = regexp.MustCompile(`(?m)^linkTitle:\s*["']?(.+?)["']?\s*$`)
	reJSONMeta  = regexp.MustCompile(`(?s)<!--\{(.*?)\}-->`)
)

func readMeta(base, path string) meta {
	for _, c := range []string{path + ".md", filepath.Join(path, "index.md"), path} {
		data, err := os.ReadFile(filepath.Join(base, c))
		if err != nil {
			continue
		}
		return parseMeta(string(data), c)
	}
	return meta{}
}

func parseMeta(content, fpath string) meta {
	var m meta
	// YAML front matter
	if strings.HasPrefix(content, "---") {
		if i := strings.Index(content[3:], "---"); i > 0 {
			fm := content[3 : 3+i]
			if match := reYAMLTitle.FindStringSubmatch(fm); match != nil {
				m.Title = match[1]
			} else if match := reLinkTitle.FindStringSubmatch(fm); match != nil {
				m.Title = match[1]
			}
			if match := reYAMLDate.FindStringSubmatch(fm); match != nil {
				m.Date = match[1]
			}
			return m
		}
	}
	// HTML comment JSON
	if match := reJSONMeta.FindStringSubmatch(content); match != nil {
		var obj map[string]any
		if json.Unmarshal([]byte("{"+match[1]+"}"), &obj) == nil {
			if t, ok := obj["Title"].(string); ok {
				m.Title = t
			}
		}
		return m
	}
	// Slide / article — title is the first non-empty, non-comment line
	if strings.HasSuffix(fpath, ".slide") || strings.HasSuffix(fpath, ".article") {
		for _, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !strings.HasPrefix(line, "#") {
				m.Title = line
				return m
			}
		}
	}
	return m
}

func buildIndex(contentDir string, cfg Config) map[string]meta {
	idx := make(map[string]meta)
	if contentDir == "" {
		return idx
	}
	base := filepath.Join(contentDir, "_content")
	if fi, err := os.Stat(base); err != nil || !fi.IsDir() {
		base = contentDir
	}
	paths := map[string]bool{}
	add := func(items []Item) {
		for _, it := range items {
			if it.Path != "" {
				paths[it.Path] = true
			}
		}
	}
	for i := range cfg.Sections {
		add(cfg.Sections[i].Items)
		for j := range cfg.Sections[i].Subs {
			add(cfg.Sections[i].Subs[j].Items)
		}
	}
	for p := range paths {
		if m := readMeta(base, p); m.Title != "" || m.Date != "" {
			idx[p] = m
		}
	}
	return idx
}

// ── Item helpers ────────────────────────────────────────────────────

func (it Item) resolveURL() string {
	if it.URL != "" {
		return it.URL
	}
	if it.Path != "" {
		return godevURL + "/" + it.Path
	}
	return ""
}

func (it Item) resolveTitle(idx map[string]meta) string {
	if it.Title != "" {
		return it.Title
	}
	if m, ok := idx[it.Path]; ok && m.Title != "" {
		return m.Title
	}
	return it.Path
}

func (it Item) resolveDate(idx map[string]meta) string {
	if it.Date != "" {
		return it.Date
	}
	if m, ok := idx[it.Path]; ok {
		return m.Date
	}
	return ""
}

// ── Generation ──────────────────────────────────────────────────────

var (
	reAnchorClean = regexp.MustCompile(`[^a-z0-9\s-]`)
	reAnchorSpace = regexp.MustCompile(`\s+`)
)

func anchor(label string) string {
	a := strings.ToLower(label)
	a = reAnchorClean.ReplaceAllString(a, "")
	a = strings.TrimSpace(a)
	a = strings.ReplaceAll(a, " ", "-")
	return a
}

func generate(cfg Config, idx map[string]meta, commit string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s\n\n%s\n\n", cfg.Title, cfg.Intro)
	if commit != "" {
		short := commit
		if len(short) > 7 {
			short = short[:7]
		}
		fmt.Fprintf(&b,
			"> Generated from [golang/website](https://github.com/golang/website) at commit [`%s`](https://github.com/golang/website/commit/%s).\n\n",
			short, commit)
	}

	// Table of contents
	b.WriteString("## Contents\n\n")
	for i := range cfg.Sections {
		if cfg.Sections[i].inTOC() {
			fmt.Fprintf(&b, "- [%s](#%s)\n", cfg.Sections[i].Label, anchor(cfg.Sections[i].Label))
		}
	}
	b.WriteString("\n")

	// Sections
	for i := range cfg.Sections {
		sec := &cfg.Sections[i]
		fmt.Fprintf(&b, "## %s\n\n", sec.Label)
		if sec.Desc != "" {
			fmt.Fprintf(&b, "%s\n\n", sec.Desc)
		}
		switch sec.Format {
		case "list":
			writeList(&b, sec.Items, idx, sec.separator())
		case "blog":
			writeBlog(&b, sec.Items, idx, sec.separator())
		case "release-table":
			writeTable(&b, sec.Items, idx)
		case "grouped":
			writeGrouped(&b, sec, idx)
		case "raw":
			writeRaw(&b, sec)
		}
		if sec.Footer != "" {
			fmt.Fprintf(&b, "%s\n\n", sec.Footer)
		}
	}

	return b.String()
}

func fmtItem(it Item, idx map[string]meta, sep string) string {
	u, t := it.resolveURL(), it.resolveTitle(idx)
	if it.Desc != "" {
		return fmt.Sprintf("- [%s](%s)%s%s", t, u, sep, it.Desc)
	}
	return fmt.Sprintf("- [%s](%s)", t, u)
}

func fmtBlogItem(it Item, idx map[string]meta, sep string) string {
	u, t, d := it.resolveURL(), it.resolveTitle(idx), it.resolveDate(idx)
	if it.Desc != "" {
		return fmt.Sprintf("- **%s** [%s](%s)%s%s", d, t, u, sep, it.Desc)
	}
	return fmt.Sprintf("- **%s** [%s](%s)", d, t, u)
}

func writeList(b *strings.Builder, items []Item, idx map[string]meta, sep string) {
	for _, it := range items {
		fmt.Fprintln(b, fmtItem(it, idx, sep))
	}
	b.WriteByte('\n')
}

func padDate(d string) string {
	parts := strings.SplitN(d, "-", 3)
	if len(parts) == 3 {
		for i := 1; i < 3; i++ {
			if len(parts[i]) == 1 {
				parts[i] = "0" + parts[i]
			}
		}
		return strings.Join(parts, "-")
	}
	return d
}

func writeBlog(b *strings.Builder, items []Item, idx map[string]meta, sep string) {
	sorted := make([]Item, len(items))
	copy(sorted, items)
	sort.SliceStable(sorted, func(i, j int) bool {
		return padDate(sorted[i].resolveDate(idx)) < padDate(sorted[j].resolveDate(idx))
	})
	for _, it := range sorted {
		fmt.Fprintln(b, fmtBlogItem(it, idx, sep))
	}
	b.WriteByte('\n')
}

func writeTable(b *strings.Builder, items []Item, idx map[string]meta) {
	fmt.Fprintln(b, "| Version | Date | Post |")
	fmt.Fprintln(b, "|---------|------|------|")
	for _, it := range items {
		fmt.Fprintf(b, "| %s | %s | [%s](%s) |\n",
			it.Version, it.DateDisplay, it.resolveTitle(idx), it.resolveURL())
	}
	b.WriteByte('\n')
}

func writeGrouped(b *strings.Builder, sec *Section, idx map[string]meta) {
	sep := sec.separator()
	for _, sub := range sec.Subs {
		fmt.Fprintf(b, "### %s\n", sub.Label)
		if sec.SpaceHeader {
			b.WriteByte('\n')
		}
		for _, it := range sub.Items {
			fmt.Fprintln(b, fmtItem(it, idx, sep))
		}
		for _, line := range sub.Lines {
			fmt.Fprintln(b, line)
		}
		b.WriteByte('\n')
	}
}

func writeRaw(b *strings.Builder, sec *Section) {
	for _, line := range sec.Lines {
		fmt.Fprintln(b, line)
	}
	for _, sub := range sec.Subs {
		fmt.Fprintf(b, "### %s\n", sub.Label)
		for _, line := range sub.Lines {
			fmt.Fprintln(b, line)
		}
		b.WriteByte('\n')
	}
}

// ── CLI ─────────────────────────────────────────────────────────────

func main() {
	contentDir := flag.String("content", "", "path to golang.org/x/website repository")
	output := flag.String("o", "README.md", "output file path")
	sectionsPath := flag.String("s", "", "path to sections.json (default: embedded)")
	commitFlag := flag.String("commit", "", "commit hash of the source repo (shown in README)")
	flag.Parse()
	if *contentDir == "" && flag.NArg() > 0 {
		*contentDir = flag.Arg(0)
	}

	data := sectionsJSON
	if *sectionsPath != "" {
		var err error
		if data, err = os.ReadFile(*sectionsPath); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "error parsing sections: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Loaded %d sections\n", len(cfg.Sections))

	// Auto-detect commit from content repo
	commit := *commitFlag
	if commit == "" && *contentDir != "" {
		if head, err := os.ReadFile(filepath.Join(*contentDir, ".git", "HEAD")); err == nil {
			ref := strings.TrimSpace(string(head))
			if strings.HasPrefix(ref, "ref: ") {
				if hash, err := os.ReadFile(filepath.Join(*contentDir, ".git", ref[5:])); err == nil {
					commit = strings.TrimSpace(string(hash))
				}
			} else {
				commit = ref
			}
		}
	}

	idx := buildIndex(*contentDir, cfg)
	if len(idx) > 0 {
		fmt.Fprintf(os.Stderr, "Indexed %d content files\n", len(idx))
	}

	out := generate(cfg, idx, commit)
	if err := os.WriteFile(*output, []byte(out), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Written %s: %d lines\n", *output, strings.Count(out, "\n")+1)
}
