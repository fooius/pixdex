package main

import (
	"bytes"
	"flag"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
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
	// stdlib does not decode webp; keep dims unknown for webp unless you add x/image/webp.
	if strings.EqualFold(filepath.Ext(path), ".webp") {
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
	return filepath.ToSlash(rel)
}

func urlPath(rel string) string {
	parts := strings.Split(rel, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func scanImages(base string) ([]Item, error) {
	baseAbs, err := filepath.Abs(base)
	if err != nil {
		return nil, err
	}

	var items []Item
	err = filepath.WalkDir(baseAbs, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !isImageExt(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel := mustRel(baseAbs, p)
		w, h := tryReadDims(p)
		items = append(items, Item{
			RelPath:   rel,
			Name:      d.Name(),
			SizeBytes: info.Size(),
			Width:     w,
			Height:    h,
			ModTime:   info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Default sort: newest first (mtime desc) feels right for “quick viewer”
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].ModTime.After(items[j].ModTime)
	})

	return items, nil
}

func safeJoin(baseAbs string, relURLPath string) (string, bool) {
	// relURLPath is a URL path like "a/b.png"
	rel := path.Clean("/" + relURLPath) // ensure absolute-style for cleaning
	rel = strings.TrimPrefix(rel, "/")
	// convert to OS path
	relOS := filepath.FromSlash(rel)

	target := filepath.Join(baseAbs, relOS)
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return "", false
	}

	// Ensure target is within base
	baseAbsClean := baseAbs
	if !strings.HasSuffix(baseAbsClean, string(os.PathSeparator)) {
		baseAbsClean += string(os.PathSeparator)
	}
	if targetAbs != baseAbs && !strings.HasPrefix(targetAbs+string(os.PathSeparator), baseAbsClean) && !strings.HasPrefix(targetAbs, baseAbsClean) {
		// conservative; block anything suspicious
		return "", false
	}
	return targetAbs, true
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return
	}
	_ = cmd.Start()
}

func buildHTML(title string, baseAbs string, items []Item) string {
	var cards bytes.Buffer
	for _, it := range items {
		dim := "?"
		if it.Width > 0 && it.Height > 0 {
			dim = fmt.Sprintf("%dx%d", it.Width, it.Height)
		}
		href := "/files/" + urlPath(it.RelPath)
		fmt.Fprintf(&cards, `<div class="card" tabindex="0" data-index="%s">
  <img loading="lazy" src="%s" alt="%s">
  <div class="cap">
    <div class="name">%s</div>
    <div class="sub"><code>%s</code> • %s • %s</div>
  </div>
</div>
`,
			html.EscapeString(it.RelPath),
			href,
			html.EscapeString(it.RelPath),
			html.EscapeString(it.Name),
			html.EscapeString(it.RelPath),
			dim,
			humanBytes(it.SizeBytes),
		)
	}

	// Dark mode + click-to-zoom + keyboard nav (← → Esc / Enter)
	pageTitle := html.EscapeString(title)

	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>
:root{--bg:#fff;--fg:#111;--card:rgba(0,0,0,.05);--border:rgba(0,0,0,.15)}
body.dark{--bg:#0f1115;--fg:#e6e6e6;--card:rgba(255,255,255,.06);--border:rgba(255,255,255,.15)}
body{background:var(--bg);color:var(--fg);font-family:system-ui,-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;margin:18px;transition:background .2s ease,color .2s ease}
header{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center;gap:12px;margin-bottom:14px}
h1{font-size:18px;margin:0}
.meta{opacity:.8;font-size:13px}
button{background:var(--card);border:1px solid var(--border);color:var(--fg);padding:6px 12px;border-radius:8px;cursor:pointer}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:14px}
.card{border:1px solid var(--border);border-radius:10px;overflow:hidden;background:var(--card);cursor:pointer;outline:none}
.card:focus{box-shadow:0 0 0 2px rgba(100,150,255,.6)}
.card img{width:100%%;aspect-ratio:1/1;object-fit:contain;background:rgba(0,0,0,.08)}
.cap{padding:10px 10px 12px;font-size:12px;line-height:1.25}
.name{font-weight:600;word-break:break-word}
.sub{opacity:.85;margin-top:4px}
.sub code{font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,"Liberation Mono","Courier New",monospace;font-size:11px}
.modal{position:fixed;inset:0;background:rgba(0,0,0,.92);display:none;align-items:center;justify-content:center;z-index:999}
.modal.visible{display:flex}
.modal img{max-width:92vw;max-height:92vh}
.hint{opacity:.75;font-size:12px}
</style>
</head>
<body>
<header>
  <div>
    <h1>%s</h1>
    <div class="meta">%d image(s) • base: <code>%s</code> • <span class="hint">click/Enter to zoom • ←/→ to navigate • Esc to close</span></div>
  </div>
  <div style="display:flex;gap:10px;align-items:center">
    <button id="themeToggle" type="button">Toggle theme</button>
  </div>
</header>

<div class="grid" id="grid">
%s
</div>

<div id="modal" class="modal" aria-hidden="true">
  <img id="modalImg" alt="">
</div>

<script>
const modal = document.getElementById("modal");
const modalImg = document.getElementById("modalImg");
const cards = Array.from(document.querySelectorAll(".card"));
let currentIndex = 0;

function openModal(i){
  currentIndex = i;
  const img = cards[i].querySelector("img");
  modalImg.src = img.src;
  modal.classList.add("visible");
  modal.setAttribute("aria-hidden","false");
}
function closeModal(){
  modal.classList.remove("visible");
  modal.setAttribute("aria-hidden","true");
}
function isOpen(){ return modal.classList.contains("visible"); }

cards.forEach((card, i) => {
  card.addEventListener("click", () => openModal(i));
  card.addEventListener("keydown", (e) => {
    if (e.key === "Enter") openModal(i);
  });
});

modal.addEventListener("click", closeModal);

document.addEventListener("keydown", e => {
  if (!isOpen()) return;
  if (e.key === "Escape") { closeModal(); return; }
  if (e.key === "ArrowRight") openModal((currentIndex + 1) %% cards.length);
  if (e.key === "ArrowLeft") openModal((currentIndex - 1 + cards.length) %% cards.length);
});

// dark mode toggle + persistence
const toggle = document.getElementById("themeToggle");
const saved = localStorage.getItem("pixdex-theme");
if (saved === "dark") document.body.classList.add("dark");
toggle.onclick = () => {
  document.body.classList.toggle("dark");
  localStorage.setItem("pixdex-theme",
    document.body.classList.contains("dark") ? "dark" : "light");
};
</script>
</body>
</html>
`, pageTitle,
		pageTitle,
		len(items),
		html.EscapeString(baseAbs),
		cards.String(),
	)
}

func main() {
	var (
		dir       string
		port      int
		noOpen    bool
		writeHTML bool
		out       string
		title     string
	)

	flag.StringVar(&dir, "dir", ".", "directory to scan (default: current dir)")
	flag.StringVar(&dir, "d", ".", "directory to scan (shorthand)")
	flag.IntVar(&port, "port", 8080, "port to serve on (default: 8080)")
	flag.IntVar(&port, "p", 8080, "port to serve on (shorthand)")
	flag.BoolVar(&noOpen, "no-open", false, "do not auto-open browser")
	flag.BoolVar(&writeHTML, "html", false, "write static HTML to -out and exit (no server)")
	flag.StringVar(&out, "out", "gallery.html", "output HTML filename for -html mode")
	flag.StringVar(&title, "title", "pixdex", "page title")
	flag.Parse()

	baseAbs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dir: %v\n", err)
		os.Exit(1)
	}

	items, err := scanImages(baseAbs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scan: %v\n", err)
		os.Exit(1)
	}

	if writeHTML {
		page := buildHTML(title, baseAbs, items)
		outPath := out
		if !filepath.IsAbs(outPath) {
			outPath = filepath.Join(baseAbs, outPath)
		}
		if err := os.WriteFile(outPath, []byte(page), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "write %s: %v\n", outPath, err)
			os.Exit(1)
		}
		fmt.Println(outPath)
		return
	}

	mux := http.NewServeMux()

	// Gallery page
	page := buildHTML(title, baseAbs, items)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	})

	// Serve image files under /files/
	mux.HandleFunc("/files/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/files/")
		targetAbs, ok := safeJoin(baseAbs, rel)
		if !ok {
			http.Error(w, "bad path", http.StatusBadRequest)
			return
		}
		http.ServeFile(w, r, targetAbs)
	})

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen %s: %v\n", addr, err)
		os.Exit(1)
	}

	url := fmt.Sprintf("http://%s/", addr)
	fmt.Printf("Serving %s\n%s\n", baseAbs, url)
	if !noOpen {
		openBrowser(url)
	}

	srv := &http.Server{
		Handler: mux,
	}
	if err := srv.Serve(ln); err != nil && !strings.Contains(err.Error(), "Server closed") {
		fmt.Fprintf(os.Stderr, "serve: %v\n", err)
		os.Exit(1)
	}
}

