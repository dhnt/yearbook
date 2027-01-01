package main

import (
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/url"
	"os"
	"os/user"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Flag records one thing the scrubber removed from a card field.
type Flag struct {
	Field string `json:"field"`
	Kind  string `json:"kind"`
	Note  string `json:"note"`
}

type rule struct {
	kind, note, repl string
	re               *regexp.Regexp
}

// Order matters: secrets first, then paths, addresses, computers.
var rules = []rule{
	{"secret", "private key block", "[secret removed]", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(-----END [A-Z ]*PRIVATE KEY-----|$)`)},
	{"secret", "AWS access key", "[secret removed]", regexp.MustCompile(`(AKIA|ASIA)[0-9A-Z]{16}`)},
	{"secret", "GitHub token", "[secret removed]", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`)},
	{"secret", "Slack token", "[secret removed]", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`)},
	{"secret", "API key", "[secret removed]", regexp.MustCompile(`\b(sk|rk|pk)-[A-Za-z0-9_-]{16,}`)},
	{"secret", "Google API key", "[secret removed]", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`)},
	{"secret", "JSON web token", "[secret removed]", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)},
	{"secret", "password in a URL", "[secret removed]", regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^/\s:@]+:[^/\s@]+@\S*`)},
	{"secret", "password or token value", "[secret removed]", regexp.MustCompile(`(?i)(?:\b|_)(password|passwd|pwd|secret|token|api[_-]?key|apikey|auth|bearer|credential|session|sessionid)s?\b\s*[:=]\s*\S+`)},
	{"secret", "long hex string", "[secret removed]", regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`)},
	{"secret", "long random string", "[secret removed]", regexp.MustCompile(`[A-Za-z0-9_+/=-]{20,}`)},                                                        // checked by randomish() below
	{"secret", "random-looking value after a word", "[secret removed]", regexp.MustCompile(`(?i)[\pL][\pL\pN_.-]*(?:\s*[:=]\s*|\s+(?:is\s+)?)[^\s,;)]{8,}`)}, // any language, "word: value" or "word is value"; checked by valueRandom()
	{"home path", "home folder path", "[path removed]", regexp.MustCompile(`(?i)(/Users|/home|/root|/var/home)/[^\s/'"]+[^\s'"]*|\b[A-Za-z]:\\Users\\[^\s'"]+|(^|[\s('"])~/[^\s'"]*|\$HOME\b[^\s'"]*`)},
	{"address", "e-mail address", "[address removed]", regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)},
	{"address", "IP address", "[address removed]", regexp.MustCompile(`\b(\d{1,3}\.){3}\d{1,3}(:\d+)?\b|\b([0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{1,4}\b`)},
	{"address", "local address", "[address removed]", regexp.MustCompile(`(?i)\blocalhost(:\d+)?\b`)},
	{"computer", "computer name", "[computer removed]", regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9-]*\.(local|lan|internal|home|localdomain|corp|intranet)\b`)},
	{"computer", "computer name", "[computer removed]", regexp.MustCompile(`(?i)\b[a-z0-9-]*(macbook|imac|mac-mini|macmini|thinkpad|desktop-[a-z0-9]{4,}|laptop-[a-z0-9]{4,})[a-z0-9-]*\b`)},
	// flagged only: the text stays, the person reads the card
	{"check", "looks like a ticket number; check it", "", regexp.MustCompile(`(?i)\b[a-z]{2,10}-?\d{2,6}\b`)},
	{"check", "looks like a secret file name; check it", "", regexp.MustCompile(`(?i)\b[\w.-]*(\.env\b|\.pem\b|\.key\b|\.p12\b|\.pfx\b|\.kdbx\b|\bid[_-]?(rsa|dsa|ecdsa|ed25519)\b|(secret|credential|passw)[\w-]*(\.\w+)?)`)},
}

// strong rules are run on joined and decoded text, where word borders are gone.
var strong = []*regexp.Regexp{
	regexp.MustCompile(`(AKIA|ASIA)[0-9A-Z]{16}`),
	regexp.MustCompile(`(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`),
	regexp.MustCompile(`xox[abprs]-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`(sk|rk|pk)-[A-Za-z0-9_-]{16,}`),
	regexp.MustCompile(`AIza[0-9A-Za-z_-]{30,}`),
	regexp.MustCompile(`(?i)(password|passwd|passwort|secret|token|apikey|api_key|credential)s?[:=]`),
}

