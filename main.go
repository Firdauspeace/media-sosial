// Artz Post Hub: pelancar Windows kecil.
// Menyajikan index.html, style.css dan app.js dari dalam exe pada 127.0.0.1
// dan membuka tetingkap Chrome/Edge (mod app) dengan profil khas supaya log masuk kekal.
package main

import (
	"embed"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed index.html style.css app.js icon.png
var assets embed.FS

// Port tetap supaya draf dalam localStorage (terikat pada alamat) kekal antara sesi.
const port = "47831"
const base = "http://127.0.0.1:" + port + "/"

const heartbeat = `<script>setInterval(function(){fetch('/__ping').catch(function(){})},20000)</script></body>`

var lastSeen atomic.Int64

var types = map[string]string{
	"index.html": "text/html; charset=utf-8",
	"style.css":  "text/css; charset=utf-8",
	"app.js":     "text/javascript; charset=utf-8",
	"icon.png":   "image/png",
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/__ping", func(w http.ResponseWriter, r *http.Request) {
		lastSeen.Store(time.Now().Unix())
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		ct, ok := types[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := assets.ReadFile(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if name == "index.html" {
			b = []byte(strings.Replace(string(b), "</body>", heartbeat, 1))
		}
		lastSeen.Store(time.Now().Unix())
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
	return mux
}

func exists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func findBrowser() string {
	if p := os.Getenv("ARTZ_BROWSER"); p != "" {
		return p
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		d := os.Getenv(env)
		if d == "" {
			continue
		}
		for _, rel := range []string{
			"Google/Chrome/Application/chrome.exe",
			"Microsoft/Edge/Application/msedge.exe",
		} {
			if p := filepath.Join(d, filepath.FromSlash(rel)); exists(p) {
				return p
			}
		}
	}
	for _, n := range []string{"chrome", "msedge", "google-chrome", "chromium"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func profileDir() string {
	d := os.Getenv("LOCALAPPDATA")
	if d == "" {
		if c, err := os.UserCacheDir(); err == nil {
			d = c
		} else {
			d = os.TempDir()
		}
	}
	return filepath.Join(d, "ArtzPostHub", "profil")
}

func browserCmd(browser string) *exec.Cmd {
	return exec.Command(browser, "--app="+base, "--user-data-dir="+profileDir(),
		"--no-first-run", "--no-default-browser-check", "--window-size=1280,900")
}

func openDefault() {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", base)
	case "darwin":
		c = exec.Command("open", base)
	default:
		c = exec.Command("xdg-open", base)
	}
	c.Start()
}

// Sudah ada salinan Post Hub yang berjalan pada port itu?
func alreadyRunning() bool {
	cl := http.Client{Timeout: 2 * time.Second}
	resp, err := cl.Get(base)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return strings.Contains(string(b), "Artz Post Hub")
}

func main() {
	browser := findBrowser()
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		if alreadyRunning() {
			if browser != "" {
				browserCmd(browser).Start()
			} else {
				openDefault()
			}
			return
		}
		fail("Port " + port + " sedang digunakan oleh program lain. Tutup program itu dan cuba lagi.")
		return
	}
	go http.Serve(ln, handler())
	lastSeen.Store(time.Now().Unix())

	if browser != "" {
		// Menunggu sehingga tetingkap ditutup, kemudian keluar.
		if err := browserCmd(browser).Run(); err != nil {
			fail("Tidak dapat membuka pelayar: " + err.Error())
		}
		return
	}

	// Tiada Chrome/Edge: buka pelayar lalai dan keluar apabila tiada aktiviti 3 minit.
	openDefault()
	for range time.Tick(30 * time.Second) {
		if time.Since(time.Unix(lastSeen.Load(), 0)) > 3*time.Minute {
			return
		}
	}
}
