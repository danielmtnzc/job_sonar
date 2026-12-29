//go:build !windows

// A whole search with a pretend AI tool (a shell script).
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeAI(t *testing.T, script string) {
	p := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JOB_SONAR_CLAUDE", p)
}

func state(a *app) (s map[string]any) {
	json.Unmarshal(call(a, "GET", "/api/estado", "").Body.Bytes(), &s)
	return s
}

func finished(t *testing.T, a *app) map[string]any {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if s := state(a); s["estado"] != "buscando" {
			return s
		}
	}
	t.Fatal("the search did not finish")
	return nil
}

func TestSearch(t *testing.T) {
	a := testApp(t)
	fakeAI(t, "cat peticion.txt; echo aviso >&2; exit 3")
	if w := call(a, "POST", "/api/buscar?ia=claude", "mi petición"); w.Code != 200 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	s := finished(t, a)
	if s["estado"] != "terminado" || s["salida"] != "mi petición" || s["avisos"] != "aviso\n" || s["codigo"] != 3.0 || s["ia"] != "claude" {
		t.Errorf("result: %v", s)
	}
	if b, _ := os.ReadFile(filepath.Join(a.work(), "ultimo-resultado.txt")); !strings.Contains(string(b), "mi petición") {
		t.Error("no log of the search")
	}
	if s := state(a); s["estado"] != "libre" {
		t.Errorf("after reading the result: %v", s)
	}
}

func TestCancelAndBusy(t *testing.T) {
	a := testApp(t)
	fakeAI(t, "exec sleep 30")
	call(a, "POST", "/api/buscar?ia=claude", "primera")
	call(a, "POST", "/api/buscar?ia=claude", "segunda") // one search at a time
	if b, _ := os.ReadFile(filepath.Join(a.work(), "peticion.txt")); string(b) != "primera" {
		t.Errorf("a second search replaced the first: %s", b)
	}
	if s := state(a); s["estado"] != "buscando" {
		t.Errorf("state: %v", s)
	}
	if w := call(a, "POST", "/api/importar", `{"docs":{"config/preferencias":{}}}`); w.Code != 409 {
		t.Errorf("import while searching: %d", w.Code)
	}
	start := time.Now()
	call(a, "POST", "/api/cancelar", "")
	if s := state(a); s["estado"] != "libre" || time.Since(start) > 8*time.Second {
		t.Errorf("cancel: %v after %v", s, time.Since(start))
	}
}

func TestExportNeverOverwrites(t *testing.T) {
	a := testApp(t)
	downloads := t.TempDir()
	t.Setenv("HOME", downloads)
	call(a, "POST", "/api/datos", `{"n":1}`)
	paths := map[string]bool{}
	for range 3 {
		var r map[string]string
		json.Unmarshal(call(a, "POST", "/api/exportar", "").Body.Bytes(), &r)
		if b, _ := os.ReadFile(r["ruta"]); string(b) != `{"n":1}` || filepath.Dir(r["ruta"]) != downloads {
			t.Fatalf("export %q: %s", r["ruta"], b)
		}
		paths[r["ruta"]] = true
	}
	if len(paths) != 3 {
		t.Errorf("files: %v", paths)
	}
}
