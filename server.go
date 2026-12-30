// JobSonar: local server behind the app window.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web/app.html web/pdf.min.js web/pdf.worker.min.js web/jszip.min.js web/icono.png web/icono.ico
var web embed.FS

var clis = map[string]string{"gemini": "agy", "chatgpt": "codex", "claude": "claude"}

const prompt = "Lee el archivo peticion.txt de esta carpeta y haz exactamente lo que pide. Responde solo con lo que pide."

// External links and window.open go to the person's own browser, not to a new app window.
const linkScript = `<script>(function(){const T="__TOKEN__";const go=u=>{fetch("/api/abrir",{method:"POST",headers:{"X-Token":T},body:String(u)})};
document.addEventListener("click",e=>{const a=e.target.closest&&e.target.closest('a[href]');if(a&&/^https?:/i.test(a.href)&&a.origin!==location.origin){e.preventDefault();go(a.href)}},true);
window.open=u=>{if(u)go(new URL(u,location.href).href);return null}})();</script>`

type job struct {
	ia       string
	started  time.Time
	cancel   context.CancelFunc
	done     chan struct{}
	out, err bytes.Buffer
	code     int
}

type app struct {
	dir, host, token string
	mu               sync.Mutex
	job              *job
	seen             atomic.Int64 // last request from the page (Linux)
}

