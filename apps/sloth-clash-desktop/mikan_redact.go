package main

import (
	"cmp"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Cleaning a problem report on this device before it leaves it (mikan #303,
// item 4). The provider's admin reads the report, and the logs of a VPN app
// hold keys: the subscription's own, and those of whatever else the app
// connects to. The panel cleans a report again (mikan contract §5.2), but what
// never leaves the device cannot leak on the way or from the panel's backups.
// Hosts, ports and the words of the logs stay: a report is read to see what
// failed, and the provider knows its own servers.

// redactMask takes the place of whatever is cut out.
const redactMask = "•••"

// redactMinSecret is the shortest secret replaced as it is: a shorter one would
// be found inside ordinary words and blank the logs. The patterns below still
// catch it by its name (password: x).
const redactMinSecret = 6

// redactMinLinkPart is the shortest segment of a subscription link's path, or
// value of its query, taken for a secret of its own: a token or a key, not
// "sub" or "clash".
const redactMinLinkPart = 16

// redactKeyNames are the names whose values are secrets, in any case; words of
// their own may stand before them (access_token, X-Hwid).
const redactKeyNames = `(?:pre[-_]?shared[-_]?key|private[-_]?key|obfs[-_]?password|short[-_]?id|auth[-_]?str|authorization|password|passwd|secret|token|uuid|hwid|auth|pass|psk|sid)`

// redactStems are what a line holds, in lower case, when one of
// redactKeyNames may stand in it.
var redactStems = []string{"pass", "uuid", "secret", "token", "psk", "key", "short", "auth", "hwid", "sid"}

// redactBodyKeys are the fields of a proxy in the subscription's body whose
// values are secrets, written with "-" ("auth_str" counts as "auth-str").
var redactBodyKeys = map[string]bool{
	"password": true, "uuid": true, "private-key": true, "pre-shared-key": true, "psk": true,
	"auth": true, "auth-str": true, "obfs-password": true, "token": true, "short-id": true,
}

var (
	// A private key in PEM, to its end or, cut short, to the end of the text.
	redactPEMRe = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|\z)`)
	// name: value, name=value, name="value", "name": "value", and \"name\":\"value\"
	// of JSON inside a quoted value; the quotes stay. An HTTP scheme goes with
	// its credentials.
	redactPairRe = regexp.MustCompile(`(?i)(\b(?:[a-z0-9]+[-_.])*` + redactKeyNames + `\\?["']?[ \t]*[:=][ \t]*)` +
		`(?:(")(?:[^"\\\n]|\\.)+"|(\\")(?:[^"\\\n]|\\[^"\n])+\\"|(')[^'\n]+'|(?:(?:basic|bearer|digest)[ \t]+)?[^\s"'\\,;&{}\[\]()<>]+)`)
	redactBearerRe = regexp.MustCompile(`(?i)\b(bearer)[ \t]+[A-Za-z0-9._~+/=-]{6,}`)
	redactUUIDRe   = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	// A terminal's colour and cursor sequence: its ESC alone would go with the
	// control characters and leave "[31m" behind.
	redactANSIRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
)

// redactHomeRe finds the user's home directory in a text, as written by the
// system, with forward slashes and JSON-escaped (case-insensitive on Windows);
// the character after it is kept. nil when the home is unknown or too short to
// tell from other text.
var redactHomeRe = sync.OnceValue(func() *regexp.Regexp {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 3 {
		return nil
	}
	forms := []string{home, filepath.ToSlash(home), strings.ReplaceAll(home, `\`, `\\`)}
	slices.SortFunc(forms, redactLongestFirst)
	forms = slices.Compact(forms)
	for i, f := range forms {
		forms[i] = regexp.QuoteMeta(f)
	}
	flags := ""
	if runtime.GOOS == "windows" {
		flags = "(?i)"
	}
	return regexp.MustCompile(flags + `(?:` + strings.Join(forms, "|") + `)([^\p{L}\p{N}_-]|\z)`)
})

// redactReport cleans s for a problem report: what is not text goes first
// (redactControl), then a private key and the home directory, then, line by
// line, every link down to scheme://host, each of secrets as it is (the
// longest first) and whatever has the look of a key: a bearer token, the value
// of a secret's name, a UUID, an age identity. Links go before the secrets so
// that a subscription's link keeps its host and loses its token.
func redactReport(s string, secrets []string) string {
	s = redactControl(s)
	if strings.Contains(s, "PRIVATE KEY") {
		s = redactPEMRe.ReplaceAllLiteralString(s, redactMask)
	}
	if re := redactHomeRe(); re != nil {
		s = re.ReplaceAllString(s, "~${1}")
	}
	known := redactSecretsReplacer(secrets)
	var b strings.Builder
	b.Grow(len(s))
	for line := range strings.Lines(s) {
		b.WriteString(redactLine(line, known))
	}
	return b.String()
}

// redactLine cleans a line: its links, the known secrets (none when known is
// nil), then each pattern only when the line has what it needs: most lines of
// a log hold none of them, and a report's logs run to a quarter of a megabyte.
func redactLine(line string, known *strings.Replacer) string {
	if strings.Contains(line, "://") {
		line = urlInTextRe.ReplaceAllStringFunc(line, redactLink)
	}
	if known != nil {
		line = known.Replace(line)
	}
	lower := strings.ToLower(line)
	if strings.Contains(lower, "bearer") {
		line = redactBearerRe.ReplaceAllString(line, "${1} "+redactMask)
	}
	if strings.ContainsAny(line, ":=") && slices.ContainsFunc(redactStems, func(stem string) bool { return strings.Contains(lower, stem) }) {
		line = redactPairRe.ReplaceAllString(line, "${1}${2}${3}${4}"+redactMask+"${2}${3}${4}")
	}
	if redactMayHoldUUID(line) {
		line = redactUUIDRe.ReplaceAllLiteralString(line, redactMask)
	}
	if strings.Contains(lower, "age-secret-key-1") {
		line = ageSecretKeyRe.ReplaceAllLiteralString(line, redactMask)
	}
	return line
}

// redactMayHoldUUID reports four dashes five apart, as a UUID has them.
func redactMayHoldUUID(line string) bool {
	for i := 0; i+15 < len(line); i++ {
		if line[i] == '-' && line[i+5] == '-' && line[i+10] == '-' && line[i+15] == '-' {
			return true
		}
	}
	return false
}

// redactLink cuts a link to scheme://host: its credentials, path, query and
// fragment are where tokens and keys travel. A host that is no host name or
// address goes too: a vmess:// or an old ss:// link holds base64 of the whole
// server there, its key included.
func redactLink(link string) string {
	u, err := url.Parse(link)
	if err == nil && u.Host != "" && !redactPlainHost(u.Hostname()) {
		return u.Scheme + "://" + redactMask
	}
	return redactURLToHost(link)
}

// redactPlainHost reports a host as servers have them: an IP address, or
// letters, digits, dots, "-" and "_" with a dot or at most 15 of them (a name
// on the local network).
func redactPlainHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	for _, r := range host {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '-' && r != '_' {
			return false
		}
	}
	return host != "" && (strings.Contains(host, ".") || len(host) <= 15)
}

// redactControl leaves text alone: invalid UTF-8 becomes U+FFFD, terminal
// sequences and control characters go but the line breaks and tabs (a CR of a
// Windows line end goes too).
func redactControl(s string) string {
	s = strings.ToValidUTF8(s, string(utf8.RuneError))
	if strings.IndexByte(s, 0x1b) >= 0 {
		s = redactANSIRe.ReplaceAllLiteralString(s, "")
	}
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s)
}

// redactSecretsReplacer replaces each of secrets, the longest first, so that a
// secret that holds another goes whole; nil when none is long enough. Secrets
// shorter than redactMinSecret letters are left to the patterns, and a secret
// never holds a line break (links, keys, identities), so it is found line by
// line.
func redactSecretsReplacer(secrets []string) *strings.Replacer {
	long := slices.DeleteFunc(slices.Clone(secrets), func(v string) bool {
		return utf8.RuneCountInString(v) < redactMinSecret || strings.Contains(v, "\n")
	})
	if len(long) == 0 {
		return nil
	}
	slices.SortFunc(long, redactLongestFirst)
	long = slices.Compact(long)
	pairs := make([]string, 0, 2*len(long))
	for _, v := range long {
		pairs = append(pairs, v, redactMask)
	}
	return strings.NewReplacer(pairs...)
}

// redactLongestFirst orders strings the longest first, equal ones together.
func redactLongestFirst(a, b string) int {
	return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b))
}

// mikanReportSecrets gathers what a report is cleaned of as it is: every
// profile's link (as stored, normalized, and its long path segments and query
// values), every age identity, this device's HWID, the core's API secret and
// the keys of the active subscription's servers.
func mikanReportSecrets(a *App) []string {
	a.mu.RLock()
	links := make([]string, 0, len(a.profiles))
	var ageKeys []string
	for _, p := range a.profiles {
		links = append(links, p.URL)
		ageKeys = append(ageKeys, p.AgeSecretKey)
	}
	activeID, coreSecret := a.state.Profile.ActiveProfileID, a.coreSecret
	a.mu.RUnlock()

	var out []string
	for _, link := range links {
		out = append(out, redactLinkSecrets(link)...)
	}
	out = append(out, ageKeys...)
	out = append(out, subscriptionDeviceIdentityCurrent().HWID, coreSecret)
	body, err := redactBodySecrets(activeID)
	if err != nil {
		a.appendRuntimeDiag("mikan.report", "body_unreadable")
	}
	return append(out, body...)
}

// redactLinkSecrets is a subscription link as secrets: whole, normalized, and
// each path segment and query value of redactMinLinkPart letters or more,
// escaped and not.
func redactLinkSecrets(link string) []string {
	link = strings.TrimSpace(link)
	if link == "" {
		return nil
	}
	out := []string{link}
	if norm, err := normalizeSubscriptionURL(link); err == nil {
		out = append(out, norm)
		link = norm
	}
	u, err := url.Parse(link)
	if err != nil {
		return out
	}
	parts := append(strings.Split(u.EscapedPath(), "/"), strings.Split(u.Path, "/")...)
	for _, raw := range strings.Split(u.RawQuery, "&") {
		_, value, _ := strings.Cut(raw, "=")
		parts = append(parts, value)
		if v, err := url.QueryUnescape(value); err == nil {
			parts = append(parts, v)
		}
	}
	if pw, ok := u.User.Password(); ok {
		parts = append(parts, pw)
	}
	for _, part := range parts {
		if utf8.RuneCountInString(part) >= redactMinLinkPart {
			out = append(out, part)
		}
	}
	return out
}

// redactBodySecrets are the keys of the servers in a profile's cached
// subscription body (redactBodyKeys at any depth of each proxy). No cached body
// is no error: a profile the core fetches itself has none.
func redactBodySecrets(profileID string) ([]string, error) {
	if strings.TrimSpace(profileID) == "" {
		return nil, nil
	}
	root, err := slothDataRoot()
	if err != nil {
		return nil, err
	}
	body := readSubscriptionBodyCache(filepath.Join(root, "runtime", profileID))
	if len(body) == 0 {
		return nil, nil
	}
	doc, err := parseClashDocToMap(body)
	if err != nil {
		return nil, err
	}
	var out []string
	proxies, _ := doc["proxies"].([]any)
	for _, p := range proxies {
		out = redactCollect(p, out)
	}
	return out, nil
}

// redactCollect adds to out the values of redactBodyKeys found in v, a decoded
// YAML node, at any depth (reality-opts: short-id, peers: pre-shared-key).
func redactCollect(v any, out []string) []string {
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			out = redactCollectField(k, child, out)
		}
	case []any:
		for _, child := range node {
			out = redactCollect(child, out)
		}
	}
	return out
}

// redactCollectField adds the value of field k when k names a secret and its
// value is a scalar, else what the value holds.
func redactCollectField(k string, child any, out []string) []string {
	if s := redactScalar(child); s != "" && redactBodyKeys[strings.ReplaceAll(strings.ToLower(k), "_", "-")] {
		return append(out, s)
	}
	return redactCollect(child, out)
}

// redactScalar is a YAML scalar as text ("" for a map or a list): a password
// of digits is decoded as a number.
func redactScalar(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case int, int64, uint64, float64:
		return fmt.Sprint(s)
	}
	return ""
}
