package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
)

// What a route can match besides applications. Route.Sites keeps these as short
// strings a person can read: "youtube.com" (the domain and its subdomains),
// "=api.example.com" (that host only), "*.example.com", "keyword:video",
// "geosite:discord", "geoip:ru" and "1.2.3.0/24". parseRouteSite also accepts
// what people paste: an address with scheme and path, or a mihomo rule.

type routeSiteKind int

const (
	siteSuffix routeSiteKind = iota
	siteExact
	siteWildcard
	siteKeyword
	siteGeosite
	siteGeoip
	siteIP
)

const (
	geositeDB = "geosite.dat"
	geoipDB   = "geoip.dat"
)

type routeSite struct {
	kind  routeSiteKind
	value string
}

// routeSiteRuleKinds are the mihomo rule types a pasted rule may have. Regex
// rules are left out on purpose: one the core cannot compile rejects the whole
// config, and Go's regexp cannot tell in advance.
var routeSiteRuleKinds = map[string]routeSiteKind{
	"DOMAIN":          siteExact,
	"DOMAIN-SUFFIX":   siteSuffix,
	"DOMAIN-WILDCARD": siteWildcard,
	"DOMAIN-KEYWORD":  siteKeyword,
	"GEOSITE":         siteGeosite,
	"GEOIP":           siteGeoip,
	"IP-CIDR":         siteIP,
	"IP-CIDR6":        siteIP,
}

