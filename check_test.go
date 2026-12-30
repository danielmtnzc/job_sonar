package main

import (
	"testing"
	"time"
)

func TestVerdict(t *testing.T) {
	now := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	live := `<script type="application/ld+json">{"@type":"JobPosting","validThrough":"2030-06-01"}</script>`
	for _, c := range []struct {
		name   string
		status int
		page   string
		want   string
	}{
		{"gone", 410, "", adClosed},
		{"not found", 404, "", adClosed},
		{"blocked", 403, "", adUnknown},
		{"limited", 429, "", adUnknown},
		{"live", 200, live, adOpen},
		{"expired", 200, `{"@type":"JobPosting","validThrough":"2029-12-31T10:00:00Z"}`, adClosed},
		{"closed by text", 200, live + `<p>Ya no se aceptan solicitudes</p>`, adClosed},
		{"text only inside a script", 200, live + `<script>msg="No longer accepting applications"</script>`, adOpen},
		{"phrase in an attribute", 200, live + `<div data-x='Esta oferta ya no está disponible'></div>`, adOpen},
		{"phrase in a comment", 200, live + `<!-- Esta oferta ya no está disponible -->`, adOpen},
		{"unclosed script", 200, live + `<script>x="Esta oferta ya no está disponible"`, adOpen},
		{"conditional", 200, live + `<p>Si la oferta no está disponible, te avisamos</p>`, adOpen},
		{"tags and entities", 200, live + `<p>Esta oferta <b>ya no est&aacute; disponible</b></p>`, adClosed},
		{"filler date", 200, `{"@type":"JobPosting","validThrough":"0001-01-01"}`, adOpen},
		{"one of two dates current", 200, live + `"validThrough":"2001-01-01"`, adOpen},
		{"captcha page", 200, `<div>captcha</div>`, adUnknown},
	} {
		if got := verdict(c.status, c.page, now); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestPublicOnly(t *testing.T) {
	for _, a := range []string{"127.0.0.1:80", "192.168.1.1:80", "10.0.0.1:443", "169.254.169.254:80", "[::1]:80", "100.64.0.1:80", "198.18.0.1:80", "[64:ff9b::7f00:1]:80", "[2002:7f00:1::]:80", "[::ffff:127.0.0.1]:80"} {
		if publicOnly("tcp", a, nil) == nil {
			t.Error("allowed", a)
		}
	}
	if err := publicOnly("tcp", "93.184.216.34:443", nil); err != nil {
		t.Error(err)
	}
}
