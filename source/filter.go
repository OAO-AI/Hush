package main

import (
	"bufio"
	"bytes"
	"net"
	"strings"
	"sync"
)

// ParsedList is the host-level subset of an Adblock-style filter list.
// Hush deliberately ignores path rules, cosmetic rules and rules with
// content-type/party modifiers because it does not intercept TLS payloads.
type ParsedList struct {
	Blocks  []string
	Allows  []string
	Skipped int
}

// CustomRules is the parsed result of user-defined rules.
type CustomRules struct {
	Blocks  []string
	Allows  []string
	Ignored int
	Errors  []string
}

// Match describes why a host was blocked (or that it was not).
type Match struct {
	Blocked bool
	Rule    string
	Source  string
}

// RuleSnapshot is an immutable view of the active rule set (the rule maps are
// never mutated after construction); it also carries a bounded, sharded
// lookup cache so repeated requests to the same host skip suffix walking.
type RuleSnapshot struct {
	Blocks     map[string]string
	Allows     map[string]struct{}
	RuleCount  int
	AllowCount int
	ListCount  int

	cache [matchCacheShards]matchCacheShard
}

const (
	matchCacheShards   = 16
	matchCachePerShard = 256
)

type matchCacheShard struct {
	mu sync.RWMutex
	m  map[string]Match
}

func (s *RuleSnapshot) cacheFor(h string) *matchCacheShard {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	hsh := uint32(offset32)
	for i := 0; i < len(h); i++ {
		hsh ^= uint32(h[i])
		hsh *= prime32
	}
	return &s.cache[hsh%matchCacheShards]
}

// Match walks the domain suffixes from most specific to least specific.
// The first allow or block at a given suffix wins, so a user exception for
// a subdomain beats a broader parent rule. At the same domain exceptions
// beat blocks, which mirrors normal Adblock semantics.
func (s *RuleSnapshot) Match(host string) Match {
	if s == nil {
		return Match{}
	}
	h := normalizeHost(host)
	if h == "" || net.ParseIP(h) != nil {
		return Match{}
	}
	sh := s.cacheFor(h)
	sh.mu.RLock()
	cached, hit := sh.m[h]
	sh.mu.RUnlock()
	if hit {
		return cached
	}
	res := s.matchUncached(h)
	sh.mu.Lock()
	if sh.m == nil {
		sh.m = make(map[string]Match, 64)
	} else if len(sh.m) >= matchCachePerShard {
		// Bounded: drop the shard wholesale rather than grow without limit.
		sh.m = make(map[string]Match, 64)
	}
	sh.m[h] = res
	sh.mu.Unlock()
	return res
}

func (s *RuleSnapshot) matchUncached(h string) Match {
	for suffix := h; ; {
		if _, ok := s.Allows[suffix]; ok {
			return Match{Blocked: false, Rule: suffix, Source: "allowlist"}
		}
		if src, ok := s.Blocks[suffix]; ok {
			return Match{Blocked: true, Rule: suffix, Source: src}
		}
		i := strings.IndexByte(suffix, '.')
		if i < 0 {
			break
		}
		suffix = suffix[i+1:]
	}
	return Match{}
}

func normalizeHost(hostport string) string {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return ""
	}
	if strings.HasPrefix(h, "[") {
		if i := strings.LastIndex(h, "]"); i > 0 {
			return strings.ToLower(h[1:i])
		}
	}
	if strings.Count(h, ":") == 1 {
		if host, _, err := net.SplitHostPort(h); err == nil {
			h = host
		}
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	return h
}

// ParseFilter extracts host-level block and allow rules from a filter list.
func ParseFilter(data []byte) ParsedList {
	var out ParsedList
	blocks := make(map[string]struct{}, 1024)
	allows := make(map[string]struct{}, 128)

	sc := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if first {
			line = strings.TrimPrefix(line, "\uFEFF")
			first = false
		}
		if line == "" || strings.HasPrefix(line, "!") || strings.HasPrefix(line, "[") || strings.HasPrefix(line, "#") {
			continue
		}
		if d, ok := parseHostsLine(line); ok {
			if _, seen := blocks[d]; !seen {
				blocks[d] = struct{}{}
				out.Blocks = append(out.Blocks, d)
			}
			continue
		}
		if strings.HasPrefix(line, "@@") {
			if d, ok := parseExceptionRule(line[2:]); ok {
				if _, seen := allows[d]; !seen {
					allows[d] = struct{}{}
					out.Allows = append(out.Allows, d)
				}
				continue
			}
			out.Skipped++
			continue
		}
		if strings.HasPrefix(line, "||") {
			if d, ok := parseDomainRule(strings.TrimSpace(line[2:])); ok {
				if _, seen := blocks[d]; !seen {
					blocks[d] = struct{}{}
					out.Blocks = append(out.Blocks, d)
				}
				continue
			}
			out.Skipped++
			continue
		}
		if !strings.ContainsAny(line, " \t") {
			if d, ok := normalizeDomain(line); ok {
				if _, seen := blocks[d]; !seen {
					blocks[d] = struct{}{}
					out.Blocks = append(out.Blocks, d)
				}
				continue
			}
		}
		out.Skipped++
	}
	return out
}

