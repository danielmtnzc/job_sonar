package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testApp(t *testing.T) *app {
	a := &app{dir: t.TempDir(), host: "127.0.0.1:1234", token: "secret"}
	if err := os.MkdirAll(a.work(), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.stop)
	return a
}

// call sends a request the way the app window does.
func call(a *app, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = a.host
	r.Header.Set("X-Token", a.token)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func TestRejectsOutsiders(t *testing.T) {
	a := testApp(t)
	for _, token := range []string{"", "wrong"} {
		r := httptest.NewRequest("GET", "/api/datos", nil)
		r.Host = a.host
		r.Header.Set("X-Token", token)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("token %q: code %d", token, w.Code)
		}
	}
	// Another site name pointing here (DNS rebinding) must not even get the page with the token.
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "evil.example:1234"
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 403 || strings.Contains(w.Body.String(), a.token) {
		t.Errorf("foreign host: code %d", w.Code)
	}
}

func TestPageAndFiles(t *testing.T) {
	a := testApp(t)
	page := call(a, "GET", "/", "")
	if page.Code != 200 || !strings.Contains(page.Body.String(), `const T="secret"`) || strings.Contains(page.Body.String(), "__TOKEN__") {
		t.Error("the page does not carry the token")
	}
	for _, p := range []string{"/pdf.min.js", "/pdf.worker.min.js", "/jszip.min.js", "/icono.png", "/favicon.ico"} {
		if w := call(a, "GET", p, ""); w.Code != 200 || w.Body.Len() == 0 {
			t.Errorf("%s: code %d, %d bytes", p, w.Code, w.Body.Len())
		}
	}
	if w := call(a, "GET", "/api/nada", ""); w.Code != 404 {
		t.Errorf("unknown route: %d", w.Code)
	}
}

func TestDataIsSavedAndRead(t *testing.T) {
	a := testApp(t)
	if got := call(a, "GET", "/api/datos", "").Body.String(); got != "{}" {
		t.Errorf("first run: %q", got)
	}
	for _, data := range []string{`{"docs":{"config/preferencias":{"cvTexto":"año, café"}}}`, `{"docs":{}}`} {
		if w := call(a, "POST", "/api/datos", data); w.Code != 200 {
			t.Fatalf("save: %d %s", w.Code, w.Body)
		}
		if got := call(a, "GET", "/api/datos", "").Body.String(); got != data {
			t.Errorf("read back %q", got)
		}
	}
}

func TestImport(t *testing.T) {
	a := testApp(t)
	data := filepath.Join(a.dir, "datos.json")
	before := `{"docs":{"config/preferencias":{"v":1}}}`
	call(a, "POST", "/api/datos", before)

	for _, bad := range []string{"", "not json", "[]", `{"docs":{}}`, `{"otra":1}`} {
		if w := call(a, "POST", "/api/importar", bad); w.Code != 400 {
			t.Errorf("import %q: code %d", bad, w.Code)
		}
	}
	if b, _ := os.ReadFile(data); string(b) != before {
		t.Errorf("a rejected file changed the data: %s", b)
	}

	after := `{"docs":{"config/preferencias":{"v":2}}}`
	if w := call(a, "POST", "/api/importar", after); w.Code != 200 {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
	if b, _ := os.ReadFile(data); string(b) != after {
		t.Errorf("data: %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(a.dir, "datos.anterior.json")); string(b) != before {
		t.Errorf("previous copy: %s", b)
	}
}

func TestOnlyWebLinksAreOpened(t *testing.T) {
	a := testApp(t)
	for _, u := range []string{"", "file:///C:/Windows/System32/calc.exe", `C:\Windows\System32\calc.exe`, "javascript:alert(1)", "ms-settings:", "https://"} {
		if w := call(a, "POST", "/api/abrir", u); w.Code != 400 {
			t.Errorf("%q: code %d", u, w.Code)
		}
	}
}

func TestUnknownAI(t *testing.T) {
	a := testApp(t)
	if findCli("otra") != "" {
		t.Error("found a tool for an unknown AI")
	}
	for _, p := range []string{"/api/buscar?ia=otra", "/api/login?ia=otra"} {
		if w := call(a, "POST", p, "x"); w.Code != 500 || !strings.Contains(w.Body.String(), "No encuentro") {
			t.Errorf("%s: %d %s", p, w.Code, w.Body)
		}
	}
	var state map[string]any
	json.Unmarshal(call(a, "GET", "/api/estado", "").Body.Bytes(), &state)
	if state["estado"] != "libre" {
		t.Errorf("state: %v", state)
	}
}

func TestToolPathCanBeForced(t *testing.T) {
	t.Setenv("JOB_SONAR_AGY", "forced")
	if got := findCli("gemini"); got != "forced" {
		t.Errorf("got %q", got)
	}
}

// The AI reads pages from the web, so it must not be able to run commands or change files.
func TestAIRunsRestricted(t *testing.T) {
	value := func(args []string, flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	if got := value(cliArgs("claude"), "--allowedTools"); got != "WebSearch,WebFetch" {
		t.Errorf("claude tools: %q", got)
	}
	if got := value(cliArgs("chatgpt"), "--sandbox"); got != "read-only" {
		t.Errorf("chatgpt sandbox: %q", got)
	}
	if args := cliArgs("gemini"); !slices.Contains(args, "--sandbox") || value(args, "--mode") != "accept-edits" {
		t.Errorf("gemini: %v", args)
	}
	for ia := range clis {
		for _, arg := range cliArgs(ia) {
			if strings.Contains(arg, "dangerously") || strings.Contains(arg, "yolo") || strings.Contains(arg, "full-access") {
				t.Errorf("%s: %q", ia, arg)
			}
		}
	}
}

func TestServesOnlyThisComputer(t *testing.T) {
	a, err := serve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a.host, "127.0.0.1:") || len(a.token) != 32 {
		t.Errorf("host %q, token %q", a.host, a.token)
	}
}