var (
	routeHostPattern     = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*$`)
	routeWildcardPattern = regexp.MustCompile(`^[a-z0-9_*?.-]+$`)
	routeKeywordPattern  = regexp.MustCompile(`^[a-z0-9_.-]+$`)
	routeGeoPattern      = regexp.MustCompile(`^[a-z0-9_-][a-z0-9!_-]*$`)
)

// parseRouteSite reads one site as typed or pasted, or as Route.Sites stores it.
func parseRouteSite(raw string) (routeSite, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return routeSite{}, errors.New("empty site")
	}
	if tp, rest, ok := strings.Cut(text, ","); ok {
		kind, known := routeSiteRuleKinds[strings.ToUpper(strings.TrimSpace(tp))]
		if !known {
			return routeSite{}, fmt.Errorf("unsupported rule type %q", tp)
		}
		// The target and options of a pasted rule do not matter here.
		payload, _, _ := strings.Cut(rest, ",")
		return newRouteSite(kind, payload)
	}
	lower := strings.ToLower(text)
	for prefix, kind := range map[string]routeSiteKind{"geosite:": siteGeosite, "geoip:": siteGeoip, "keyword:": siteKeyword} {
		if strings.HasPrefix(lower, prefix) {
			return newRouteSite(kind, text[len(prefix):])
		}
	}
	if strings.HasPrefix(text, "=") {
		return newRouteSite(siteExact, text[1:])
	}
	if _, err := netip.ParsePrefix(text); err == nil {
		return newRouteSite(siteIP, text)
	}
	host := routeSiteHost(text)
	if _, err := netip.ParseAddr(host); err == nil {
		return newRouteSite(siteIP, host)
	}
	if strings.ContainsAny(host, "*?") {
		return newRouteSite(siteWildcard, host)
	}
	return newRouteSite(siteSuffix, host)
}

// routeSiteHost keeps only the host of a pasted address.
func routeSiteHost(text string) string {
	host := text
	if _, after, ok := strings.Cut(host, "://"); ok {
		host = after
	}
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if _, err := netip.ParseAddr(host); err == nil {
		return host
	}
	host = strings.TrimPrefix(host, "+.")
	host = strings.TrimPrefix(host, ".")
	return strings.TrimPrefix(strings.ToLower(host), "www.")
}

// newRouteSite validates a value of a known kind. The checks are strict because
// one line the core cannot parse rejects the whole config, not just the route.
func newRouteSite(kind routeSiteKind, value string) (routeSite, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	ok := false
	switch kind {
	case siteSuffix, siteExact:
		value = strings.TrimSuffix(value, ".")
		ascii, err := routeHostToASCII(value)
		ok = err == nil && routeHostPattern.MatchString(ascii)
	case siteWildcard:
		value = strings.TrimSuffix(value, ".")
		ascii, err := routeHostToASCII(value)
		// A pattern of wildcards alone would catch every site.
		ok = err == nil && routeWildcardPattern.MatchString(ascii) && strings.ContainsAny(ascii, "*?") && strings.Trim(ascii, "*?.") != ""
	case siteKeyword:
		ok = routeKeywordPattern.MatchString(value)
	case siteGeosite, siteGeoip:
		ok = routeGeoPattern.MatchString(value)
	case siteIP:
		if prefix, err := netip.ParsePrefix(value); err == nil {
			value, ok = prefix.Masked().String(), true
		} else if addr, err := netip.ParseAddr(value); err == nil {
			value, ok = netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()).String(), true
		}
	}
	if !ok {
		return routeSite{}, fmt.Errorf("bad site %q", value)
	}
	return routeSite{kind: kind, value: value}, nil
}

// routeHostToASCII is what the core compares against: it sees hosts as DNS and
// TLS carry them, so a rule for "почта.рф" needs the punycode form.
func routeHostToASCII(host string) (string, error) {
	labels := strings.Split(host, ".")
	for i, label := range labels {
		// Plain ASCII labels stay as they are: idna rejects real hosts such as
		// r1---sn-abc.googlevideo.com.
		if strings.ContainsAny(label, "*?") || strings.IndexFunc(label, func(c rune) bool { return c > 127 }) < 0 {
			continue
		}
		ascii, err := idna.Lookup.ToASCII(label)
		if err != nil {
			return "", err
		}
		labels[i] = ascii
	}
	return strings.Join(labels, "."), nil
}

// String is the form Route.Sites stores; parseRouteSite reads it back unchanged.
func (s routeSite) String() string {
	switch s.kind {
	case siteExact:
		return "=" + s.value
	case siteKeyword:
		return "keyword:" + s.value
	case siteGeosite:
		return "geosite:" + s.value
	case siteGeoip:
		return "geoip:" + s.value
	}
	return s.value
}

// geoDB names the geo database the site depends on, "" for none.
func (s routeSite) geoDB() string {
	switch s.kind {
	case siteGeosite:
		return geositeDB
	case siteGeoip:
		return geoipDB
	}
	return ""
}

// routeMatcher is one condition of a rule in the core's syntax.
type routeMatcher struct {
	ruleType string
	payload  string
	// noResolve keeps an IP rule from resolving the domain of every connection
	// it looks at: routes come first, so it would see all of them.
	noResolve bool
	// byDomain: matching needs the connection's domain, so under TUN it needs
	// the sniffer for apps that resolve names on their own.
	byDomain bool
}

func (s routeSite) matcher() routeMatcher {
	switch s.kind {
	case siteExact, siteSuffix, siteWildcard:
		ruleType := map[routeSiteKind]string{siteExact: "DOMAIN", siteSuffix: "DOMAIN-SUFFIX", siteWildcard: "DOMAIN-WILDCARD"}[s.kind]
		// Already validated; an error cannot get here.
		ascii, _ := routeHostToASCII(s.value)
		return routeMatcher{ruleType: ruleType, payload: ascii, byDomain: true}
	case siteKeyword:
		return routeMatcher{ruleType: "DOMAIN-KEYWORD", payload: s.value, byDomain: true}
	case siteGeosite:
		return routeMatcher{ruleType: "GEOSITE", payload: s.value, byDomain: true}
	case siteGeoip:
		return routeMatcher{ruleType: "GEOIP", payload: s.value, noResolve: true}
	}
	return routeMatcher{ruleType: "IP-CIDR", payload: s.value, noResolve: true}
}

// appRouteMatcher matches a full executable path by path, a bare name by name.
func appRouteMatcher(app string) routeMatcher {
	if strings.ContainsAny(app, `\/`) {
		return routeMatcher{ruleType: "PROCESS-PATH", payload: app}
	}
	return routeMatcher{ruleType: "PROCESS-NAME", payload: app}
}

// ruleLine is the matcher as a rule of its own.
func (m routeMatcher) ruleLine(target string) string {
	line := m.ruleType + "," + m.payload + "," + target
	if m.noResolve {
		line += ",no-resolve"
	}
	return line
}

// logicPart is the matcher inside an AND / OR rule, which has no target.
func (m routeMatcher) logicPart() string {
	part := m.ruleType + "," + m.payload
	if m.noResolve {
		part += ",no-resolve"
	}
	return "(" + part + ")"
}

// routeLogicGroup is one operand of the AND: the matcher, or an OR of several.
func routeLogicGroup(matchers []routeMatcher) string {
	if len(matchers) == 1 {
		return matchers[0].logicPart()
	}
	parts := make([]string, len(matchers))
	for i, m := range matchers {
		parts[i] = m.logicPart()
	}
	return "(OR,(" + strings.Join(parts, ",") + "))"
}

// routeRuleLines turns a route's matchers into rules. Apart, each matcher is a
// rule, so the Rules screen shows them one by one. With SitesInApps it is one
// rule that needs both, and never one of the two alone: losing the sites must
// not turn "these sites in Chrome" into "all of Chrome".
func routeRuleLines(r Route, apps, sites []routeMatcher, target string) []string {
	if r.SitesInApps {
		if len(apps) == 0 || len(sites) == 0 {
			return nil
		}
		return []string{"AND,(" + routeLogicGroup(apps) + "," + routeLogicGroup(sites) + ")," + target}
	}
	lines := make([]string, 0, len(apps)+len(sites))
	for _, m := range apps {
		lines = append(lines, m.ruleLine(target))
	}
	for _, m := range sites {
		lines = append(lines, m.ruleLine(target))
	}
	return lines
}

// parensBalanced reports whether a logic rule can carry the text: the core
// matches its parentheses and rejects the whole config if they do not pair up.
func parensBalanced(s string) bool {
	depth := 0
	for _, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}
