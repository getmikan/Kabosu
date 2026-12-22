package main

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	dlib "github.com/Nemu-x/desync"

	"SlothClashDesktop/internal/desync"
)

// The Desync overlay writes the generated routes of the profile's Desync
// settings into a config: hidden select groups of "type: desync" candidates
// (KABOSU-DESYNC-*), and the rules sending the services' domains to them.
// The profile body is never edited. Only generated entries (marked with
// desync.ManagedKey, and the rules naming a generated group) are replaced, so
// a SkipAutoConfig profile that feeds its own output back in, or a user
// script, cannot leave stale or duplicate routes behind.

// desyncRuntimeSettings is the part of the Desync settings the overlay reads:
// whether it is on and which routes it generates.
type desyncRuntimeSettings struct {
	Enabled    bool
	YouTube    bool
	Discord    bool
	DiscordUDP bool
	// Custom is the enabled entries of the user's rules and popular
	// services, already validated (a domain goes into rules verbatim), in
	// the user's order.
	Custom []desyncCustomRoute
	// Caps is what the desync library implements on the OS the core runs
	// on: strategies needing anything else are not generated (the core
	// rejects the whole config with them). Zero means desync.Platform.
	Caps dlib.Capabilities
}

// desyncCustomRoute is one enabled entry of the user's rules: its stable ID
// (which names the group) and what it matches, or the ID of a popular service
// (desync.Services; Domain is then empty and the domains are the catalog's).
type desyncCustomRoute struct {
	ID     string
	Domain string
	Preset string
	// Kind is what a user rule matches: "" or desyncKindSuffix (Domain and
	// its subdomains), desyncKindDomain (exactly Domain) or desyncKindProcess
	// (an application by its process name, Process). Unused for a service.
	Kind    string
	Process string
	// Target is where it goes: "" or desyncRouteAuto (a Desync group, its
	// strategy found by calibration; a process rule's is the catalog
	// default), desyncRouteVPN (the profile's main proxy group) or
	// desyncRouteDirect.
	Target string
}

// desyncRuntimeFrom is the overlay input of a profile's effective settings.
func desyncRuntimeFrom(d DesyncSettings) desyncRuntimeSettings {
	d = effectiveDesyncSettings(d)
	return desyncRuntimeSettings{Enabled: d.Enabled, YouTube: d.YouTube, Discord: d.Discord, DiscordUDP: d.DiscordUDP, Custom: desyncCustomRoutes(d.Custom), Caps: desyncCaps}
}

// desyncCustomRoutes is the enabled entries (rules and popular services) of
// an (already sanitized) list.
func desyncCustomRoutes(entries []DesyncCustomEntry) []desyncCustomRoute {
	var out []desyncCustomRoute
	for _, e := range entries {
		if e.Enabled {
			route := desyncCustomRoute{ID: e.ID, Domain: e.Domain, Preset: e.Service}
			if e.Service == "" {
				route.Kind, route.Process, route.Target = e.kind(), e.Process, e.route()
			}
			out = append(out, route)
		}
	}
	return out
}

// Which profile's Desync settings a generation writes. The pipeline knows
// only the runtime directory it writes into, so the callers that generate
// for a profile (connect and reload, the profile snapshot, the script
// preview) register that profile's settings for the directory while they
// run. A generation nobody registered (an import's validation, the tests'
// bare pipelines) gets none: Desync stays out of a config it was not chosen
// for.
var desyncGenerations = struct {
	sync.Mutex
	byDir map[string]desyncGeneration
}{byDir: map[string]desyncGeneration{}}

type desyncGeneration struct {
	settings DesyncSettings
	refs     int
}

func desyncGenerationKey(dataDir string) string { return filepath.Clean(dataDir) }

