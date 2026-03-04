package main

import (
	"bytes"
	"encoding/hex"
	"flag"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	// webp decode is not in stdlib; we handle webp by skipping dimension read unless you add a decoder.
)

type Item struct {
	RelPath   string
	Name      string
	SizeBytes int64
	Width     int
	Height    int
	ModTime   time.Time
}

func isImageExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n >= div*unit && exp < 6 {
		div *= unit
		exp++
	}
	value := float64(n) / float64(div)
	suffix := []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}[exp]
	if value >= 10 {
		return fmt.Sprintf("%.0f %s", value, suffix)
	}
	return fmt.Sprintf("%.1f %s", value, suffix)
}

func tryReadDims(path string) (w, h int) {
	ext := strings.ToLower(filepath.Ext(path))
	// stdlib does not decode webp; skip dims for webp unless you add x/image/webp.
	if ext == ".webp" {
		return 0, 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func mustRel(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return target
	}
	// HTML uses forward slashes
	return filepath.ToSlash(rel)
}

func urlPath(rel string) string {
	// rel already uses /; we need to URL-encode segments safely but keep slashes.
	parts := strings.Split(rel, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func stableID(s string) string {
	// small stable id for anchors
	b := []byte(s)
	if len(b) > 32 {
		b = b[:32]
	}
	buf := make([]byte, 16)
	copy(buf, b)
	return hex.EncodeToString(buf)
}

func main() {
	dir := flag.String("dir", ".", "directory containing images")
	out := flag.String("out", "gallery.html", "output HTML file path")
	title := flag.String("title", "Image Gallery", "HTML title")
	recursive := flag.Bool("r", false, "recurse into subdirectories")
	sortBy := flag.String("sort", "name", "sort by: name|mtime|size")
	desc := flag.Bool("desc", false, "sort descending")
	flag.Parse()

	base, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "abs dir: %v\n", err)
		os.Exit(1)
	}

	var items []Item

	walkFn := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if !*recursive && path != base {
				return fs.SkipDir
			}
			return nil
		}
		if !isImageExt(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel := mustRel(base, path)
		w, h := tryReadDims(path)
		items = append(items, Item{
			RelPath:   rel,
			Name:      d.Name(),
			SizeBytes: info.Size(),
			Width:     w,
			Height:    h,
			ModTime:   info.ModTime(),
		})
		return nil
	}

	if err := filepath.WalkDir(base, walkFn); err != nil {
		fmt.Fprintf(os.Stderr, "walk: %v\n", err)
		os.Exit(1)
	}

	// sort
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		less := false
		switch *sortBy {
		case "mtime":
			less = a.ModTime.Before(b.ModTime)
		case "size":
			less = a.SizeBytes < b.SizeBytes
		default:
			less = strings.ToLower(a.RelPath) < strings.ToLower(b.RelPath)
		}
		if *desc {
			return !less
		}
		return less
	})

	var buf bytes.Buffer
	write := func(s string, args ...any) {
		_, _ = fmt.Fprintf(&buf, s, args...)
	}

	write(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
  :root { color-scheme: light dark; }
  body { font-family: system-ui, -apple-system, Segoe UI, Roboto, Helvetica, Arial, sans-serif; margin: 18px; }
  header { display:flex; flex-wrap:wrap; align-items:baseline; justify-content:space-between; gap:12px; margin-bottom: 14px; }
  h1 { font-size: 20px; margin: 0; }
  .meta { opacity: 0.8; font-size: 13px; }
  .grid { display:grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 14px; }
  .card { border: 1px solid rgba(127,127,127,0.35); border-radius: 10px; overflow: hidden; background: rgba(127,127,127,0.06); }
  .card a { color: inherit; text-decoration: none; display:block; }
  .thumb { width: 100%%; aspect-ratio: 1 / 1; object-fit: contain; background: rgba(0,0,0,0.08); }
  .cap { padding: 10px 10px 12px; font-size: 12px; line-height: 1.25; }
  .name { font-weight: 600; word-break: break-word; }
  .sub { opacity: 0.85; margin-top: 4px; }
  .sub code { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace; font-size: 11px; }
</style>
</head>
<body>
<header>
  <h1>%s</h1>
  <div class="meta">%d image(s) • base: <code>%s</code></div>
</header>
<div class="grid">
`, html.EscapeString(*title), html.EscapeString(*title), len(items), html.EscapeString(base))

	for _, it := range items {
		dim := "?"
		if it.Width > 0 && it.Height > 0 {
			dim = fmt.Sprintf("%dx%d", it.Width, it.Height)
		}
		href := urlPath(it.RelPath)
		id := stableID(it.RelPath)
		write(`<div class="card" id="%s">
  <a href="%s">
    <img class="thumb" loading="lazy" src="%s" alt="%s">
    <div class="cap">
      <div class="name">%s</div>
      <div class="sub"><code>%s</code> • %s • %s</div>
    </div>
  </a>
</div>
`, id,
			href, href,
			html.EscapeString(it.RelPath),
			html.EscapeString(it.Name),
			html.EscapeString(it.RelPath),
			dim,
			humanBytes(it.SizeBytes),
			html.EscapeString(it.ModTime.Format("2006-01-02 15:04")),
		)
	}

	write(`</div>
</body>
</html>
`)

	// write output
	outPath := *out
	if !filepath.IsAbs(outPath) {
		outPath = filepath.Join(base, outPath)
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", outPath, err)
		os.Exit(1)
	}

	// Print path for headless use
	_, _ = io.WriteString(os.Stdout, outPath+"\n")
}
