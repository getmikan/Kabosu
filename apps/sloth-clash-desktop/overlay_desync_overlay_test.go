package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"SlothClashDesktop/internal/desync"
	"SlothClashDesktop/internal/desync/desynctest"

	"gopkg.in/yaml.v3"
)

func TestDesyncOverlayPreservesProfileAndRemovesOnlyGeneratedEntries(t *testing.T) {
	userProxy := map[string]any{"name": "subscription-node", "type": "socks5", "server": "example.test", "port": 1080}
	doc := map[string]any{"proxies": []any{userProxy}, "rules": []any{"DOMAIN-SUFFIX,internal.test,DIRECT", "MATCH,subscription-node"}, "mode": "rule"}
	settings := desyncRuntimeSettings{Enabled: true, YouTube: true, Discord: true, Caps: desynctest.Windows()}
	applyDesyncOverlay(doc, settings, nil, nil)
	if len(doc["proxies"].([]any)) != 1+len(desync.Candidates("youtube", settings.Caps))+len(desync.Candidates("discord", settings.Caps)) {
		t.Fatalf("unexpected proxies: %v", doc["proxies"])
	}
	if !reflect.DeepEqual(doc["proxies"].([]any)[0], userProxy) {
		t.Fatal("subscription proxy changed")
	}
	rules := doc["rules"].([]any)
	if rules[len(rules)-1] != "MATCH,subscription-node" {
		t.Fatal("subscription fallback changed")
	}
	if !strings.Contains(rules[0].(string), "NETWORK,udp") {
		t.Fatal("missing targeted QUIC rule")
	}
	for _, raw := range rules[:len(rules)-2] {
		rule := raw.(string)
		if !strings.Contains(rule, "NETWORK,tcp") && !strings.Contains(rule, "DST-PORT,443") {
			t.Fatalf("unscoped route: %s", rule)
		}
	}
	first, _ := json.Marshal(doc)
	applyDesyncOverlay(doc, settings, nil, nil)
	second, _ := json.Marshal(doc)
	if string(first) != string(second) {
		t.Fatal("overlay is not idempotent")
	}
	applyDesyncOverlay(doc, desyncRuntimeSettings{}, nil, nil)
	if !reflect.DeepEqual(doc["proxies"], []any{userProxy}) || !reflect.DeepEqual(doc["rules"], []any{"DOMAIN-SUFFIX,internal.test,DIRECT", "MATCH,subscription-node"}) {
		t.Fatalf("disable failed to restore profile routes: %v", doc)
	}
}

func TestDesyncOverlayDisabledDoesNotCreateKeys(t *testing.T) {
	doc := map[string]any{"mode": "rule"}
	applyDesyncOverlay(doc, desyncRuntimeSettings{}, nil, nil)
	if len(doc) != 1 {
		t.Fatalf("disabled overlay created entries: %v", doc)
	}
}

func TestDesyncRuntimeConfigPreflight(t *testing.T) {
	bin := os.Getenv("SLOTH_MIHOMO_BIN")
	if bin == "" {
		t.Skip("set SLOTH_MIHOMO_BIN to a Citrus build for the preflight")
	}
	doc := map[string]any{"mode": "rule", "rules": []any{"MATCH,DIRECT"}, "proxies": []any{}}
	settings := desyncRuntimeSettings{Enabled: true, YouTube: true, Discord: runtime.GOOS == "windows", DiscordUDP: runtime.GOOS == "windows", Custom: []desyncCustomRoute{{ID: "0a1b2c3d", Domain: "example.org"}, {ID: "5a6b7c8d", Domain: "media.example.org"}}}
	applyDesyncOverlay(doc, settings, nil, nil)
	data, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := runConfigPreflight(bin, dir); err != nil {
		t.Fatal(err)
	}
}