// withDesyncGeneration runs generate with settings as the Desync input of
// every generation into dataDir.
func withDesyncGeneration(dataDir string, settings DesyncSettings, generate func() error) error {
	key := desyncGenerationKey(dataDir)
	desyncGenerations.Lock()
	g := desyncGenerations.byDir[key]
	g.settings, g.refs = settings, g.refs+1
	desyncGenerations.byDir[key] = g
	desyncGenerations.Unlock()
	defer func() {
		desyncGenerations.Lock()
		if g := desyncGenerations.byDir[key]; g.refs <= 1 {
			delete(desyncGenerations.byDir, key)
		} else {
			g.refs--
			desyncGenerations.byDir[key] = g
		}
		desyncGenerations.Unlock()
	}()
	return generate()
}

// desyncSettingsForGeneration is the Desync input registered for dataDir,
// and off when none is.
func desyncSettingsForGeneration(dataDir string) desyncRuntimeSettings {
	desyncGenerations.Lock()
	g, ok := desyncGenerations.byDir[desyncGenerationKey(dataDir)]
	desyncGenerations.Unlock()
	if !ok {
		return desyncRuntimeSettings{}
	}
	return desyncRuntimeFrom(g.settings)
}

// applyDesyncGeneration is the pipeline's Desync step for dataDir.
func applyDesyncGeneration(m map[string]any, dataDir string) {
	applyDesyncOverlay(m, desyncSettingsForGeneration(dataDir), desyncCacheEntries(currentDesktopPrefs().DesyncCache), desyncNetworkKey)
}

func desyncSlice(value any) []any { values, _ := value.([]any); return values }

