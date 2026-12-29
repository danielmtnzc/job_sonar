package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.3", "1.2", true}, {"v1.3", "1.2", true}, {"2.0", "1.9", true}, {"1.10", "1.9", true}, {"1.2.1", "1.2", true},
		{"1.2", "1.2", false}, {"v1.2.0", "1.2", false}, {"1.1", "1.2", false}, {"0.9", "1.2", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// fakeReleases replaces GitHub for one test.
func fakeReleases(t *testing.T, status int, body string) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	old := releaseAPI
	releaseAPI = s.URL
	t.Cleanup(func() { releaseAPI = old; s.Close() })
}

func TestNewerRelease(t *testing.T) {
	for name, c := range map[string]struct {
		status     int
		body, want string
	}{
		"newer":       {200, `{"tag_name":"v99.0"}`, "99.0"},
		"same":        {200, `{"tag_name":"v` + version + `"}`, ""},
		"older":       {200, `{"tag_name":"v0.1"}`, ""},
		"strange tag": {200, `{"tag_name":"<script>"}`, ""},
		"not found":   {404, `{"tag_name":"v99.0"}`, ""},
		"not json":    {200, `<html>`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			fakeReleases(t, c.status, c.body)
			if got := newerRelease(); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