// Every route the overlay can write, with every candidate this OS can run,
// passes the pinned core's config check: the option names and values the app
// generates (reject-quic, dns-fallback, udp.stable-binding, the TCP and UDP
// transforms) are the ones the core reads. Discord's routes are generated
// here on any OS; the app offers them on Windows only.
func TestDesyncRuntimeConfigPreflightEveryRoute(t *testing.T) {
	bin := os.Getenv("SLOTH_MIHOMO_BIN")
	if bin == "" {
		t.Skip("set SLOTH_MIHOMO_BIN to a Citrus build for the preflight")
	}
	doc := map[string]any{
		"mode":         "rule",
		"proxies":      []any{map[string]any{"name": "vpn-node", "type": "socks5", "server": "127.0.0.1", "port": 1080}},
		"proxy-groups": []any{map[string]any{"name": "VPN", "type": "select", "proxies": []any{"vpn-node"}}},
		"rules":        []any{"MATCH,VPN"},
	}
	settings := desyncRuntimeSettings{
		Enabled: true, YouTube: true, Discord: true, DiscordUDP: true,
		Custom: []desyncCustomRoute{
			{ID: "0a1b2c3d", Domain: "example.org"},
			{ID: "1a1b2c3d", Domain: "exact.example.org", Kind: desyncKindDomain},
			{ID: "2a1b2c3d", Kind: desyncKindProcess, Process: "Telegram.exe"},
			{ID: "3a1b2c3d", Domain: "vpn.example.org", Target: desyncRouteVPN},
			{ID: "4a1b2c3d", Domain: "direct.example.org", Target: desyncRouteDirect},
			{ID: "5a1b2c3d", Preset: "instagram"},
		},
	}
	applyDesyncOverlay(doc, settings, nil, nil)
	kinds := map[string]bool{}
	for _, raw := range desyncSlice(doc["proxies"]) {
		p, ok := raw.(map[string]any)
		if !ok || p["type"] != "desync" {
			continue
		}
		kinds["tcp"] = kinds["tcp"] || p["reject-quic"] == true
		if u, ok := p["udp"].(map[string]any); ok && u["stable-binding"] == true {
			kinds["udp"] = true
		}
	}
	if !kinds["tcp"] || !kinds["udp"] {
		t.Fatalf("expected TCP and UDP candidates in the overlay, got %v", kinds)
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := runConfigPreflight(bin, dir); err != nil {
		t.Fatal(err)
	}
}

func TestDesyncUDPOverlayIsExplicitAndReversible(t *testing.T) {
	doc := map[string]any{"rules": []any{"PROCESS-NAME,Discord.exe,subscription-node", "MATCH,subscription-node"}, "proxies": []any{map[string]any{"name": "subscription-node", "type": "direct"}}}
	s := desyncRuntimeSettings{Enabled: true, YouTube: true, Discord: true, DiscordUDP: true, Caps: desynctest.Windows()}
	applyDesyncOverlay(doc, s, nil, nil)
	if doc["rules"].([]any)[0] != desync.DiscordUDPRules()[0] {
		t.Fatal("Discord UDP did not override only the intended desktop rule")
	}
	proxies := doc["proxies"].([]any)
	var udp, youtube map[string]any
	for _, raw := range proxies {
		p := raw.(map[string]any)
		switch p["name"] {
		case desync.DiscordUDPRoute + "-" + presetID(t, "udp-zero-ttl5-r2"):
			udp = p
		case desync.YouTubeRoute + "-" + presetID(t, "tlsrec-3s"):
			youtube = p
		}
	}
	if udp == nil || youtube == nil {
		t.Fatal("missing isolated candidates")
	}
	if options := udp["udp"].(map[string]any); options["repeats"] != 2 || options["stable-binding"] != true || udp["type"] != "desync" {
		t.Fatalf("unsafe initial UDP preset: %v", options)
	}
	if youtube["type"] != "desync" || youtube["tlsrec"] != "3+s" || youtube["dns-fallback"] != true {
		t.Fatal("proven YouTube candidate lost")
	}
	groups := doc["proxy-groups"].([]any)
	if len(groups) != 3 || groups[0].(map[string]any)["name"] != desync.DiscordUDPRoute || groups[0].(map[string]any)["hidden"] != true {
		t.Fatal("missing hidden voice selector")
	}
	s.DiscordUDP = false
	applyDesyncOverlay(doc, s, nil, nil)
	if len(doc["proxies"].([]any)) != 1+len(desync.Candidates("youtube", s.Caps))+len(desync.Candidates("discord", s.Caps)) {
		t.Fatal("UDP disable removed or retained the wrong outbounds")
	}
	for _, rule := range doc["rules"].([]any) {
		if strings.Contains(rule.(string), desync.DiscordUDPRoute) {
			t.Fatal("UDP route survived disable")
		}
	}
	if last := doc["rules"].([]any); last[len(last)-1] != "MATCH,subscription-node" {
		t.Fatal("subscription fallback changed")
	}
}

func TestDesyncReserveOverlayEndsAtPassAndScopesQUIC(t *testing.T) {
	doc := map[string]any{"rules": []any{"DOMAIN-SUFFIX,private.test,REJECT", "MATCH,profile"}}
	settings := desyncRuntimeSettings{Enabled: true, YouTube: true, Discord: true, DiscordUDP: true}
	applyDesyncOverlay(doc, settings, nil, nil)
	for _, raw := range desyncSlice(doc["proxy-groups"]) {
		g := raw.(map[string]any)
		names := desyncMembers(g)
		if names[len(names)-1] != "PASS" {
			t.Fatal("missing original-rule reserve")
		}
	}
	applyDesyncOverlay(doc, desyncRuntimeSettings{}, nil, nil)
	if !reflect.DeepEqual(doc["rules"], []any{"DOMAIN-SUFFIX,private.test,REJECT", "MATCH,profile"}) {
		t.Fatal("profile rules changed")
	}
	for _, service := range []string{"youtube", "discord", "voice"} {
		opts := desync.Candidates(service, desynctest.Windows())[0].Proxy("test")
		if (opts["reject-quic"] == true) != (service != "voice") {
			t.Fatal("conditional QUIC scope changed")
		}
	}
}

func TestDesyncVoiceRuleUpgradeRemovesOldAllUDPMatch(t *testing.T) {
	old := "AND,((NETWORK,udp),(PROCESS-NAME,Discord.exe))," + desync.DiscordUDPRoute
	doc := map[string]any{"rules": []any{old, "MATCH,DIRECT"}}
	applyDesyncOverlay(doc, desyncRuntimeSettings{Enabled: true, DiscordUDP: true}, nil, nil)
	for _, r := range doc["rules"].([]any) {
		if r == old {
			t.Fatal("legacy broad UDP rule retained")
		}
	}
	if !strings.Contains(doc["rules"].([]any)[0].(string), "DST-PORT,1024-65535") {
		t.Fatal("voice includes unrelated low-port UDP")
	}
}
