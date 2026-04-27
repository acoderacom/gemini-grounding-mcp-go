package mcpserver

import (
	"net/url"
	"strings"
	"testing"
)

func FuzzValidateURLs(f *testing.F) {
	f.Add("https://example.com")
	f.Add("not a url")
	f.Add("ftp://x")
	f.Add("http://[::1]/")
	f.Add("https://例え.jp/路径")
	f.Add("")

	f.Fuzz(func(t *testing.T, raw string) {
		valid, errs := validateURLs([]string{raw})
		if len(valid)+len(errs) != 1 {
			t.Fatalf("input %q: expected 1 valid+errs, got %d+%d", raw, len(valid), len(errs))
		}
		for _, v := range valid {
			u, err := url.Parse(v)
			if err != nil {
				t.Errorf("validated URL not parseable: %q (%v)", v, err)
			}
			if u.Scheme != "http" && u.Scheme != "https" {
				t.Errorf("non-http(s) leaked through: %q", v)
			}
			if u.Host == "" {
				t.Errorf("hostless URL leaked: %q", v)
			}
		}
	})
}

func FuzzDedupURLs(f *testing.F) {
	f.Add("a,b,a,c,b")
	f.Add("")
	f.Add("x")

	f.Fuzz(func(t *testing.T, csv string) {
		var in []string
		if csv != "" {
			in = strings.Split(csv, ",")
		}
		out := dedupURLs(in)
		seen := make(map[string]bool)
		for _, v := range out {
			if seen[v] {
				t.Errorf("duplicate in output: %q", v)
			}
			seen[v] = true
		}
		if len(out) > len(in) {
			t.Errorf("output longer than input: %d > %d", len(out), len(in))
		}
	})
}