func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func findCli(ia string) string {
	name := clis[ia]
	if name == "" {
		return ""
	}
	if p := os.Getenv("JOB_SONAR_" + strings.ToUpper(name)); p != "" {
		return p
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, p := range fallbackPaths(name) {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func cliArgs(ia string) []string {
	switch ia {
	case "gemini": // accept-edits: shell commands still need approval, so headless mode denies them.
		return []string{"-p", prompt, "--output-format", "json", "--mode", "accept-edits", "--sandbox", "--disable-slash-commands", "--print-timeout", "10m"}
	case "chatgpt":
		return []string{"exec", "--skip-git-repo-check", "--sandbox", "read-only", "-c", "web_search=live", prompt}
	}
	return []string{"-p", prompt, "--output-format", "json", "--allowedTools", "WebSearch,WebFetch"}
}

func (a *app) work() string { return filepath.Join(a.dir, "trabajo") }

func (a *app) start(ia, request string) error {
	exe := findCli(ia)
	if exe == "" {
		return errors.New("No encuentro la herramienta de " + ia + " en este equipo. Instálala y vuelve a abrir JobSonar.")
	}
	if err := os.WriteFile(filepath.Join(a.work(), "peticion.txt"), []byte(request), 0o600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 11*time.Minute)
	j := &job{ia: ia, started: time.Now(), cancel: cancel, done: make(chan struct{})}
	cmd := command(ctx, exe, cliArgs(ia))
	cmd.Dir = a.work()
	cmd.Stdout, cmd.Stderr = &j.out, &j.err
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	a.job = j
	go func() {
		cmd.Wait()
		j.code = cmd.ProcessState.ExitCode()
		cancel()
		close(j.done)
	}()
	return nil
}

func running(j *job) bool {
	if j == nil {
		return false
	}
	select {
	case <-j.done:
		return false
	default:
		return true
	}
}

func (a *app) stop() {
	a.mu.Lock()
	j := a.job
	a.job = nil
	a.mu.Unlock()
	if running(j) {
		j.cancel()
		<-j.done
	}
}

func (a *app) state() map[string]any {
	j := a.job
	if j == nil {
		return map[string]any{"estado": "libre"}
	}
	if running(j) {
		return map[string]any{"estado": "buscando", "segundos": int(time.Since(j.started).Seconds()), "ia": j.ia}
	}
	a.job = nil
	out, errs := j.out.String(), j.err.String()
	log := "exit " + itoa(j.code) + "\r\n--- salida ---\r\n" + out + "\r\n--- avisos ---\r\n" + errs
	os.WriteFile(filepath.Join(a.work(), "ultimo-resultado.txt"), []byte(log), 0o600)
	return map[string]any{"estado": "terminado", "codigo": j.code, "salida": out, "avisos": errs, "ia": j.ia}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Host != a.host { // DNS rebinding
		reply(w, 403, map[string]string{"error": "host"})
		return
	}
	files := map[string][2]string{
		"/pdf.min.js": {"pdf.min.js", "text/javascript"}, "/pdf.worker.min.js": {"pdf.worker.min.js", "text/javascript"},
		"/jszip.min.js": {"jszip.min.js", "text/javascript"}, "/icono.png": {"icono.png", "image/png"}, "/favicon.ico": {"icono.ico", "image/x-icon"},
	}
	if f, ok := files[r.URL.Path]; ok {
		b, _ := web.ReadFile("web/" + f[0])
		w.Header().Set("Content-Type", f[1])
		w.Write(b)
		return
	}
	if r.URL.Path == "/" {
		b, _ := web.ReadFile("web/app.html")
		html := strings.Replace(string(b), "<head>", "<head>"+linkScript, 1)
		if !strings.Contains(string(b), "<head>") {
			html = strings.Replace(string(b), "<title>", linkScript+"<title>", 1)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, strings.ReplaceAll(html, "__TOKEN__", a.token))
		return
	}
	if r.URL.Path == "/api/adios" { // closing the window already ends the program
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.Header.Get("X-Token") != a.token {
		reply(w, 403, map[string]string{"error": "Recarga la ventana."})
		return
	}
	a.seen.Store(time.Now().UnixNano())
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	if err != nil {
		reply(w, 413, map[string]string{"error": "Demasiado grande."})
		return
	}
	// Outside the lock: it takes a while and touches no data.
	if r.Method == "POST" && r.URL.Path == "/api/comprobar" {
		var links []string
		if json.Unmarshal(body, &links) != nil || len(links) > 80 {
			reply(w, 400, map[string]string{"error": "enlaces"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		reply(w, 200, checkAds(ctx, links))
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	ok := map[string]bool{"ok": true}
	ia := r.URL.Query().Get("ia")
	data := filepath.Join(a.dir, "datos.json")
	fail := func(err error) { reply(w, 500, map[string]string{"error": err.Error()}) }
	switch r.Method + " " + r.URL.Path {
	case "GET /api/datos":
		b, err := os.ReadFile(data)
		if errors.Is(err, os.ErrNotExist) {
			b = []byte("{}")
		} else if err != nil {
			fail(err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(b)
	case "POST /api/datos":
		err := os.WriteFile(data+".tmp", body, 0o600)
		if err == nil {
			err = os.Rename(data+".tmp", data)
		}
		if err != nil {
			fail(err)
			return
		}
		reply(w, 200, ok)
	case "POST /api/exportar":
		b, err := os.ReadFile(data)
		if err != nil {
			fail(err)
			return
		}
		dir := downloadsDir()
		name := filepath.Join(dir, "jobsonar-"+time.Now().Format("2006-01-02"))
		path := name + ".json"
		for i := 2; fileExists(path); i++ { // never overwrite an earlier export
			path = name + "-" + itoa(i) + ".json"
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			fail(err)
			return
		}
		reply(w, 200, map[string]string{"ruta": path})
	case "POST /api/importar":
		var in struct {
			Docs map[string]map[string]any `json:"docs"`
		}
		if json.Unmarshal(body, &in) != nil || in.Docs["config/preferencias"] == nil {
			reply(w, 400, map[string]string{"error": "Ese archivo no es una copia de JobSonar."})
			return
		}
		if running(a.job) {
			reply(w, 409, map[string]string{"error": "Espera a que termine la búsqueda."})
			return
		}
		// Keep what there was, in case the wrong file was picked.
		old, err := os.ReadFile(data)
		if err == nil {
			err = os.WriteFile(filepath.Join(a.dir, "datos.anterior.json"), old, 0o600)
		} else if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		if err == nil {
			err = os.WriteFile(data+".tmp", body, 0o600)
		}
		if err == nil {
			err = os.Rename(data+".tmp", data)
		}
		if err != nil {
			fail(err)
			return
		}
		reply(w, 200, ok)
	case "POST /api/buscar":
		if !running(a.job) {
			if err := a.start(ia, string(body)); err != nil {
				fail(err)
				return
			}
		}
		reply(w, 200, ok)
	case "GET /api/ping":
		reply(w, 200, ok)
	case "GET /api/novedad":
		reply(w, 200, map[string]string{"version": newerRelease(), "url": releasePage})
	case "GET /api/ias":
		reply(w, 200, map[string]bool{"gemini": findCli("gemini") != "", "chatgpt": findCli("chatgpt") != "", "claude": findCli("claude") != ""})
	case "GET /api/estado":
		reply(w, 200, a.state())
	case "POST /api/cancelar":
		if running(a.job) {
			a.job.cancel()
			<-a.job.done
		}
		a.job = nil
		reply(w, 200, ok)
	case "POST /api/login":
		exe := findCli(ia)
		if exe == "" {
			fail(errors.New("No encuentro la herramienta de " + ia + " en este equipo."))
			return
		}
		var args []string
		switch ia {
		case "chatgpt":
			args = []string{"login"}
		case "claude":
			args = []string{"auth", "login"} // opens the browser directly
		}
		if err := openConsole(exe, args, a.work()); err != nil {
			fail(err)
			return
		}
		reply(w, 200, ok)
	case "POST /api/abrir":
		u, err := url.Parse(string(body))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			reply(w, 400, map[string]string{"error": "enlace"})
			return
		}
		openURL(u.String())
		reply(w, 200, ok)
	default:
		reply(w, 404, map[string]string{"error": "no existe"})
	}
}

// serve starts the server on a free local port and returns the app.
func serve(dir string) (*app, error) {
	a := &app{dir: dir, token: newToken()}
	if err := os.MkdirAll(a.work(), 0o700); err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	a.host = l.Addr().String()
	go http.Serve(l, a)
	return a, nil
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