// shape counts what a token is made of. turns counts letter-digit changes.
func shape(s string) (upper, lower, digits, turns int) {
	prev := 0 // 1 letter, 2 digit
	for _, r := range s {
		cur := 0
		switch {
		case r >= 'A' && r <= 'Z':
			upper, cur = upper+1, 1
		case r >= 'a' && r <= 'z':
			lower, cur = lower+1, 1
		case r >= '0' && r <= '9':
			digits, cur = digits+1, 2
		}
		if cur != 0 && prev != 0 && cur != prev {
			turns++
		}
		prev = cur
	}
	return
}

// wordish: a run of five letters or digits, a version like 1.22, or digits
// sandwiched between longer letter runs, is a word or an id ("Fix leap year
// 2028 handling", "commit 3f786850e387", "Add SHA256sum helper"), not a secret.
var wordishRe = regexp.MustCompile(`[\pL]{5}|\d{5}|\d\.\d|\pL{3,}\d+\pL{3,}`)

func wordish(s string) bool { return wordishRe.MatchString(s) }

// randomish: a long token that looks random, also all lowercase or split by "-".
func randomish(s string) bool {
	u, l, d, turns := shape(s)
	return (u > 0 && l > 0 && d >= 3) || (d >= 4 && u+l >= 4 && turns >= 5)
}

// valuePart picks out the value half of a "word: value" or "word is value" match.
func valuePart(m string) string {
	v := m
	if i := strings.LastIndexAny(m, ":="); i >= 0 {
		v = m[i+1:]
	} else if i := strings.LastIndexByte(m, ' '); i >= 0 {
		v = m[i+1:]
	}
	return strings.TrimSpace(v)
}

// valueRandom: "word: value" or "word is value" where the value looks like a password or key.
func valueRandom(m string) bool {
	v := valuePart(m)
	if len(v) < 8 || strings.Contains(v, "://") {
		return false
	}
	u, l, d, turns := shape(v)
	return d >= 2 && u+l >= 2 && ((u > 0 && l > 0) || turns >= 3)
}

// Scrubber removes private things from text. Names holds words that must
// never appear (author names, the login name, the computer's own name).
type Scrubber struct {
	Names     []string
	Computers []string
	Words     []string // the person's private list: a hit holds the card
}

// NewScrubber adds the local login and computer name to the given names.
func NewScrubber(names []string) *Scrubber {
	s := &Scrubber{}
	if u, err := user.Current(); err == nil {
		names = append(names, u.Username, u.Name)
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		s.Computers = append(s.Computers, h)
		if i := strings.IndexByte(h, '.'); i > 0 {
			s.Computers = append(s.Computers, h[:i])
		}
	}
	s.Names = cleanNames(names)
	return s
}

