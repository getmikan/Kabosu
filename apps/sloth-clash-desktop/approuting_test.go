package main

import (
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type fakeProxySecrets struct {
	m   map[string]string
	err error
}

func (f *fakeProxySecrets) Get(id string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.m[id], nil
}

func (f *fakeProxySecrets) Set(id, secret string) error {
	f.m[id] = secret
	return nil
}

func (f *fakeProxySecrets) Delete(id string) error {
	delete(f.m, id)
	return nil
}

// appRoutingBase is a minimal profile: one node behind the VPN group.
func appRoutingBase() map[string]any {
	return map[string]any{
		"proxies": []any{map[string]any{"name": "NL", "type": "socks5", "server": "nl.example", "port": 443}},
		"proxy-groups": []any{
			map[string]any{"name": "🍊 Mikan", "type": "select", "proxies": []any{"NL"}},
		},
		"rules": []any{"PROCESS-NAME,steam.exe,DIRECT", "MATCH,🍊 Mikan"},
	}
}

func appRoutingSample() AppRoutingSettings {
	return AppRoutingSettings{
		Proxies: []CustomProxy{
			{ID: "p1", Name: "Work", Type: "socks5", Server: "10.0.0.2", Port: 1080, Username: "me"},
			{ID: "p2", Name: "Plain", Type: "http", Server: "proxy.example", Port: 8080, ViaVPN: boolPtr(false)},
		},
		Routes: []Route{
			{ID: "r1", Apps: []string{`C:\Apps\Telegram.exe`}, Target: "proxy:p1"},
			{ID: "r2", Apps: []string{"chrome.exe"}, Target: "server:NL"},
			{ID: "r3", Apps: []string{"steam.exe"}, Target: "reject"},
			{ID: "r4", Apps: []string{"game.exe"}, Target: "direct"},
			{ID: "r5", Apps: []string{"old.exe"}, Target: "server:Gone"},
		},
	}
}

func proxyByName(m map[string]any, name string) map[string]any {
	for _, p := range m["proxies"].([]any) {
		if pm := p.(map[string]any); pm["name"] == name {
			return pm
		}
	}
	return nil
}

// protoGeoEntry is one entry of a geo database: its name, then data the parser
// must step over.
func protoGeoEntry(name string) []byte {
	field := func(num byte, value []byte) []byte {
		out := []byte{num<<3 | 2}
		out = binary.AppendUvarint(out, uint64(len(value)))
		return append(out, value...)
	}
	return field(1, append(field(1, []byte(name)), field(2, []byte("domains"))...))
}

// writeGeoDB writes a database the way the V2Ray tools lay it out.
func writeGeoDB(t *testing.T, dir, db string, names ...string) {
	t.Helper()
	var data []byte
	for _, name := range names {
		data = append(data, protoGeoEntry(name)...)
	}
	if err := os.WriteFile(filepath.Join(dir, db), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAppRoutingOverlayRoutesComeFirst(t *testing.T) {
	m := appRoutingBase()
	secrets := &fakeProxySecrets{m: map[string]string{"p1": "secret"}}
	issues := applyAppRoutingOverlay(m, appRoutingSample(), secrets, t.TempDir())

	want := []any{
		`PROCESS-PATH,C:\Apps\Telegram.exe,👤 Work`,
		"PROCESS-NAME,chrome.exe,NL",
		"PROCESS-NAME,steam.exe,REJECT",
		"PROCESS-NAME,game.exe,DIRECT",
		"PROCESS-NAME,old.exe,REJECT",
		"PROCESS-NAME,steam.exe,DIRECT",
		"MATCH,🍊 Mikan",
	}
	if got := m["rules"].([]any); !slices.Equal(got, want) {
		t.Fatalf("rules:\n got %q\nwant %q", got, want)
	}
	if !slices.Equal(issues, []AppRoutingIssue{{Kind: "serverMissing", RouteID: "r5", Route: "old.exe", Server: "Gone"}}) {
		t.Fatalf("issues: %+v", issues)
	}
	work := proxyByName(m, "👤 Work")
	if work == nil || work["dialer-proxy"] != "🍊 Mikan" || work["password"] != "secret" || work["udp"] != true {
		t.Fatalf("via-VPN socks5 proxy: %+v", work)
	}
	plain := proxyByName(m, "👤 Plain")
	if plain == nil || plain["dialer-proxy"] != nil || plain["username"] != nil || plain["udp"] != nil {
		t.Fatalf("direct http proxy: %+v", plain)
	}
	if err := validateRulePoliciesExist(m); err != nil {
		t.Fatalf("overlay produced an invalid config: %v", err)
	}
}

func TestAppRoutingOverlaySitesBecomeRules(t *testing.T) {
	dir := t.TempDir()
	writeGeoDB(t, dir, geositeDB, "DISCORD", "CATEGORY-AI-!CN")
	writeGeoDB(t, dir, geoipDB, "TELEGRAM", "RU")
	m := appRoutingBase()
	issues := applyAppRoutingOverlay(m, AppRoutingSettings{Routes: []Route{{
		ID:     "r1",
		Apps:   []string{"Discord.exe"},
		Sites:  []string{"youtube.com", "=api.example.com", "*.example.org", "keyword:video", "geosite:discord", "geosite:category-ai-!cn", "geoip:telegram", "1.2.3.0/24", "почта.рф"},
		Target: "server:NL",
	}, {
		ID:     "r2",
		Sites:  []string{"2001:db8::/32"},
		Target: "reject",
	}}}, &fakeProxySecrets{m: map[string]string{}}, dir)

	want := []any{
		"PROCESS-NAME,Discord.exe,NL",
		"DOMAIN-SUFFIX,youtube.com,NL",
		"DOMAIN,api.example.com,NL",
		"DOMAIN-WILDCARD,*.example.org,NL",
		"DOMAIN-KEYWORD,video,NL",
		"GEOSITE,discord,NL",
		"GEOSITE,category-ai-!cn,NL",
		"GEOIP,telegram,NL,no-resolve",
		"IP-CIDR,1.2.3.0/24,NL,no-resolve",
		"DOMAIN-SUFFIX,xn--80a1acny.xn--p1ai,NL",
		"IP-CIDR,2001:db8::/32,REJECT,no-resolve",
		"PROCESS-NAME,steam.exe,DIRECT",
		"MATCH,🍊 Mikan",
	}
	if got := m["rules"].([]any); !slices.Equal(got, want) {
		t.Fatalf("rules:\n got %q\nwant %q", got, want)
	}
	if len(issues) != 0 {
		t.Fatalf("issues: %+v", issues)
	}
	if err := validateRulePoliciesExist(m); err != nil {
		t.Fatalf("overlay produced an invalid config: %v", err)
	}
}

func TestAppRoutingOverlaySitesInApps(t *testing.T) {
	dir := t.TempDir()
	writeGeoDB(t, dir, geositeDB, "OPENAI")
	m := appRoutingBase()
	applyAppRoutingOverlay(m, AppRoutingSettings{Routes: []Route{{
		ID: "r1", Apps: []string{"chrome.exe"}, Sites: []string{"openai.com"}, SitesInApps: true, Target: "server:NL",
	}, {
		ID: "r2", Apps: []string{"a.exe", `C:\Program Files (x86)\b.exe`}, Sites: []string{"geosite:openai", "1.2.3.4/32"}, SitesInApps: true, Target: "direct",
	}}}, &fakeProxySecrets{m: map[string]string{}}, dir)

	want := []any{
		"AND,((PROCESS-NAME,chrome.exe),(DOMAIN-SUFFIX,openai.com)),NL",
		`AND,((OR,((PROCESS-NAME,a.exe),(PROCESS-PATH,C:\Program Files (x86)\b.exe))),(OR,((GEOSITE,openai),(IP-CIDR,1.2.3.4/32,no-resolve)))),DIRECT`,
		"PROCESS-NAME,steam.exe,DIRECT",
		"MATCH,🍊 Mikan",
	}
	if got := m["rules"].([]any); !slices.Equal(got, want) {
		t.Fatalf("rules:\n got %q\nwant %q", got, want)
	}
	if err := validateRulePoliciesExist(m); err != nil {
		t.Fatalf("overlay produced an invalid config: %v", err)
	}
}

// One unknown GEOSITE name rejects the whole config in the core, so it must
// never get there, and "these sites in this app" must not widen to the whole app.
func TestAppRoutingOverlayLeavesOutWhatTheCoreWouldRefuse(t *testing.T) {
	dir := t.TempDir()
	writeGeoDB(t, dir, geositeDB, "DISCORD")
	m := appRoutingBase()
	issues := applyAppRoutingOverlay(m, AppRoutingSettings{Routes: []Route{{
		ID: "r1", Sites: []string{"geosite:discord", "geosite:gone", "geoip:ru", "bad site,x"}, Target: "direct",
	}, {
		ID: "r2", Apps: []string{"chrome.exe"}, Sites: []string{"geosite:gone"}, SitesInApps: true, Target: "direct",
	}, {
		ID: "r3", Apps: []string{"a,b.exe"}, Target: "direct",
	}, {
		ID: "r4", Apps: []string{"(a.exe"}, Sites: []string{"x.org"}, SitesInApps: true, Target: "direct",
	}}}, &fakeProxySecrets{m: map[string]string{}}, dir)

	want := []any{"GEOSITE,discord,DIRECT", "PROCESS-NAME,steam.exe,DIRECT", "MATCH,🍊 Mikan"}
	if got := m["rules"].([]any); !slices.Equal(got, want) {
		t.Fatalf("rules:\n got %q\nwant %q", got, want)
	}
	unknown := []string{}
	for _, issue := range issues {
		if issue.Kind == "siteUnknown" {
			unknown = append(unknown, issue.Site)
		}
	}
	if !slices.Equal(unknown, []string{"geosite:gone", "geoip:ru", "bad site,x", "geosite:gone", "a,b.exe", "(a.exe"}) {
		t.Fatalf("issues: %+v", issues)
	}
}

func TestAppRoutingOverlaySkipsDisabledRoutes(t *testing.T) {
	m := appRoutingBase()
	m["find-process-mode"] = "off"
	issues := applyAppRoutingOverlay(m, AppRoutingSettings{Routes: []Route{{
		ID: "r1", Apps: []string{"a.exe"}, Sites: []string{"x.org"}, Disabled: true, Target: "server:Gone",
	}}}, &fakeProxySecrets{m: map[string]string{}}, t.TempDir())
	if got := m["rules"].([]any); len(got) != 2 {
		t.Fatalf("a disabled route must add no rules: %q", got)
	}
	if len(issues) != 0 || m["sniffer"] != nil || m["find-process-mode"] != "off" {
		t.Fatalf("a disabled route must change nothing: %+v %v", issues, m)
	}
}

func TestAppRoutingOverlayTurnsTheSnifferOn(t *testing.T) {
	sites := AppRoutingSettings{Routes: []Route{{ID: "r1", Sites: []string{"x.org"}, Target: "direct"}}}
	secrets := &fakeProxySecrets{m: map[string]string{}}

	m := appRoutingBase()
	if issues := applyAppRoutingOverlay(m, sites, secrets, t.TempDir()); len(issues) != 0 {
		t.Fatalf("no sniffer block means nobody turned it off: %+v", issues)
	}
	block := m["sniffer"].(map[string]any)
	if block["enable"] != true || !snifferHasTargets(block) || block["override-destination"] != false {
		t.Fatalf("sniffer: %+v", block)
	}

	// `enable: true` with nothing to sniff does nothing in the core.
	m = appRoutingBase()
	m["sniffer"] = map[string]any{"enable": true}
	if issues := applyAppRoutingOverlay(m, sites, secrets, t.TempDir()); len(issues) != 0 || !snifferHasTargets(m["sniffer"].(map[string]any)) {
		t.Fatalf("empty sniffer block: %+v %+v", issues, m["sniffer"])
	}

	m = appRoutingBase()
	m["sniffer"] = map[string]any{"enable": false, "sniff": map[string]any{"TLS": map[string]any{"ports": []any{443}}}}
	issues := applyAppRoutingOverlay(m, sites, secrets, t.TempDir())
	if !slices.Equal(issues, []AppRoutingIssue{{Kind: "snifferOn"}}) {
		t.Fatalf("switched-off sniffer must be reported: %+v", issues)
	}
	block = m["sniffer"].(map[string]any)
	if block["enable"] != true || len(block["sniff"].(map[string]any)) != 1 {
		t.Fatalf("the profile's own targets must stay: %+v", block)
	}

	// A working sniffer is left alone, and IP routes do not need one.
	own := map[string]any{"enable": true, "sniff": map[string]any{"TLS": map[string]any{"ports": []any{443}}}, "override-destination": true}
	m = appRoutingBase()
	m["sniffer"] = own
	applyAppRoutingOverlay(m, sites, secrets, t.TempDir())
	if m[routeSnifferMarkerKey] != nil || m["sniffer"].(map[string]any)["override-destination"] != true {
		t.Fatalf("a working sniffer was touched: %+v", m)
	}
	m = appRoutingBase()
	applyAppRoutingOverlay(m, AppRoutingSettings{Routes: []Route{{ID: "r1", Sites: []string{"1.2.3.4/32"}, Apps: []string{"a.exe"}, Target: "direct"}}}, secrets, t.TempDir())
	if m["sniffer"] != nil {
		t.Fatalf("IP and app routes must not turn the sniffer on: %+v", m["sniffer"])
	}
}

func TestUserSnifferSwitchHasSomethingToSniff(t *testing.T) {
	m := map[string]any{}
	applyUserTrafficOverlay(m, TrafficSettings{SnifferEnabled: boolPtr(true)})
	if block := m["sniffer"].(map[string]any); block["enable"] != true || !snifferHasTargets(block) {
		t.Fatalf("on must sniff: %+v", block)
	}
	m = map[string]any{}
	applyUserTrafficOverlay(m, TrafficSettings{SnifferEnabled: boolPtr(false)})
	if block := m["sniffer"].(map[string]any); block["enable"] != false || snifferHasTargets(block) {
		t.Fatalf("off must not add targets: %+v", block)
	}
	own := map[string]any{"HTTP": map[string]any{"ports": []any{80}}}
	m = map[string]any{"sniffer": map[string]any{"sniff": own}}
	applyUserTrafficOverlay(m, TrafficSettings{SnifferEnabled: boolPtr(true)})
	if got := m["sniffer"].(map[string]any)["sniff"]; !reflect.DeepEqual(got, own) {
		t.Fatalf("the profile's own targets must stay: %+v", got)
	}
}

// SkipAutoConfig profiles run the pipeline over its own output: the overlay
// must replace, not pile up, and a removed route must leave nothing behind.
func TestAppRoutingOverlayIsIdempotent(t *testing.T) {
	m := appRoutingBase()
	secrets := &fakeProxySecrets{m: map[string]string{"p1": "secret"}}
	settings := appRoutingSample()
	settings.Routes = append(settings.Routes, Route{ID: "r6", Sites: []string{"x.org"}, Target: "direct"})
	dir := t.TempDir()
	applyAppRoutingOverlay(m, settings, secrets, dir)
	block := m["sniffer"]

	// Through YAML, as the config comes back on such a profile.
	raw, err := yaml.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	m = map[string]any{}
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	applyAppRoutingOverlay(m, settings, secrets, dir)
	if n := len(m["rules"].([]any)); n != 8 {
		t.Fatalf("second run piled up rules: %d", n)
	}
	if n := len(m["proxies"].([]any)); n != 3 {
		t.Fatalf("second run piled up proxies: %d", n)
	}
	if m["sniffer"].(map[string]any)["enable"] != block.(map[string]any)["enable"] {
		t.Fatalf("second run changed the sniffer: %+v", m["sniffer"])
	}

	applyAppRoutingOverlay(m, AppRoutingSettings{}, secrets, dir)
	base := appRoutingBase()
	if !slices.Equal(m["rules"].([]any), base["rules"].([]any)) || len(m["proxies"].([]any)) != 1 {
		t.Fatalf("cleared routing left traces: rules %q, proxies %v", m["rules"], m["proxies"])
	}
	if _, ok := m[appRoutingMarkerKey]; ok {
		t.Fatal("marker left behind")
	}
	if _, ok := m[routeSnifferMarkerKey]; ok {
		t.Fatal("sniffer marker left behind")
	}
	if _, ok := m["sniffer"]; ok {
		t.Fatalf("the sniffer the overlay added stayed: %+v", m["sniffer"])
	}

	// A block the profile had comes back as it was.
	m = appRoutingBase()
	m["sniffer"] = map[string]any{"enable": false, "skip-domain": []any{"a"}}
	applyAppRoutingOverlay(m, settings, secrets, dir)
	applyAppRoutingOverlay(m, AppRoutingSettings{}, secrets, dir)
	if want := (map[string]any{"enable": false, "skip-domain": []any{"a"}}); !reflect.DeepEqual(m["sniffer"], want) {
		t.Fatalf("profile's sniffer not restored: %+v", m["sniffer"])
	}
}

func TestAppRoutingOverlayFailsClosed(t *testing.T) {
	// No password readable: the proxy is left out, its app is blocked.
	m := appRoutingBase()
	m["find-process-mode"] = "off"
	issues := applyAppRoutingOverlay(m, appRoutingSample(), &fakeProxySecrets{err: errors.New("locked")}, t.TempDir())
	if proxyByName(m, "👤 Work") != nil || m["rules"].([]any)[0] != `PROCESS-PATH,C:\Apps\Telegram.exe,REJECT` {
		t.Fatalf("unreadable password must block the app: %q", m["rules"])
	}
	if !slices.Contains(issues, AppRoutingIssue{Kind: "keychain", Proxy: "Work"}) ||
		!slices.Contains(issues, AppRoutingIssue{Kind: "proxyBlocked", RouteID: "r1", Route: "Telegram.exe", Proxy: "Work"}) {
		t.Fatalf("issues: %+v", issues)
	}
	if m["find-process-mode"] != "strict" || !slices.Contains(issues, AppRoutingIssue{Kind: "processLookupOn"}) {
		t.Fatalf("process lookup must be turned on for the routes: %v %+v", m["find-process-mode"], issues)
	}

	// "Via VPN" with no VPN group: blocked too, never dialled straight.
	m = appRoutingBase()
	m["rules"] = []any{"MATCH,DIRECT"}
	issues = applyAppRoutingOverlay(m, appRoutingSample(), &fakeProxySecrets{m: map[string]string{}}, t.TempDir())
	if proxyByName(m, "👤 Work") != nil || !slices.Contains(issues, AppRoutingIssue{Kind: "noVpnGroup", Proxy: "Work"}) {
		t.Fatalf("via-VPN proxy without a VPN group must be left out: %+v", issues)
	}
	if proxyByName(m, "👤 Plain") == nil {
		t.Fatal("a direct proxy needs no VPN group")
	}
}

const sampleVlessLink = "vless://11111111-2222-3333-4444-555555555555@vless.example:8443?type=tcp&security=reality&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=01&sni=x.example&fp=chrome#My%20node"

func TestAppRoutingOverlayLinkProxies(t *testing.T) {
	settings := AppRoutingSettings{
		Proxies: []CustomProxy{
			{ID: "p1", Name: "Link", Type: "vless", Server: "vless.example", Port: 8443},
			{ID: "p2", Name: "Lost", Type: "trojan", Server: "t.example", Port: 443},
			{ID: "p3", Name: "Broken", Type: "vmess", Server: "v.example", Port: 443},
		},
		Routes: []Route{{ID: "r1", Sites: []string{"x.org"}, Target: "proxy:p1"}, {ID: "r2", Sites: []string{"y.org"}, Target: "proxy:p2"}},
	}
	m := appRoutingBase()
	issues := applyAppRoutingOverlay(m, settings, &fakeProxySecrets{m: map[string]string{"p1": sampleVlessLink, "p3": "vmess://garbage"}}, t.TempDir())

	link := proxyByName(m, "👤 Link")
	if link == nil || link["type"] != "vless" || link["uuid"] != "11111111-2222-3333-4444-555555555555" || link["dialer-proxy"] != "🍊 Mikan" {
		t.Fatalf("link proxy entry: %+v", link)
	}
	if !slices.Contains(issues, AppRoutingIssue{Kind: "keychain", Proxy: "Lost"}) || !slices.Contains(issues, AppRoutingIssue{Kind: "badLink", Proxy: "Broken"}) {
		t.Fatalf("issues: %+v", issues)
	}
	want := []any{"DOMAIN-SUFFIX,x.org,👤 Link", "DOMAIN-SUFFIX,y.org,REJECT"}
	if got := m["rules"].([]any)[:2]; !slices.Equal(got, want) {
		t.Fatalf("rules: %q", got)
	}
}

func TestRuntimeSmokeAppRoutesWinOverProfileRules(t *testing.T) {
	prefsMu.Lock()
	prev := prefsCurrent
	prefsCurrent = DesktopPrefs{AppRouting: appRoutingSample()}
	prefsMu.Unlock()
	prevSecrets := appRoutingSecrets
	appRoutingSecrets = &fakeProxySecrets{m: map[string]string{"p1": "secret"}}
	t.Cleanup(func() {
		prefsMu.Lock()
		prefsCurrent = prev
		prefsMu.Unlock()
		appRoutingSecrets = prevSecrets
		setAppRoutingIssues(nil)
	})

	m := appRoutingBase()
	if err := finalizeRuntimeConfigPipeline(m, t.TempDir(), 7890, 9090, "secret", "tun", true, true); err != nil {
		t.Fatalf("pipeline rejected the routed config: %v", err)
	}
	if first := m["rules"].([]any)[0]; first != `PROCESS-PATH,C:\Apps\Telegram.exe,👤 Work` {
		t.Fatalf("routes must come first, got %q", first)
	}
	if issues := currentAppRoutingIssues(); len(issues) != 1 || issues[0].Kind != "serverMissing" {
		t.Fatalf("issues not published: %+v", issues)
	}
}

// With SLOTH_MIHOMO_BIN and SLOTH_GEO_DIR (holding geosite.dat and geoip.dat)
// the rules of every kind go through the real core's config check.
func TestIntegrationRouteRulesPassRealCore(t *testing.T) {
	bin := strings.TrimSpace(os.Getenv("SLOTH_MIHOMO_BIN"))
	geo := strings.TrimSpace(os.Getenv("SLOTH_GEO_DIR"))
	if bin == "" || geo == "" {
		t.Skip("set SLOTH_MIHOMO_BIN and SLOTH_GEO_DIR to run")
	}
	dir := t.TempDir()
	for _, db := range []string{geositeDB, geoipDB} {
		data, err := os.ReadFile(filepath.Join(geo, db))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, db), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prefsMu.Lock()
	prev := prefsCurrent
	prefsCurrent = DesktopPrefs{AppRouting: AppRoutingSettings{
		Proxies: []CustomProxy{
			{ID: "p1", Name: "Work (US)", Type: "socks5", Server: "10.0.0.2", Port: 1080, Username: "me"},
			{ID: "p2", Name: "Link", Type: "vless", Server: "vless.example", Port: 8443},
		},
		Routes: []Route{
			{ID: "r1", Apps: []string{"Discord.exe", `C:\Program Files (x86)\Steam\steam.exe`}, Sites: []string{"youtube.com", "=api.example.com", "*.example.org", "foo.*.net", "keyword:video", "geosite:discord", "geosite:category-ai-!cn", "geoip:telegram", "geoip:ru", "1.2.3.0/24", "2001:db8::/32", "почта.рф"}, Target: "proxy:p1"},
			{ID: "r2", Apps: []string{"chrome.exe", `C:\Program Files (x86)\Steam\steam.exe`}, Sites: []string{"openai.com", "geosite:openai", "1.2.3.4/32", "geoip:private"}, SitesInApps: true, Target: "proxy:p2"},
			{ID: "r3", Apps: []string{"chrome.exe"}, Sites: []string{"openai.com"}, SitesInApps: true, Target: "server:NL"},
			{ID: "r4", Sites: []string{"x.org"}, Target: "direct"},
			{ID: "r5", Sites: []string{"1.1.1.1/32"}, Target: "reject"},
		},
	}}
	prefsMu.Unlock()
	prevSecrets := appRoutingSecrets
	appRoutingSecrets = &fakeProxySecrets{m: map[string]string{"p1": "secret", "p2": sampleVlessLink}}
	t.Cleanup(func() {
		prefsMu.Lock()
		prefsCurrent = prev
		prefsMu.Unlock()
		appRoutingSecrets = prevSecrets
		setAppRoutingIssues(nil)
	})

	m := appRoutingBase()
	if err := finalizeRuntimeConfigPipeline(m, dir, 7890, 9090, "secret", "tun", true, false); err != nil {
		t.Fatalf("pipeline rejected the routed config: %v", err)
	}
	if issues := currentAppRoutingIssues(); len(issues) != 0 {
		t.Fatalf("issues: %+v", issues)
	}
	out, err := marshalRuntimeYAML(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), out, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runConfigPreflight(bin, dir); err != nil {
		t.Fatalf("core rejected the config: %v\n--- rules:\n%q", err, m["rules"])
	}
}

func TestAppRoutingSetters(t *testing.T) {
	prefsMu.Lock()
	prev := prefsCurrent
	prefsCurrent = DesktopPrefs{}
	prefsMu.Unlock()
	prevSecrets := appRoutingSecrets
	secrets := &fakeProxySecrets{m: map[string]string{}}
	appRoutingSecrets = secrets
	t.Cleanup(func() {
		prefsMu.Lock()
		prefsCurrent = prev
		prefsMu.Unlock()
		appRoutingSecrets = prevSecrets
	})

	var b embed.FS
	a := NewApp(b)
	s, err := a.SaveCustomProxy(CustomProxy{Name: "Work", Type: "socks5", Server: "10.0.0.2", Port: 1080, Username: "me"}, "pw")
	if err != nil || len(s.Proxies) != 1 {
		t.Fatalf("save proxy: %+v, %v", s, err)
	}
	id := s.Proxies[0].ID
	if secrets.m[id] != "pw" {
		t.Fatal("password must go to the keychain")
	}
	if _, err := a.SaveCustomProxy(CustomProxy{Name: "Work", Type: "http", Server: "h", Port: 1}, ""); !errors.Is(err, errAppRoutingInvalid) {
		t.Fatalf("duplicate name accepted: %v", err)
	}
	if s, _ = a.SaveCustomProxy(CustomProxy{ID: id, Name: "Work", Type: "socks5", Server: "10.0.0.2", Port: 1080, Username: "me"}, ""); secrets.m[id] != "pw" {
		t.Fatal("an empty password must keep the stored one")
	}

	// New routes go on top: the first one that matches wins.
	s, _ = a.SaveRoute(Route{Apps: []string{"telegram.exe"}, Target: "proxy:" + id})
	s, _ = a.SaveRoute(Route{Sites: []string{"https://www.youtube.com/watch"}, Target: "direct"})
	if len(s.Routes) != 2 || !slices.Equal(s.Routes[0].Sites, []string{"youtube.com"}) {
		t.Fatalf("new route on top, site normalized: %+v", s.Routes)
	}
	r := s.Routes[1]
	r.Target = "reject"
	s, err = a.SaveRoute(r)
	if err != nil || len(s.Routes) != 2 || s.Routes[1].Target != "reject" {
		t.Fatalf("a saved route is replaced in place: %+v, %v", s.Routes, err)
	}
	r.Target = "proxy:" + id
	s, _ = a.SaveRoute(r)

	first := s.Routes[0].ID
	s, _ = a.MoveRoute(first, 1)
	if s.Routes[1].ID != first {
		t.Fatalf("move down: %+v", s.Routes)
	}
	if s, _ = a.MoveRoute(first, 1); s.Routes[1].ID != first {
		t.Fatalf("the last route stays last: %+v", s.Routes)
	}
	s, _ = a.MoveRoute(first, -1)
	if s.Routes[0].ID != first {
		t.Fatalf("move up: %+v", s.Routes)
	}
	if s, _ = a.SetRouteEnabled(first, false); !s.Routes[0].Disabled {
		t.Fatalf("disable: %+v", s.Routes)
	}
	if s, _ = a.SetRouteEnabled(first, true); s.Routes[0].Disabled {
		t.Fatalf("enable: %+v", s.Routes)
	}

	s, err = a.DeleteCustomProxy(id)
	if err != nil || len(s.Proxies) != 0 || len(s.Routes) != 1 || s.Routes[0].Sites[0] != "youtube.com" {
		t.Fatalf("deleting a proxy drops its routes: %+v, %v", s, err)
	}
	if _, ok := secrets.m[id]; ok {
		t.Fatal("deleting a proxy must drop its password")
	}
	if got := currentDesktopPrefs().AppRouting; !reflect.DeepEqual(got.Routes, s.Routes) {
		t.Fatalf("prefs not updated: %+v", got)
	}
	s, _ = a.DeleteRoute(s.Routes[0].ID)
	if len(s.Routes) != 0 {
		t.Fatalf("delete route: %+v", s.Routes)
	}
}

func TestSaveCustomProxyFromLink(t *testing.T) {
	prefsMu.Lock()
	prev := prefsCurrent
	prefsCurrent = DesktopPrefs{}
	prefsMu.Unlock()
	prevSecrets := appRoutingSecrets
	secrets := &fakeProxySecrets{m: map[string]string{}}
	appRoutingSecrets = secrets
	t.Cleanup(func() {
		prefsMu.Lock()
		prefsCurrent = prev
		prefsMu.Unlock()
		appRoutingSecrets = prevSecrets
	})

	var b embed.FS
	a := NewApp(b)
	s, err := a.SaveCustomProxy(CustomProxy{Type: customProxyFromLink, ViaVPN: boolPtr(false)}, sampleVlessLink)
	if err != nil || len(s.Proxies) != 1 {
		t.Fatalf("save from link: %+v, %v", s, err)
	}
	p := s.Proxies[0]
	if p.Type != "vless" || p.Server != "vless.example" || p.Port != 8443 || p.Name != "My node" || p.IsViaVPN() {
		t.Fatalf("read from the link: %+v", p)
	}
	if secrets.m[p.ID] != sampleVlessLink {
		t.Fatal("the link must go to the keychain")
	}
	raw, _ := json.Marshal(currentDesktopPrefs().AppRouting)
	if strings.Contains(string(raw), "11111111-2222") {
		t.Fatalf("the link's secret leaked into prefs: %s", raw)
	}

	// Renaming keeps the stored link; a new link replaces it.
	p.Name = "Renamed"
	if s, err = a.SaveCustomProxy(p, ""); err != nil || s.Proxies[0].Name != "Renamed" || secrets.m[p.ID] != sampleVlessLink {
		t.Fatalf("rename: %+v, %v", s, err)
	}
	other := strings.Replace(sampleVlessLink, "vless.example", "other.example", 1)
	if s, err = a.SaveCustomProxy(CustomProxy{ID: p.ID, Name: "Renamed", Type: customProxyFromLink}, other); err != nil || s.Proxies[0].Server != "other.example" || s.Proxies[0].Name != "Renamed" || secrets.m[p.ID] != other {
		t.Fatalf("new link: %+v, %v", s, err)
	}
	if _, err := a.SaveCustomProxy(CustomProxy{Type: customProxyFromLink}, "nonsense"); !errors.Is(err, errAppRoutingInvalid) {
		t.Fatalf("bad link accepted: %v", err)
	}
	// A name the link brought gets numbered, one the user typed is refused.
	s, err = a.SaveCustomProxy(CustomProxy{Type: customProxyFromLink}, sampleVlessLink)
	if err != nil || s.Proxies[1].Name != "My node" {
		t.Fatalf("second proxy from the link: %+v, %v", s.Proxies, err)
	}
	s, err = a.SaveCustomProxy(CustomProxy{Type: customProxyFromLink}, sampleVlessLink)
	if err != nil || s.Proxies[2].Name != "My node 2" {
		t.Fatalf("a name from the link must not collide: %+v, %v", s.Proxies, err)
	}
	if _, err := a.SaveCustomProxy(CustomProxy{Name: "My node", Type: customProxyFromLink}, sampleVlessLink); !errors.Is(err, errAppRoutingInvalid) {
		t.Fatalf("a duplicate typed name accepted: %v", err)
	}
	if _, err := a.SaveCustomProxy(CustomProxy{Name: "N", Type: "vless", Server: "h", Port: 1}, ""); !errors.Is(err, errAppRoutingInvalid) {
		t.Fatalf("a new link proxy without a link accepted: %v", err)
	}

	// Turning it into a plain proxy must not keep the link as its password.
	if s, err = a.SaveCustomProxy(CustomProxy{ID: p.ID, Name: "Renamed", Type: "socks5", Server: "h", Port: 1, Username: "me"}, ""); err != nil {
		t.Fatalf("to socks: %v", err)
	}
	if _, ok := secrets.m[p.ID]; ok {
		t.Fatal("the old link stayed as a password")
	}
}

func TestImportProxies(t *testing.T) {
	prefsMu.Lock()
	prev := prefsCurrent
	prefsCurrent = DesktopPrefs{AppRouting: AppRoutingSettings{Proxies: []CustomProxy{{ID: "p0", Name: "My node", Type: "socks5", Server: "h", Port: 1}}}}
	prefsMu.Unlock()
	prevSecrets := appRoutingSecrets
	secrets := &fakeProxySecrets{m: map[string]string{}}
	appRoutingSecrets = secrets
	t.Cleanup(func() {
		prefsMu.Lock()
		prefsCurrent = prev
		prefsMu.Unlock()
		appRoutingSecrets = prevSecrets
	})

	var b embed.FS
	a := NewApp(b)
	text := strings.Join([]string{
		sampleVlessLink,
		"# a comment",
		"",
		"socks5://user:p%40ss@10.0.0.2:1080",
		"http://proxy.example:8080",
		"1.2.3.4:1080:shop:secret",
		"5.6.7.8:3128",
		"nonsense here",
		"http://no-port.example",
	}, "\r\n")
	res, err := a.ImportProxies(text, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Skipped, []string{"nonsense here", "http://no-port.example"}) {
		t.Fatalf("skipped: %q", res.Skipped)
	}
	if !slices.Equal(res.Added, []string{"My node 2", "10.0.0.2", "proxy.example", "1.2.3.4", "5.6.7.8"}) {
		t.Fatalf("added: %q", res.Added)
	}
	byName := map[string]CustomProxy{}
	for _, p := range res.Settings.Proxies {
		byName[p.Name] = p
		if p.ID != "p0" && p.IsViaVPN() {
			t.Fatalf("via VPN not applied: %+v", p)
		}
	}
	if p := byName["10.0.0.2"]; p.Type != "socks5" || p.Port != 1080 || p.Username != "user" || secrets.m[p.ID] != "p@ss" {
		t.Fatalf("socks5 URL: %+v, secret %q", p, secrets.m[p.ID])
	}
	if p := byName["1.2.3.4"]; p.Type != "socks5" || p.Username != "shop" || secrets.m[p.ID] != "secret" {
		t.Fatalf("shop format: %+v", p)
	}
	if p := byName["proxy.example"]; p.Type != "http" || p.Port != 8080 {
		t.Fatalf("http URL: %+v", p)
	}
	if p := byName["My node 2"]; p.Type != "vless" || secrets.m[p.ID] != sampleVlessLink {
		t.Fatalf("link: %+v", p)
	}
	if res, err := a.ImportProxies("nothing useful", true); err != nil || len(res.Added) != 0 || len(res.Settings.Proxies) != 6 {
		t.Fatalf("nothing to add: %+v, %v", res, err)
	}
}

func TestRouteReadsTheOldFormat(t *testing.T) {
	var s AppRoutingSettings
	raw := `{"routes":[{"id":"r1","process":"C:\\Apps\\Telegram.exe","target":"direct"},{"id":"r2","apps":["a.exe"],"sites":["x.org"],"sitesInApps":true,"disabled":true,"target":"reject"}]}`
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Routes[0].Apps, []string{`C:\Apps\Telegram.exe`}) || s.Routes[0].Target != "direct" || s.Routes[0].ID != "r1" {
		t.Fatalf("old route: %+v", s.Routes[0])
	}
	if r := s.Routes[1]; !slices.Equal(r.Apps, []string{"a.exe"}) || !slices.Equal(r.Sites, []string{"x.org"}) || !r.SitesInApps || !r.Disabled {
		t.Fatalf("new route: %+v", r)
	}
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "process") {
		t.Fatalf("the old field must not be written back: %s", out)
	}
}

func TestNormalizeCustomProxy(t *testing.T) {
	p, err := normalizeCustomProxy(CustomProxy{Name: " Work, SOCKS ", Type: "SOCKS5", Server: " 10.0.0.2 ", Port: 1080})
	if err != nil {
		t.Fatalf("valid proxy rejected: %v", err)
	}
	if p.Name != "Work  SOCKS" || p.Type != "socks5" || p.Server != "10.0.0.2" || p.ID == "" {
		t.Fatalf("not normalized: %+v", p)
	}
	if !p.IsViaVPN() {
		t.Fatal("a new proxy must go through the VPN by default")
	}
	if v6, err := normalizeCustomProxy(CustomProxy{Name: "v6", Type: "http", Server: "[2001:db8::1]", Port: 8080}); err != nil || v6.Server != "2001:db8::1" {
		t.Fatalf("IPv6 server: %+v, %v", v6, err)
	}
	if named, err := normalizeCustomProxy(CustomProxy{Name: "Work (US)", Type: "http", Server: "h", Port: 1}); err != nil || named.Name != "Work (US)" {
		t.Fatalf("parentheses that pair up stay: %+v, %v", named, err)
	}
	if named, err := normalizeCustomProxy(CustomProxy{Name: "Work (US", Type: "http", Server: "h", Port: 1}); err != nil || named.Name != "Work  US" {
		t.Fatalf("a lone parenthesis goes: %+v, %v", named, err)
	}

	for _, bad := range []CustomProxy{
		{Type: "socks5", Server: "h", Port: 1},
		{Name: "n", Type: "wireguard", Server: "h", Port: 1},
		{Name: "n", Type: "http", Server: "host:8080", Port: 1},
		{Name: "n", Type: "http", Server: "user@host", Port: 1},
		{Name: "n", Type: "http", Server: "h", Port: 0},
		{Name: "n", Type: "http", Server: "h", Port: 65536},
	} {
		if _, err := normalizeCustomProxy(bad); !errors.Is(err, errAppRoutingInvalid) {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestNormalizeRoute(t *testing.T) {
	proxies := []CustomProxy{{ID: "p1", Name: "Work", Type: "socks5", Server: "h", Port: 1}}
	for _, target := range []string{"direct", "reject", "proxy:p1", "server:🍊 Mikan"} {
		r, err := normalizeRoute(Route{Apps: []string{` C:\Apps\Telegram.exe `, "", "c:\\apps\\TELEGRAM.exe"}, Target: target}, proxies, nil)
		if err != nil {
			t.Fatalf("target %q rejected: %v", target, err)
		}
		if !slices.Equal(r.Apps, []string{`C:\Apps\Telegram.exe`}) || r.ID == "" {
			t.Fatalf("not normalized: %+v", r)
		}
	}
	r, err := normalizeRoute(Route{Sites: []string{"YouTube.com", "https://youtube.com/x", "DOMAIN-SUFFIX,youtube.com,Proxy", "1.2.3.4"}, SitesInApps: true, Target: "direct"}, proxies, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Sites, []string{"youtube.com", "1.2.3.4/32"}) || r.SitesInApps {
		t.Fatalf("sites: %+v", r)
	}

	known := func(db, name string) bool { return db == geositeDB && name == "discord" }
	if _, err := normalizeRoute(Route{Sites: []string{"geosite:discord"}, Target: "direct"}, proxies, known); err != nil {
		t.Fatalf("known service rejected: %v", err)
	}
	for _, bad := range []Route{
		{Target: "direct"},
		{Apps: []string{"", " "}, Target: "direct"},
		{Apps: []string{"a,b.exe"}, Target: "direct"},
		{Apps: []string{"x.exe"}, Target: "proxy:gone"},
		{Apps: []string{"x.exe"}, Target: "server: "},
		{Apps: []string{"x.exe"}, Target: "server:a,b"},
		{Apps: []string{"x.exe"}, Target: "vpn"},
		{Apps: []string{"(x.exe"}, Sites: []string{"x.org"}, SitesInApps: true, Target: "direct"},
		{Sites: []string{"not a domain"}, Target: "direct"},
		{Sites: []string{"geosite:gone"}, Target: "direct"},
		{Sites: []string{"geoip:ru"}, Target: "direct"},
	} {
		if _, err := normalizeRoute(bad, proxies, known); !errors.Is(err, errAppRoutingInvalid) {
			t.Errorf("accepted %+v", bad)
		}
	}
	if _, err := normalizeRoute(Route{Apps: []string{"(x.exe"}, Target: "direct"}, proxies, nil); err != nil {
		t.Fatalf("a lone parenthesis is fine outside a logic rule: %v", err)
	}
}

func TestParseRouteSite(t *testing.T) {
	for in, want := range map[string]string{
		"youtube.com":                     "youtube.com",
		" YouTube.COM ":                   "youtube.com",
		"www.youtube.com":                 "youtube.com",
		".ru":                             "ru",
		"+.example.com":                   "example.com",
		"https://www.example.com:8443/a":  "example.com",
		"http://user:pw@example.com/?q":   "example.com",
		"example.com:443":                 "example.com",
		"r1---sn-abc.googlevideo.com":     "r1---sn-abc.googlevideo.com",
		"_dmarc.example.com":              "_dmarc.example.com",
		"почта.рф":                        "почта.рф",
		"=api.example.com":                "=api.example.com",
		"DOMAIN,api.example.com":          "=api.example.com",
		"domain-suffix, x.org ,Proxy":     "x.org",
		"*.example.com":                   "*.example.com",
		"foo.*.net":                       "foo.*.net",
		"DOMAIN-WILDCARD,*.a.org":         "*.a.org",
		"keyword:Video":                   "keyword:video",
		"DOMAIN-KEYWORD,video,DIRECT":     "keyword:video",
		"geosite:Discord":                 "geosite:discord",
		"GEOSITE,category-ai-!cn":         "geosite:category-ai-!cn",
		"geoip:RU":                        "geoip:ru",
		"GEOIP,telegram,Proxy,no-resolve": "geoip:telegram",
		"1.2.3.4":                         "1.2.3.4/32",
		"1.2.3.77/24":                     "1.2.3.0/24",
		"2001:db8::1":                     "2001:db8::1/128",
		"[2001:db8::1]:443":               "2001:db8::1/128",
		"http://1.2.3.4:8080/x":           "1.2.3.4/32",
		"IP-CIDR,10.0.0.0/8,DIRECT":       "10.0.0.0/8",
		"IP-CIDR6,2001:db8::/32":          "2001:db8::/32",
	} {
		site, err := parseRouteSite(in)
		if err != nil {
			t.Errorf("%q rejected: %v", in, err)
			continue
		}
		if got := site.String(); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
		// Route.Sites stores String(), so it must read back the same.
		again, err := parseRouteSite(site.String())
		if err != nil || again != site {
			t.Errorf("%q does not read back: %+v, %v", site.String(), again, err)
		}
	}
	for _, bad := range []string{
		"", "  ", "not a domain", "a,b", "PROCESS-NAME,x.exe", "MATCH,DIRECT", "RULE-SET,x,DIRECT", "DOMAIN-REGEX,^a$",
		"geosite:", "geosite:a b", "geosite:!cn", "geoip:a@b", "keyword:", "keyword:почта", "keyword:a b", "=", "=a b",
		"exa(mple.com", "exa)mple.com", `exa"mple.com`, "a..b", ".", "*", "IP-CIDR,300.1.1.1/8",
	} {
		if site, err := parseRouteSite(bad); err == nil {
			t.Errorf("%q accepted as %+v", bad, site)
		}
	}
}

func TestParseGeoCategories(t *testing.T) {
	var data []byte
	for _, name := range []string{"YOUTUBE", "CATEGORY-AI-!CN"} {
		data = append(data, protoGeoEntry(name)...)
	}
	// A varint field before the name and an unknown top-level field get skipped.
	data = append(data, 0x12, 0x01, 0x00)
	data = append(data, 0x0a, 0x06, 0x10, 0x01, 0x0a, 0x02, 'R', 'U')
	names, err := parseGeoCategories(data)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{"youtube": true, "category-ai-!cn": true, "ru": true}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names: %v", names)
	}
	for _, bad := range [][]byte{{0x0a, 0x7f, 0x01}, {0x0b}, {0x80}} {
		if _, err := parseGeoCategories(bad); err == nil {
			t.Errorf("%x accepted", bad)
		}
	}

	dir := t.TempDir()
	path := filepath.Join(dir, geositeDB)
	if _, err := readGeoCategories(path); err == nil {
		t.Fatal("a missing file must be an error")
	}
	writeGeoDB(t, dir, geositeDB, "A")
	first, err := readGeoCategories(path)
	if err != nil || !first["a"] {
		t.Fatalf("read: %v, %v", first, err)
	}
	writeGeoDB(t, dir, geositeDB, "A", "LONGER")
	if second, err := readGeoCategories(path); err != nil || !second["longer"] {
		t.Fatalf("a changed file must be read again: %v, %v", second, err)
	}
}

func TestRouteLabel(t *testing.T) {
	for want, r := range map[string]Route{
		"Telegram.exe":    {Apps: []string{`C:\Apps\Telegram.exe`}},
		"chrome.exe +2":   {Apps: []string{"chrome.exe"}, Sites: []string{"a.org", "b.org"}},
		"geosite:discord": {Sites: []string{"geosite:discord"}},
	} {
		if got := routeLabel(r); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestRoutesUsingProxy(t *testing.T) {
	routes := []Route{
		{ID: "r1", Apps: []string{"a.exe"}, Target: "proxy:p1"},
		{ID: "r2", Sites: []string{"x.org"}, Target: "proxy:p1", Disabled: true},
		{ID: "r3", Sites: []string{"y.org"}, Target: "proxy:p2"},
	}
	if got := routesUsingProxy(routes, "p1"); !slices.Equal(got, []string{"a.exe"}) {
		t.Fatalf("routes: %q", got)
	}
}

func TestRulePolicyTokenIgnoresLoneParenthesisInName(t *testing.T) {
	for line, want := range map[string]string{
		"IP-CIDR,1.2.3.0/24,DE (1,no-resolve":                       "DE (1",
		"PROCESS-NAME,a (b.exe,NL":                                  "NL",
		"AND,((PROCESS-NAME,a),(DOMAIN-SUFFIX,b)),NL":               "NL",
		"AND,((PROCESS-NAME,a),(IP-CIDR,1.1.1.1/32,no-resolve)),NL": "NL",
		"DOMAIN-REGEX,^(a|b)$,NL":                                   "NL",
		"MATCH,NL":                                                  "NL",
	} {
		if got := extractRulePolicyToken(line); got != want {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}
}