// ParseCustomRules parses one rule per line, reporting invalid lines.
func ParseCustomRules(text string) CustomRules {
	var out CustomRules
	blocks := make(map[string]struct{})
	allows := make(map[string]struct{})

	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 16*1024), 512*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\uFEFF"))
		if line == "" || strings.HasPrefix(line, "!") || strings.HasPrefix(line, "#") {
			out.Ignored++
			continue
		}
		if d, ok := parseHostsLine(line); ok {
			if _, seen := blocks[d]; !seen {
				blocks[d] = struct{}{}
				out.Blocks = append(out.Blocks, d)
			}
			continue
		}
		isAllow := strings.HasPrefix(line, "@@")
		rest := line
		if isAllow {
			rest = strings.TrimSpace(line[2:])
		} else if strings.HasPrefix(line, "||") {
			rest = strings.TrimSpace(line[2:])
		}
		var (
			d  string
			ok bool
		)
		if isAllow || strings.HasPrefix(line, "||") {
			d, ok = parseExceptionRule(rest)
		} else {
			d, ok = normalizeDomain(line)
		}
		if !ok {
			msg := "仅支持域名级规则"
			if strings.Contains(line, "##") || strings.Contains(line, "#@#") || strings.Contains(line, "#$#") {
				msg = "不支持元素隐藏规则"
			} else if strings.Contains(line, "/") && !strings.HasPrefix(line, "||") {
				msg = "不支持路径或正则规则"
			} else if strings.Contains(line, "$") {
				msg = "不支持修饰符（如 $third-party）"
			}
			if len(out.Errors) < 8 {
				out.Errors = append(out.Errors, "第 "+itoa(lineNo)+" 行："+msg+" — "+truncateRunes(line, 48))
			}
			continue
		}
		if isAllow {
			if _, seen := allows[d]; !seen {
				allows[d] = struct{}{}
				out.Allows = append(out.Allows, d)
			}
		} else {
			if _, seen := blocks[d]; !seen {
				blocks[d] = struct{}{}
				out.Blocks = append(out.Blocks, d)
			}
		}
	}
	return out
}

// parseHostsLine recognizes "0.0.0.0 domain" / "127.0.0.1 domain" lines.
func parseHostsLine(line string) (string, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", false
	}
	switch fields[0] {
	case "0.0.0.0", "127.0.0.1", "::", "::1":
	default:
		return "", false
	}
	return normalizeDomain(strings.TrimSuffix(fields[1], "."))
}

// parseExceptionRule accepts both "@@||domain^" and "@@domain^" forms.
func parseExceptionRule(rest string) (string, bool) {
	rest = strings.TrimSpace(rest)
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "||"))
	return parseDomainRule(rest)
}

// parseDomainRule accepts "domain", "domain^" and "domain^$important|all".
// Rules containing paths, wildcards, query strings or other modifiers are
// rejected so that we never over-block an entire host by accident.
func parseDomainRule(rest string) (string, bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	end := len(rest)
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '^', '|', '$', '/', '*', '?', '#', ':', '=', ' ', '\t':
			end = i
			goto found
		}
	}
found:
	raw := rest[:end]
	if raw == "" {
		return "", false
	}
	tail := rest[end:]
	if tail != "" {
		if tail[0] == '^' {
			tail = tail[1:]
			if tail == "" {
				// plain ||domain^
			} else if tail[0] == '$' {
				if !benignOptions(tail[1:]) {
					return "", false
				}
			} else {
				return "", false
			}
		} else if tail[0] == '$' {
			if !benignOptions(tail[1:]) {
				return "", false
			}
		} else {
			return "", false
		}
	}
	return normalizeDomain(raw)
}

func benignOptions(opts string) bool {
	if strings.TrimSpace(opts) == "" {
		return false
	}
	for _, opt := range strings.Split(opts, ",") {
		switch strings.ToLower(strings.TrimSpace(opt)) {
		case "important", "all":
		default:
			return false
		}
	}
	return true
}

func normalizeDomain(raw string) (string, bool) {
	d := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "\uFEFF"), "."))
	d = strings.ToLower(d)
	if len(d) < 3 || len(d) > 253 || !strings.Contains(d, ".") {
		return "", false
	}
	if net.ParseIP(d) != nil {
		return "", false
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return "", false
	}
	for i, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return "", false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for j := 0; j < len(label); j++ {
			c := label[j]
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
				continue
			}
			return "", false
		}
		if i == len(labels)-1 {
			if len(label) < 2 {
				return "", false
			}
			allDigits := true
			for j := 0; j < len(label); j++ {
				if label[j] < '0' || label[j] > '9' {
					allDigits = false
					break
				}
			}
			if allDigits {
				return "", false
			}
		}
	}
	return d, true
}