func cleanNames(in []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		n = strings.TrimSpace(n)
		k := strings.ToLower(n)
		if len([]rune(n)) < 2 || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, n)
	}
	for _, n := range in {
		add(n)
		if strings.Contains(n, "@") {
			continue // an e-mail address: the address rule removes it; its parts are not names
		}
		for _, part := range strings.FieldsFunc(n, func(r rune) bool { return r == ' ' || r == '.' || r == '_' || r == '-' }) {
			add(part) // short parts match only with their capitals, see Text

		}
	}
	// longest first, so "Sam Sample" goes before "Sample"
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// Text scrubs one field. hold is true when a secret was found.
func (s *Scrubber) Text(field, text string) (string, []Flag, bool) {
	// decoded and joined forms first: a hit there removes the whole field
	if note := hiddenSecret(text); note != "" {
		return "[secret removed]", []Flag{{Field: field, Kind: "secret", Note: note + "; whole text removed"}}, true
	}
	var flags []Flag
	hold := false
	wordishHit := false
	for _, r := range rules {
		found := false
		text = r.re.ReplaceAllStringFunc(text, func(m string) string {
			if r.note == "long random string" && !randomish(m) {
				return m
			}
			if r.note == "random-looking value after a word" && !valueRandom(m) {
				return m
			}
			// a word or id ("Decimal128", "SHA256sum", "Go1.22.1") shaped like a
			// random value: not held as a secret, but still flagged to check,
			// since a real word-like password ("Sunshine1234") has the same shape.
			if r.note == "random-looking value after a word" && wordish(valuePart(m)) {
				wordishHit = true
				return m
			}
			found = true
			if r.repl == "" {
				return m // flag only
			}
			// keep the leading space of a "~/..." match
			if r.kind == "home path" && len(m) > 0 && (m[0] == ' ' || m[0] == '(' || m[0] == '\'' || m[0] == '"') {
				return m[:1] + r.repl
			}
			return r.repl
		})
		if found {
			note := r.note + " removed"
			if r.repl == "" {
				note = r.note
			}
			flags = append(flags, Flag{Field: field, Kind: r.kind, Note: note})
			if r.kind == "secret" {
				hold = true
			}
		}
	}
	if wordishHit {
		flags = append(flags, Flag{Field: field, Kind: "check", Note: "a word, version or id after a word; check it is not a password"})
	}
	for _, w := range s.Words {
		if t, ok := replacePhrase(text, w, "[private word removed]"); ok {
			text = t
			flags = append(flags, Flag{Field: field, Kind: "private word", Note: "a word from your private list removed; kept private"})
			hold = true
		}
	}
	for _, c := range s.Computers {
		if t, ok := replaceName(text, c, "[computer removed]", false); ok {
			text = t
			flags = append(flags, Flag{Field: field, Kind: "computer", Note: "this computer's name removed"})
		}
	}
	for _, n := range s.Names {
		short := utf8.RuneCountInString(n) <= 3
		if t, ok := replaceName(text, n, "[name removed]", short); ok {
			text = t
			flags = append(flags, Flag{Field: field, Kind: "name", Note: "a person's name removed"})
		}
	}
	// fail closed: control characters or invisible text are a doubt
	for _, r := range text {
		if (r < 0x20 && r != '\t') || r == 0x7f || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			flags = append(flags, Flag{Field: field, Kind: "secret", Note: "hidden characters; kept private"})
			hold = true
			break
		}
	}
	return text, flags, hold
}

// secretIn runs the secret rules on one form of the text.
func secretIn(t string) bool {
	for _, r := range rules {
		if r.kind != "secret" {
			continue
		}
		for _, m := range r.re.FindAllString(t, -1) {
			if (r.note == "long random string" && !randomish(m)) || (r.note == "random-looking value after a word" && !valueRandom(m)) {
				continue
			}
			return true
		}
	}
	return false
}

var (
	b64Re   = regexp.MustCompile(`[A-Za-z0-9+/_-]{12,}={0,2}`)
	hexRe   = regexp.MustCompile(`\b(?:[0-9a-fA-F]{2}){6,}\b`)
	pieceRe = regexp.MustCompile(`[A-Za-z0-9]{3,12}(?:\s+[A-Za-z0-9]{3,12})+`)
	spaceRe = regexp.MustCompile(`\s+`)
)

// hiddenSecret checks decoded and joined forms of t (two levels of decoding).
// It returns a note when a secret is found there but not in t as written.
func hiddenSecret(t string) string {
	return hidden(t, 2)
}

