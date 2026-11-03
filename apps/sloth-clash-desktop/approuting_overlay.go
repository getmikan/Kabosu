package main

import (
	"path/filepath"
	"strings"
	"sync"

	"SlothClashDesktop/sharelink"
)

const (
	// appRoutingMarkerKey lists the rules the overlay added, so the next run can
	// take exactly those out: SkipAutoConfig profiles feed their own output back
	// into the pipeline. The core ignores unknown top-level keys.
	appRoutingMarkerKey = "x-sloth-app-routing"
	// routeSnifferMarkerKey keeps the sniffer block the overlay replaced, for the
	// same reason. It is null when there was none.
	routeSnifferMarkerKey = "x-sloth-route-sniffer"
)

// AppRoutingIssue is something the last generated config could not honour;
// the UI words it from Kind.
type AppRoutingIssue struct {
	// Kind: keychain | badLink | noVpnGroup (the proxy is unusable),
	// proxyBlocked | serverMissing (the route's traffic is blocked), siteUnknown
	// (a site of the route is not in the geo databases and does nothing),
	// processLookupOn | snifferOn (off in the settings and turned on for the
	// routes).
	Kind    string `json:"kind"`
	Proxy   string `json:"proxy,omitempty"`
	RouteID string `json:"routeId,omitempty"`
	Route   string `json:"route,omitempty"`
	Server  string `json:"server,omitempty"`
	Site    string `json:"site,omitempty"`
}

var (
	appRoutingIssuesMu sync.RWMutex
	appRoutingIssues   []AppRoutingIssue
)

func setAppRoutingIssues(issues []AppRoutingIssue) {
	appRoutingIssuesMu.Lock()
	appRoutingIssues = issues
	appRoutingIssuesMu.Unlock()
}

// currentAppRoutingIssues is what the last config write reported.
func currentAppRoutingIssues() []AppRoutingIssue {
	appRoutingIssuesMu.RLock()
	defer appRoutingIssuesMu.RUnlock()
	return appRoutingIssues
}

// applyAppRoutingOverlay adds the user's proxies to `proxies:` and the rules of
// the enabled routes in front of every other rule, so the routes win over the
// subscription, the templates and the profile script.
//
// A route that cannot be honoured (its proxy's secret is unreadable, "via VPN"
// has no VPN group to go through, its server is not in this profile) becomes
// REJECT plus an issue: its traffic stays blocked instead of slipping out some
// other way. dataDir holds the geo databases the core will load.
func applyAppRoutingOverlay(m map[string]any, settings AppRoutingSettings, secrets proxySecrets, dataDir string) []AppRoutingIssue {
	removePreviousAppRouting(m)
	if len(settings.Proxies) == 0 && len(settings.Routes) == 0 {
		return nil
	}

	known := knownRulePolicies(m)
	vpnGroup := ruleMatchTarget(m)
	switch vpnGroup {
	case "DIRECT", "REJECT", "REJECT-DROP", "PASS":
		vpnGroup = ""
	}

	var issues []AppRoutingIssue
	usable := map[string]bool{}
	proxies, _ := m["proxies"].([]any)
	for _, p := range settings.Proxies {
		entry, issue := customProxyEntry(p, secrets, vpnGroup)
		if issue != "" {
			issues = append(issues, AppRoutingIssue{Kind: issue, Proxy: p.Name})
			continue
		}
		proxies = append(proxies, entry)
		usable[p.ID] = true
	}
	m["proxies"] = proxies

	var added []any
	byProcess, byDomain := false, false
	for _, r := range settings.Routes {
		if r.Disabled {
			continue
		}
		target, issue := routeTarget(r, settings.Proxies, usable, known)
		if issue != nil {
			issues = append(issues, *issue)
		}
		apps, sites, unknown := routeMatchers(r, dataDir)
		for _, site := range unknown {
			issues = append(issues, AppRoutingIssue{Kind: "siteUnknown", RouteID: r.ID, Route: routeLabel(r), Site: site})
		}
		lines := routeRuleLines(r, apps, sites, target)
		for _, line := range lines {
			added = append(added, line)
		}
		if len(lines) == 0 {
			continue
		}
		byProcess = byProcess || len(apps) > 0
		for _, site := range sites {
			byDomain = byDomain || site.byDomain
		}
	}
	if len(added) > 0 {
		rules, _ := m["rules"].([]any)
		m["rules"] = append(append([]any{}, added...), rules...)
		m[appRoutingMarkerKey] = added
	}
	// PROCESS rules never match with process lookup off.
	if mode, _ := m["find-process-mode"].(string); byProcess && strings.EqualFold(mode, "off") {
		m["find-process-mode"] = "strict"
		issues = append(issues, AppRoutingIssue{Kind: "processLookupOn"})
	}
	if byDomain && ensureRouteSniffer(m) {
		issues = append(issues, AppRoutingIssue{Kind: "snifferOn"})
	}
	return issues
}

