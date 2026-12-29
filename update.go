// Tells the user when a newer release is published.
package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// version must match the tag of the release that ships it.
const version = "1.3"

const releasePage = "https://github.com/danielmtnzc/job_sonar/releases/latest"

var releaseAPI = "https://api.github.com/repos/danielmtnzc/job_sonar/releases/latest"

var tagFormat = regexp.MustCompile(`^v?\d{1,4}(\.\d{1,4}){0,2}$`)

// newerRelease returns the latest published version if it is newer than this one, or "".
// Any failure (no network, rate limit) counts as "nothing new".
func newerRelease() string {
	c := http.Client{Timeout: 8 * time.Second}
	res, err := c.Get(releaseAPI)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var r struct {
		Tag string `json:"tag_name"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&r) != nil || !tagFormat.MatchString(r.Tag) || !newer(r.Tag, version) {
		return ""
	}
	return strings.TrimPrefix(r.Tag, "v")
}

func newer(a, b string) bool {
	x, y := parts(a), parts(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parts(v string) (p [3]int) {
	for i, s := range strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3) {
		p[i], _ = strconv.Atoi(s)
	}
	return p
}