func hidden(t string, depth int) string {
	// joined: "pass word =", "AKIA 1234 ...": no word borders left, so strong rules only
	joined := spaceRe.ReplaceAllString(t, "")
	for _, re := range strong {
		if re.MatchString(joined) && !re.MatchString(t) {
			return "secret split by spaces"
		}
	}
	// runs of short mixed pieces, joined, checked for randomness; words joined are not random
	for _, m := range pieceRe.FindAllString(t, -1) {
		j := spaceRe.ReplaceAllString(m, "")
		if len(j) >= 20 && randomish(j) && !wordish(j) {
			return "random string split by spaces"
		}
	}
	if depth == 0 {
		return ""
	}
	var decoded []string
	if d, err := url.PathUnescape(t); err == nil && d != t {
		decoded = append(decoded, d)
	} else if err != nil && strings.Contains(t, "%") {
		decoded = append(decoded, strings.NewReplacer("%3D", "=", "%3d", "=", "%3A", ":", "%3a", ":", "%20", " ").Replace(t))
	}
	for _, m := range b64Re.FindAllString(t, -1) {
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			if b, err := enc.DecodeString(m); err == nil && printable(b) {
				decoded = append(decoded, string(b))
				break
			}
		}
	}
	for _, m := range hexRe.FindAllString(t, -1) {
		if b, err := hex.DecodeString(m); err == nil && printable(b) {
			decoded = append(decoded, string(b))
		}
	}
	for _, d := range decoded {
		if secretIn(d) {
			return "secret found in decoded text"
		}
		if n := hidden(d, depth-1); n != "" {
			return n
		}
	}
	return ""
}

// printable: valid UTF-8, mostly letters, digits, punctuation and spaces.
func printable(b []byte) bool {
	if len(b) < 6 || !utf8.Valid(b) {
		return false
	}
	good, all := 0, 0
	for _, r := range string(b) {
		all++
		if unicode.IsPrint(r) {
			good++
		}
	}
	return good*10 >= all*9
}

// fold maps a rune to its lowercase letter without accents, one rune for one rune.
func fold(r rune) rune {
	r = unicode.ToLower(r)
	if r < 0xc0 {
		return r
	}
	if f, ok := foldTable[r]; ok {
		return f
	}
	return r
}

var foldTable = func() map[rune]rune {
	m := map[rune]rune{}
	for base, list := range map[rune]string{
		'a': "àáâãäåāăąǎ", 'c': "çćĉċč", 'd': "ďđ", 'e': "èéêëēĕėęě", 'g': "ĝğġģ", 'h': "ĥħ",
		'i': "ìíîïĩīĭįı", 'j': "ĵ", 'k': "ķ", 'l': "ĺļľŀł", 'n': "ñńņňŉ", 'o': "òóôõöøōŏőǒ",
		'r': "ŕŗř", 's': "śŝşšș", 't': "ţťŧț", 'u': "ùúûüũūŭůűųǔ", 'w': "ŵ", 'y': "ýÿŷ", 'z': "źżž",
	} {
		for _, r := range list {
			m[r] = base
		}
	}
	return m
}()

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// replaceName replaces whole-word occurrences of w, ignoring accents. With
// exact, the capitals must match too (for short name parts like "Wei").
func replaceName(text, w, repl string, exact bool) (string, bool) {
	tr, wr := []rune(text), []rune(w)
	if len(wr) == 0 || len(wr) > len(tr) {
		return text, false
	}
	key := func(r rune) rune {
		if exact {
			if f, ok := foldTable[unicode.ToLower(r)]; ok && unicode.IsUpper(r) {
				return unicode.ToUpper(f)
			} else if ok {
				return f
			}
			return r
		}
		return fold(r)
	}
	var out []rune
	found := false
	for i := 0; i < len(tr); {
		if i+len(wr) <= len(tr) && (i == 0 || !isWord(tr[i-1])) && (i+len(wr) == len(tr) || !isWord(tr[i+len(wr)])) {
			match := true
			for j := range wr {
				if key(tr[i+j]) != key(wr[j]) {
					match = false
					break
				}
			}
			if match {
				out = append(out, []rune(repl)...)
				i += len(wr)
				found = true
				continue
			}
		}
		out = append(out, tr[i])
		i++
	}
	return string(out), found
}

