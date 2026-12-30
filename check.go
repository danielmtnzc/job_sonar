// Checks whether an ad is still open by reading its page, without the AI.
package main

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	adOpen    = "abierta"
	adClosed  = "cerrada"
	adUnknown = "?" // blocked, unreachable or no sign either way
)

// Removed in this order before looking for closing phrases: scripts carry texts for every state of the page.
var noise = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<script\b.*?(</script\s*>|$)`),
	regexp.MustCompile(`(?is)<style\b.*?(</style\s*>|$)`),
	regexp.MustCompile(`(?s)<!--.*?(-->|$)`),
}

const gone = `(no est[aá] (disponible|activa)|ha (caducado|expirado|finalizado)|est[aá] (cerrada|caducada|finalizada))`

var (
	tags        = regexp.MustCompile(`(?s)<[^>]*>`)
	validUntil  = regexp.MustCompile(`"validThrough"\s*:\s*"(\d{4}-\d{2}-\d{2})`)
	jobPosting  = regexp.MustCompile(`"@type"\s*:\s*"JobPosting"`)
	closedClass = regexp.MustCompile(`class="[^"]*closed-job__flavor`)
	// "esta" or "ya" is required, so that "si la oferta no está disponible" does not count.
	closedText = regexp.MustCompile(`(?i)no longer accepting applications|ya no se aceptan solicitudes|` +
		`esta (oferta|vacante)( de empleo)? (ya )?` + gone + `|(oferta|vacante)( de empleo)? ya ` + gone + `|` +
		`this (job|position) is no longer (available|open)`)
)

// verdict reads the answer of an ad page. Only a job posting with no closing sign counts as open.
func verdict(status int, page string, now time.Time) string {
	if status == 404 || status == 410 {
		return adClosed
	}
	if status != 200 {
		return adUnknown
	}
	visible := page
	for _, re := range noise {
		visible = re.ReplaceAllString(visible, " ")
	}
	text := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(visible, " "))), " ")
	if closedClass.MatchString(visible) || closedText.MatchString(text) {
		return adClosed
	}
	// A page may describe several postings: closed by date only if every real date has passed.
	dated, current := false, false
	for _, m := range validUntil.FindAllStringSubmatch(page, -1) {
		if m[1] >= "2000" { // 0001-01-01 and the like are fillers
			dated = true
			current = current || m[1] >= now.Format("2006-01-02")
		}
	}
	if dated && !current {
		return adClosed
	}
	if jobPosting.MatchString(page) {
		return adOpen
	}
	return adUnknown
}

// Ranges that are not on the public internet, or that lead to IPv4 addresses inside it.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("fec0::/10"),
}

// The links come from the AI, so they may not reach this computer or the local network.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	ip = ip.Unmap()
	allowed := ip.IsGlobalUnicast() && !ip.IsPrivate()
	for _, p := range reserved {
		allowed = allowed && !p.Contains(ip)
	}
	if !allowed {
		return errors.New("dirección no permitida")
	}
	return nil
}

// No Proxy in this Transport: publicOnly would then see the address of the proxy, not of the site.
var checkClient = &http.Client{
	Timeout:   15 * time.Second,
	Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}).DialContext},
}

func checkAd(ctx context.Context, link string) string {
	if len(link) > 500 { // no ad needs it, and a long address could carry data out
		return adUnknown
	}
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		return adUnknown
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36")
	req.Header.Set("Accept-Language", "es-ES,es;q=0.9")
	res, err := checkClient.Do(req)
	if err != nil {
		return adUnknown
	}
	defer res.Body.Close()
	page, err := io.ReadAll(io.LimitReader(res.Body, 3<<20))
	if err != nil {
		return adUnknown
	}
	v := verdict(res.StatusCode, string(page), time.Now())
	// A closed ad may redirect to a list of other postings.
	if v == adOpen && strings.TrimSuffix(res.Request.URL.Path, "/") != strings.TrimSuffix(req.URL.Path, "/") {
		return adUnknown
	}
	return v
}

// checkAds checks each site one page at a time, to avoid being limited, and different sites at once.
func checkAds(ctx context.Context, links []string) map[string]string {
	sites := map[string][]string{}
	out := map[string]string{}
	for _, l := range links {
		out[l] = adUnknown
		if u, err := url.Parse(l); err == nil {
			site := strings.ToLower(u.Hostname())
			if strings.HasSuffix(site, ".linkedin.com") {
				site = "linkedin.com"
			}
			sites[site] = append(sites[site], l)
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, list := range sites {
		wg.Add(1)
		go func(list []string) {
			defer wg.Done()
			for i, l := range list {
				if i > 0 {
					select {
					case <-time.After(time.Second):
					case <-ctx.Done():
						return
					}
				}
				v := checkAd(ctx, l)
				mu.Lock()
				out[l] = v
				mu.Unlock()
			}
		}(list)
	}
	wg.Wait()
	return out
}
