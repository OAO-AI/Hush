package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseFilterHostRules(t *testing.T) {
	list := strings.Join([]string{
		"[Adblock Plus 2.0]",
		"! comment",
		"||ads.example.com^",
		"||tracker.test^$third-party",
		"||important.test^$important",
		"||path.test/ads.js",
		"||wild*.example.org^",
		"||query.test^?foo",
		"||third.test^$third-party,important",
		"0.0.0.0 hosts.test",
		"127.0.0.1 hosts2.test",
		"plain.test",
		"@@||ok.example.com^",
		"@@||exception.test^$document",
		"example.com##.ad",
		"/ads[0-9]+/",
		"||doubleclick.net^",
	}, "\n")
	got := ParseFilter([]byte(list))
	blocks := map[string]bool{}
	for _, d := range got.Blocks {
		blocks[d] = true
	}
	for _, want := range []string{"ads.example.com", "important.test", "hosts.test", "hosts2.test", "plain.test", "doubleclick.net"} {
		if !blocks[want] {
			t.Errorf("expected block rule %q, got %v", want, got.Blocks)
		}
	}
	for _, unwanted := range []string{"tracker.test", "path.test", "query.test", "third.test", "example.com", "exception.test"} {
		if blocks[unwanted] {
			t.Errorf("did not expect block rule %q", unwanted)
		}
	}
	if len(got.Allows) != 1 || got.Allows[0] != "ok.example.com" {
		t.Errorf("allows = %v, want [ok.example.com]", got.Allows)
	}
	if got.Skipped < 7 {
		t.Errorf("Skipped = %d, want >= 7", got.Skipped)
	}
}

func TestRuleSnapshotMatchPrecedence(t *testing.T) {
	snap := &RuleSnapshot{
		Blocks: map[string]string{
			"example.com":        "Parent",
			"bad.ok.example.com": "Custom",
			"ads.other.com":      "Ads",
		},
		Allows: map[string]struct{}{
			"ok.example.com": {},
			"ads.other.com":  {},
		},
	}
	cases := []struct {
		host    string
		blocked bool
		rule    string
	}{
		{"example.com", true, "example.com"},
		{"www.example.com", true, "example.com"},
		{"ok.example.com", false, "ok.example.com"},
		{"deep.ok.example.com", false, "ok.example.com"},
		{"bad.ok.example.com", true, "bad.ok.example.com"},
		{"ads.other.com", false, "ads.other.com"},
		{"sub.ads.other.com", false, "ads.other.com"},
		{"unrelated.org", false, ""},
		{"127.0.0.1", false, ""},
	}
	for _, tc := range cases {
		m := snap.Match(tc.host)
		if m.Blocked != tc.blocked || m.Rule != tc.rule {
			t.Errorf("Match(%q) = %+v, want blocked=%v rule=%q", tc.host, m, tc.blocked, tc.rule)
		}
	}
}

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"Ads.Example.COM:443": "ads.example.com",
		"example.com.":        "example.com",
		" [2001:db8::1]:443 ": "2001:db8::1",
		"localhost:8080":      "localhost",
		"":                    "",
	}
	for in, want := range cases {
		if got := normalizeHost(in); got != want {
			t.Errorf("normalizeHost(%q)=%q want %q", in, got, want)
		}
	}
}

func TestParseCustomRules(t *testing.T) {
	text := strings.Join([]string{
		"! my rules",
		"ads.example.com",
		"||tracker.example.org^",
		"@@||good.example.org^",
		"0.0.0.0 hosts.example.net",
		"||bad.test/path.js",
		"example.com##.banner",
		"||x.test^$third-party",
		"/regex/",
		"",
	}, "\n")
	r := ParseCustomRules(text)
	if len(r.Blocks) != 3 {
		t.Errorf("blocks = %v, want 3", r.Blocks)
	}
	if len(r.Allows) != 1 || r.Allows[0] != "good.example.org" {
		t.Errorf("allows = %v", r.Allows)
	}
	if len(r.Errors) != 4 {
		t.Errorf("errors = %v, want 4", r.Errors)
	}
	for _, e := range r.Errors {
		if !strings.Contains(e, "第") {
			t.Errorf("error missing line number: %q", e)
		}
	}
}

func TestRealFilterLists(t *testing.T) {
	dir := filepath.Join("..", "..", ".work", "lists")
	files := map[string]int{
		"adguard-base.txt":    10000,
		"adguard-chinese.txt": 1000,
		"easylist-china.txt":  500,
		"easyprivacy.txt":     2000,
		"peter-lowe.txt":      1000,
	}
	for name, minRules := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Logf("skip %s: %v", name, err)
			continue
		}
		parsed := ParseFilter(data)
		t.Logf("%s: %d block domains, %d allow domains, %d skipped lines", name, len(parsed.Blocks), len(parsed.Allows), parsed.Skipped)
		if len(parsed.Blocks) < minRules {
			t.Errorf("%s parsed only %d domains, want >= %d", name, len(parsed.Blocks), minRules)
		}
	}
}