// routeMatchers reads a route's apps and sites into matchers. What the core
// would refuse, and with it the whole config, comes back in unknown instead.
func routeMatchers(r Route, dataDir string) (apps, sites []routeMatcher, unknown []string) {
	for _, app := range r.Apps {
		if routeAppValid(app) && (!r.SitesInApps || parensBalanced(app)) {
			apps = append(apps, appRouteMatcher(app))
		} else {
			unknown = append(unknown, app)
		}
	}
	for _, raw := range r.Sites {
		site, err := parseRouteSite(raw)
		if err != nil {
			unknown = append(unknown, raw)
			continue
		}
		if db := site.geoDB(); db != "" {
			names, err := readGeoCategories(filepath.Join(dataDir, db))
			if err != nil || !names[site.value] {
				unknown = append(unknown, raw)
				continue
			}
		}
		sites = append(sites, site.matcher())
	}
	return apps, sites, unknown
}

// ensureRouteSniffer makes sure the core recovers domains from traffic. Browsers
// with secure DNS and apps with their own resolver connect by plain IP, so under
// TUN a domain rule only sees them through the sniffer. It reports whether the
// config had it explicitly off, which the user should hear about.
func ensureRouteSniffer(m map[string]any) (wasOff bool) {
	block, _ := m["sniffer"].(map[string]any)
	enabled, set := block["enable"].(bool)
	if enabled && snifferHasTargets(block) {
		return false
	}
	var previous any
	if block != nil {
		previous = cloneStringMap(block)
	} else {
		block = map[string]any{}
	}
	m[routeSnifferMarkerKey] = previous
	block["enable"] = true
	if !snifferHasTargets(block) {
		addSnifferTargets(block)
		// The rules only need to see the domain: where other traffic goes stays
		// what the app asked for.
		block["override-destination"] = false
	}
	m["sniffer"] = block
	return set && !enabled
}

// snifferHasTargets: `enable: true` alone sniffs nothing, the core only looks at
// the protocols and ports listed under `sniff` (or the older `sniffing`).
func snifferHasTargets(block map[string]any) bool {
	for _, key := range []string{"sniff", "sniffing"} {
		switch v := block[key].(type) {
		case map[string]any:
			if len(v) > 0 {
				return true
			}
		case []any:
			if len(v) > 0 {
				return true
			}
		}
	}
	return false
}

func addSnifferTargets(block map[string]any) {
	block["sniff"] = map[string]any{
		"HTTP": map[string]any{"ports": []any{80, "8080-8880"}},
		"TLS":  map[string]any{"ports": []any{443, 8443}},
		"QUIC": map[string]any{"ports": []any{443, 8443}},
	}
}

func cloneStringMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// removePreviousAppRouting takes out what an earlier run of the overlay put
// into this config.
func removePreviousAppRouting(m map[string]any) {
	if prev, ok := m[appRoutingMarkerKey].([]any); ok {
		drop := map[string]bool{}
		for _, r := range prev {
			if s, ok := r.(string); ok {
				drop[s] = true
			}
		}
		if rules, ok := m["rules"].([]any); ok {
			kept := make([]any, 0, len(rules))
			for _, r := range rules {
				if s, ok := r.(string); ok && drop[s] {
					continue
				}
				kept = append(kept, r)
			}
			m["rules"] = kept
		}
	}
	delete(m, appRoutingMarkerKey)
	if previous, ok := m[routeSnifferMarkerKey]; ok {
		if previous == nil {
			delete(m, "sniffer")
		} else {
			m["sniffer"] = previous
		}
		delete(m, routeSnifferMarkerKey)
	}
	if proxies, ok := m["proxies"].([]any); ok {
		kept := make([]any, 0, len(proxies))
		for _, p := range proxies {
			if pm, ok := p.(map[string]any); ok {
				if name, _ := pm["name"].(string); strings.HasPrefix(name, customProxyNamePrefix) {
					continue
				}
			}
			kept = append(kept, p)
		}
		m["proxies"] = kept
	}
}

// ruleMatchTarget is the policy of the final MATCH rule: where everything
// without a more specific rule goes, i.e. the VPN.
func ruleMatchTarget(m map[string]any) string {
	rules, _ := m["rules"].([]any)
	for i := len(rules) - 1; i >= 0; i-- {
		line, _ := rules[i].(string)
		head, _, _ := strings.Cut(strings.TrimSpace(line), ",")
		if h := strings.ToUpper(strings.TrimSpace(head)); h == "MATCH" || h == "FINAL" {
			return extractRulePolicyToken(line)
		}
	}
	return ""
}

// customProxyEntry is the proxy's `proxies:` entry, or the issue kind that
// makes it unusable.
func customProxyEntry(p CustomProxy, secrets proxySecrets, vpnGroup string) (map[string]any, string) {
	var entry map[string]any
	if p.IsLink() {
		link, err := secrets.Get(p.ID)
		if err != nil || strings.TrimSpace(link) == "" {
			return nil, "keychain"
		}
		parsed, err := sharelink.ParseLink(link)
		if err != nil {
			return nil, "badLink"
		}
		entry = parsed
		entry["name"] = customProxyConfigName(p)
	} else {
		entry = map[string]any{
			"name":   customProxyConfigName(p),
			"type":   p.Type,
			"server": p.Server,
			"port":   p.Port,
		}
		if p.Type == "socks5" {
			entry["udp"] = true
		}
		if p.Username != "" {
			password, err := secrets.Get(p.ID)
			if err != nil {
				return nil, "keychain"
			}
			entry["username"] = p.Username
			entry["password"] = password
		}
	}
	if p.IsViaVPN() {
		if vpnGroup == "" {
			return nil, "noVpnGroup"
		}
		entry["dialer-proxy"] = vpnGroup
	}
	return entry, ""
}

// routeTarget resolves a route to a rule policy, or to REJECT with the issue
// that blocks it.
func routeTarget(r Route, proxies []CustomProxy, usable map[string]bool, known map[string]bool) (string, *AppRoutingIssue) {
	switch {
	case r.Target == routeTargetDirect:
		return "DIRECT", nil
	case r.Target == routeTargetReject:
		return "REJECT", nil
	case strings.HasPrefix(r.Target, routeTargetServerPrefix):
		name := strings.TrimPrefix(r.Target, routeTargetServerPrefix)
		if known[name] {
			return name, nil
		}
		return "REJECT", &AppRoutingIssue{Kind: "serverMissing", RouteID: r.ID, Route: routeLabel(r), Server: name}
	}
	id := strings.TrimPrefix(r.Target, routeTargetProxyPrefix)
	p, ok := findCustomProxy(proxies, id)
	if ok && usable[id] {
		return customProxyConfigName(p), nil
	}
	return "REJECT", &AppRoutingIssue{Kind: "proxyBlocked", RouteID: r.ID, Route: routeLabel(r), Proxy: p.Name}
}