// applyDesyncOverlay replaces the generated Desync entries of m by the ones s
// selects. cache orders the candidates (the winner cached for this network
// first); networkKey names the network.
func applyDesyncOverlay(m map[string]any, s desyncRuntimeSettings, cache []desync.CacheEntry, networkKey func() string) {
	managedRules := map[string]bool{}
	for _, r := range append(desync.Rules(desync.YouTubeDomains, desync.YouTubeRoute), desync.Rules(desync.DiscordDomains, desync.DiscordRoute)...) {
		managedRules[r] = true
	}
	for _, r := range desync.DiscordUDPRules() {
		managedRules[r] = true
	}
	removed := false
	for _, key := range []string{"proxies", "proxy-groups"} {
		entries := []any{}
		for _, v := range desyncSlice(m[key]) {
			if p, ok := v.(map[string]any); ok && p[desync.ManagedKey] == true {
				removed = true
				continue
			}
			entries = append(entries, v)
		}
		if _, ok := m[key]; ok {
			if key == "proxy-groups" && len(entries) == 0 {
				delete(m, key)
			} else {
				m[key] = entries
			}
		}
	}
	var rules []any
	for _, r := range desyncSlice(m["rules"]) {
		if text, ok := r.(string); ok && (managedRules[text] || isGeneratedDesyncRule(text)) {
			removed = true
			continue
		}
		rules = append(rules, r)
	}
	if !s.Enabled {
		if removed {
			m["rules"] = rules
		}
		return
	}
	proxies := desyncSlice(m["proxies"])
	groups := desyncSlice(m["proxy-groups"])
	// Read before anything is added: only the profile's own rules and groups
	// name its main group.
	vpnTarget := desyncVPNTarget(rules, groups, proxies)
	builtin := []any{}
	caps := s.Caps
	if caps.OS == "" {
		caps = desync.Platform
	}
	network := ""
	if networkKey != nil {
		network = networkKey()
	}
	for _, service := range []string{"voice", "youtube", "discord"} {
		route := ""
		var domains []string
		switch service {
		case "voice":
			if !s.DiscordUDP {
				continue
			}
			route = desync.DiscordUDPRoute
		case "youtube":
			if !s.YouTube {
				continue
			}
			route = desync.YouTubeRoute
			domains = desync.YouTubeDomains
		case "discord":
			if !s.Discord {
				continue
			}
			route = desync.DiscordRoute
			domains = desync.DiscordDomains
		}
		names := []any{}
		for _, c := range desync.Ordered(service, caps, desync.CachedSelection(cache, network, service)) {
			proxies = append(proxies, c.Proxy(route))
			names = append(names, c.Name(route))
		}
		// PASS last: no strategy left (or none this OS can run) falls
		// through to the profile's rules.
		names = append(names, "PASS")
		groups = append(groups, map[string]any{"name": route, "type": "select", "hidden": true, "proxies": names, "default-selected": names[0], desync.ManagedKey: true})
		if service == "voice" {
			for _, r := range desync.DiscordUDPRules() {
				builtin = append(builtin, r)
			}
		} else {
			for _, r := range desync.Rules(domains, route) {
				builtin = append(builtin, r)
			}
		}
	}
	// The user's rules and the popular services: one hidden group per entry,
	// named by its stable ID.
	for _, entry := range s.Custom {
		route := desync.CustomRoute(entry.ID)
		group := map[string]any{"name": route, "type": "select", "hidden": true, desync.ManagedKey: true}
		switch {
		case entry.Preset == "" && entry.Target == desyncRouteVPN:
			// The profile's main group; PASS (the profile's own rules)
			// when it has none.
			member := vpnTarget
			if member == "" {
				member = "PASS"
			}
			group["proxies"] = []any{member}
			group["default-selected"] = member
		case entry.Preset == "" && entry.Target == desyncRouteDirect:
			group["proxies"] = []any{"DIRECT"}
			group["default-selected"] = "DIRECT"
		case entry.Preset == "" && entry.Kind == desyncKindProcess:
			// An application has no address to probe, so calibration
			// cannot test strategies for it: the catalog's first (cheapest)
			// TCP strategy, then PASS (also all there is should this OS
			// run none).
			names := []any{}
			if candidates := desync.Candidates("custom", caps); len(candidates) > 0 {
				proxies = append(proxies, candidates[0].Proxy(route))
				names = append(names, candidates[0].Name(route))
			}
			names = append(names, "PASS")
			group["proxies"] = names
			group["default-selected"] = names[0]
		default:
			// Calibrated: the custom candidates, DIRECT (the site is not
			// blocked) and PASS (nothing works: fall through to the
			// profile's rules).
			cached := desync.CachedSelection(cache, network, desync.CustomService(desync.CustomEntryKey(entry.Domain, entry.Preset)))
			names := []any{}
			for _, c := range desync.Ordered("custom", caps, cached) {
				proxies = append(proxies, c.Proxy(route))
				names = append(names, c.Name(route))
			}
			selected := "DIRECT"
			if len(names) > 0 && cached != desync.DirectID {
				selected = names[0].(string)
			}
			names = append(names, "DIRECT", "PASS")
			group["proxies"] = names
			group["default-selected"] = selected
		}
		groups = append(groups, group)
	}
	// Domain rules (the user's and the popular services') first, so a user's
	// rule for a built-in service's domain overrides the service; then the
	// built-in services; then the application rules, which a rule for the
	// destination beats.
	generated := customDesyncDomainRules(s.Custom)
	generated = append(generated, builtin...)
	generated = append(generated, customDesyncProcessRules(s.Custom)...)
	m["proxies"] = proxies
	m["proxy-groups"] = groups
	m["rules"] = append(generated, rules...)
}

// desyncBuiltinTargets are the core's own outbounds: never a profile's main
// group.
var desyncBuiltinTargets = map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true, "COMPATIBLE": true, "GLOBAL": true}

