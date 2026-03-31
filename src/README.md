# How the index is generated

`main.go` generates the `README.md` index from curated section definitions in `sections.json`, optionally enriching titles and dates from a local clone of [golang.org/x/website](https://github.com/golang/website).

## Prerequisites

- Go 1.22+
- (Optional) A local clone of `golang/website` for live title/date lookups

## Usage

```sh
# From the repository root — uses embedded sections.json:
go run ./src -o README.md

# With content repo for live title/date extraction:
go run ./src --content /path/to/website -o README.md

# With external sections.json:
go run ./src -s src/sections.json -o README.md
```

## How it works

1. **Load sections** — Reads `sections.json` (embedded in the binary via `go:embed`, or from an external file via `-s`). This file contains all curated data: section order, labels, descriptions, article assignments, and manual descriptions.

2. **Index content** *(optional)* — If `--content` is provided, scans the `_content/` directory for articles referenced in `sections.json`. Extracts titles from YAML/JSON front matter and dates from blog post metadata. This allows the JSON to omit titles and dates for blog posts — they're looked up automatically.

3. **Generate** — Renders each section according to its format:
   - **list** — Bullet list: `- [Title](URL) - Description`
   - **blog** — Date-prefixed, sorted chronologically: `- **YYYY-MM-DD** [Title](URL) - Description`
   - **release-table** — Markdown table with Version, Date, and Post columns
   - **grouped** — Subsections with `###` headers, each containing a bullet list
   - **raw** — Pre-formatted markdown lines (used for A Tour of Go)

4. **Output** — Writes the final Markdown to the specified output path.

## Files

| File | Purpose |
|------|---------|
| `main.go` | Generator — content scanning, section rendering, CLI |
| `sections.json` | Curated section definitions — labels, descriptions, article assignments |

## Customizing sections

Edit `sections.json` to change section labels, descriptions, article assignments, or add new sections. Key fields:

- **format** — Rendering style (`list`, `blog`, `release-table`, `grouped`, `raw`)
- **items** — Array of articles with `url`, `title`, `desc`, and optional `path` for content-repo lookups
- **subsections** — For `grouped`/`raw` formats: named sub-groups with their own items or raw lines
- **separator** — Item separator string (default `" - "`, use `" — "` for em dash)
- **toc** — Set to `false` to exclude from the table of contents

For blog items, setting `path` (e.g., `"blog/go1.24"`) allows automatic title and date extraction from the content repo, so you only need to provide the manual `desc`.