// phraseSep separates the words of a private phrase in the text: a space, a
// hyphen, a slash, an underscore, or nothing at all ("Globex-Corporation",
// "GlobexCorporation", "Globex_Corporation").
func phraseSep(r rune) bool { return r == ' ' || r == '-' || r == '/' || r == '_' }

// replacePhrase replaces whole occurrences of the (possibly multi-word)
// private phrase w, ignoring accents, case, and the separator between its
// words. A single-word w falls back to replaceName.
func replacePhrase(text, w, repl string) (string, bool) {
	parts := strings.FieldsFunc(w, phraseSep)
	if len(parts) <= 1 {
		return replaceName(text, w, repl, false)
	}
	tr := []rune(text)
	var out []rune
	found := false
	for i := 0; i < len(tr); {
		if j, ok := matchPhraseAt(tr, i, parts); ok && (i == 0 || !isWord(tr[i-1])) && (j == len(tr) || !isWord(tr[j])) {
			out = append(out, []rune(repl)...)
			i = j
			found = true
			continue
		}
		out = append(out, tr[i])
		i++
	}
	return string(out), found
}

// matchPhraseAt tries to match parts at tr[i:], each pair of parts joined by
// a run of separator runes (phraseSep, e.g. "Globex  Corporation") or none.
// It returns the end index.
func matchPhraseAt(tr []rune, i int, parts []string) (int, bool) {
	for pi, part := range parts {
		pr := []rune(part)
		if i+len(pr) > len(tr) {
			return 0, false
		}
		for _, r := range pr {
			if fold(tr[i]) != fold(r) {
				return 0, false
			}
			i++
		}
		if pi < len(parts)-1 {
			for i < len(tr) && phraseSep(tr[i]) {
				i++
			}
		}
	}
	return i, true
}

var anchorRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

// URL keeps a link only if it is a plain public https address with
// nothing private in it. Anything else is dropped and flagged.
func (s *Scrubber) URL(raw string) (string, []Flag, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil, false
	}
	cleaned, flags, hold := s.Text("url", raw)
	// check the decoded form too: %3D, %40 and friends hide secrets
	if dec, err := url.QueryUnescape(raw); err != nil {
		flags = append(flags, Flag{Field: "url", Kind: "url", Note: "link cannot be decoded"})
	} else if dec != raw {
		_, f2, h2 := s.Text("url", dec)
		flags, hold = append(flags, f2...), hold || h2
	}
	if len(flags) > 0 {
		return "", append(flags, Flag{Field: "url", Kind: "url", Note: "link dropped"}), hold
	}
	u, err := url.Parse(raw)
	bad := err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Port() != "" || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery // a query string is a doubt: it may carry a token
	if !bad && u.Fragment != "" && (!anchorRe.MatchString(u.Fragment) || randomish(u.Fragment) || len(u.Fragment) >= 12 && valueRandom("x:"+u.Fragment)) {
		bad = true // a fragment may carry a token: only plain anchors like #part-2
	}
	if !bad {
		for _, part := range strings.Split(u.EscapedPath(), "/") {
			if strings.ContainsAny(part, "=;@") || randomish(part) || len(part) >= 12 && valueRandom("x:"+part) {
				bad = true
			}
		}
	}
	if !bad {
		h := strings.ToLower(u.Hostname())
		if net.ParseIP(h) != nil || !strings.Contains(h, ".") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") ||
			strings.HasSuffix(h, ".internal") || strings.HasSuffix(h, ".home") || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".test") {
			bad = true
		}
	}
	if bad {
		return "", []Flag{{Field: "url", Kind: "url", Note: "not a plain public https link; dropped"}}, false
	}
	return cleaned, nil, false
}