// desyncVPNTarget is the group a user rule with the VPN target uses: the
// target of the profile's MATCH rule when that is one of its proxy groups or
// proxies, else the first visible proxy group with a member other than the
// core's own outbounds (a profile whose catch-all is DIRECT keeps its proxy
// selector there). "" when the profile has neither (a Desync-only profile).
func desyncVPNTarget(rules, groups, proxies []any) string {
	names := map[string]bool{}
	for _, list := range [][]any{groups, proxies} {
		for _, raw := range list {
			if entry, ok := raw.(map[string]any); ok {
				if name, ok := entry["name"].(string); ok && name != "" {
					names[name] = true
				}
			}
		}
	}
	for _, raw := range rules {
		text, ok := raw.(string)
		if !ok {
			continue
		}
		fields := strings.Split(text, ",")
		if len(fields) < 2 || !strings.EqualFold(strings.TrimSpace(fields[0]), "MATCH") {
			continue
		}
		if target := strings.TrimSpace(fields[1]); names[target] && !desyncBuiltinTargets[strings.ToUpper(target)] {
			return target
		}
		break // the first MATCH ends the rules
	}
	for _, raw := range groups {
		g, ok := raw.(map[string]any)
		if !ok || g["hidden"] == true {
			continue
		}
		name, _ := g["name"].(string)
		if name == "" || desyncBuiltinTargets[strings.ToUpper(name)] {
			continue
		}
		members := desyncSlice(g["proxies"])
		// A group filled from providers or include-all lists no members.
		usable := len(members) == 0 && (g["use"] != nil || g["include-all"] == true || g["include-all-proxies"] == true)
		for _, member := range members {
			if text, ok := member.(string); ok && !desyncBuiltinTargets[strings.ToUpper(strings.TrimSpace(text))] {
				usable = true
				break
			}
		}
		if usable {
			return name
		}
	}
	return ""
}

// desyncUserRule reports a user rule (not a popular service) with the given
// kind.
func desyncUserRule(entry desyncCustomRoute, kind string) bool {
	return entry.Preset == "" && entry.Kind == kind
}

// desyncEntryRules is the rules sending what one matcher (DOMAIN,
// DOMAIN-SUFFIX or PROCESS-NAME and its value) matches to entry's group: TCP
// plus UDP/443 for a Desync target (desync.MatchRules: the candidates reject
// QUIC so the application falls back to TCP, where the transform applies),
// every network for the VPN and direct targets.
func desyncEntryRules(entry desyncCustomRoute, matcher, value string) []any {
	route := desync.CustomRoute(entry.ID)
	if entry.Preset == "" && (entry.Target == desyncRouteVPN || entry.Target == desyncRouteDirect) {
		return []any{matcher + "," + value + "," + route}
	}
	var out []any
	for _, rule := range desync.MatchRules(matcher, value, route) {
		out = append(out, rule)
	}
	return out
}

// customDesyncDomainRules routes the domain entries: the user's domain and
// suffix rules and the popular services' domains. A more specific domain
// (sub.example.org) goes before a broader one (example.org) so both work; at
// equal depth an exact-domain rule goes before a suffix rule and a user's rule
// before a popular service's domain, so the user's choice wins; then the
// user's entry order, and the catalog order within a service.
func customDesyncDomainRules(entries []desyncCustomRoute) []any {
	type routed struct {
		entry  desyncCustomRoute
		domain string
		rank   int
	}
	var ordered []routed
	for _, entry := range entries {
		if desyncUserRule(entry, desyncKindProcess) {
			continue
		}
		rank := 1
		switch {
		case entry.Preset != "":
			rank = 2
		case entry.Kind == desyncKindDomain:
			rank = 0
		}
		for _, domain := range customDesyncDomains(entry, entries) {
			ordered = append(ordered, routed{entry, domain, rank})
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		di, dj := strings.Count(ordered[i].domain, "."), strings.Count(ordered[j].domain, ".")
		if di != dj {
			return di > dj
		}
		return ordered[i].rank < ordered[j].rank
	})
	var out []any
	for _, r := range ordered {
		matcher := "DOMAIN-SUFFIX"
		if desyncUserRule(r.entry, desyncKindDomain) {
			matcher = "DOMAIN"
		}
		out = append(out, desyncEntryRules(r.entry, matcher, r.domain)...)
	}
	return out
}

// customDesyncProcessRules routes the application rules, in the user's order.
func customDesyncProcessRules(entries []desyncCustomRoute) []any {
	var out []any
	for _, entry := range entries {
		if desyncUserRule(entry, desyncKindProcess) {
			out = append(out, desyncEntryRules(entry, "PROCESS-NAME", entry.Process)...)
		}
	}
	return out
}

// customDesyncDomains is the domains entry routes among the enabled entries:
// its own domain, or the service's catalog domains minus those an enabled
// service earlier in the catalog also lists (desync.ServiceOwnedDomains), so
// a shared domain is in exactly one group.
func customDesyncDomains(entry desyncCustomRoute, entries []desyncCustomRoute) []string {
	if entry.Preset == "" {
		return []string{entry.Domain}
	}
	var enabled []string
	for _, e := range entries {
		if e.Preset != "" {
			enabled = append(enabled, e.Preset)
		}
	}
	return desync.ServiceOwnedDomains(entry.Preset, enabled)
}

// isCustomDesyncRule reports a rule targeting a custom-entry group. The
// prefix is ours, so any such rule is a generated one from an earlier pass
// (or a removed entry) and is regenerated from the current settings.
func isCustomDesyncRule(rule string) bool {
	i := strings.LastIndex(rule, ",")
	return i >= 0 && strings.HasPrefix(rule[i+1:], desync.CustomRoutePrefix)
}

// isGeneratedDesyncRule reports a rule sending traffic to any generated
// group: written by an earlier pass, an older build (another rule shape) or
// copied by a hand-edited config. Every generated group is replaced on each
// pass, so such a rule is dropped and regenerated, never left naming a group
// that no longer exists (the core would refuse the whole config).
func isGeneratedDesyncRule(rule string) bool {
	return isCustomDesyncRule(rule) || strings.HasPrefix(extractRulePolicyToken(rule), desync.RoutePrefix)
}

// errDesyncOnlyInput rejects a Desync-only generation handed a subscription,
// a template or a script: the profile kind has none (the setters refuse to
// store them), so one reaching here is a bug that must not silently produce
// something other than "Desync + direct".
var errDesyncOnlyInput = errors.New("desync-only config: subscription, templates and script must be empty")

// desyncOnlyBase is the config of a profile without a subscription: no
// proxies, no groups, every connection DIRECT. The Desync overlay then puts
// its generated routes in front of MATCH,DIRECT, so a route's PASS member
// (nothing works) ends in the plain direct path. Mode is Rule: the routes are
// rules. Everything else (ports, controller, LAN, TUN, DNS defaults, geodata)
// is the shared runtime overlay, exactly as for a subscription that ships
// none of it.
func desyncOnlyBase() map[string]any {
	return map[string]any{
		"mode":      "rule",
		"log-level": "info",
		"rules":     []any{"MATCH,DIRECT"},
	}
}

// writeDesyncOnlyConfig writes the config of the Desync-only profile p into
// dataDir: no fetch, no body cache, no templates.
func writeDesyncOnlyConfig(p Profile, dataDir string, ctrlPort, mixedPort int, secret, traffic string, withExternalController, enableTun bool) error {
	if strings.TrimSpace(p.URL) != "" || strings.TrimSpace(p.AgeSecretKey) != "" ||
		strings.TrimSpace(p.MergeTemplate) != "" || strings.TrimSpace(p.ProxyTemplate) != "" ||
		strings.TrimSpace(p.RulesTemplate) != "" || strings.TrimSpace(p.ScriptOverride) != "" {
		return errDesyncOnlyInput
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	m := desyncOnlyBase()
	err := withDesyncGeneration(dataDir, profileDesyncSettings(p), func() error {
		return finalizeRuntimeConfigPipelineWithScript(m, dataDir, mixedPort, ctrlPort, secret, traffic, withExternalController, enableTun, "", nil)
	})
	if err != nil {
		return err
	}
	out, err := marshalRuntimeYAML(m)
	if err != nil {
		return err
	}
	return atomicWriteFile(filepath.Join(dataDir, "config.yaml"), out, 0o644)
}
