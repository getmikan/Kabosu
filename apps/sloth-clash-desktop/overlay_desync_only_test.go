package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"SlothClashDesktop/internal/desync"
	"SlothClashDesktop/internal/desync/desynctest"

	"gopkg.in/yaml.v3"
)

// desyncOnlyTestProfile is a Desync-only profile with settings s, generated
// with the Windows strategy set.
func desyncOnlyTestProfile(t *testing.T, s DesyncSettings) Profile {
	t.Helper()
	prev := desyncCaps
	desyncCaps = desynctest.Windows()
	t.Cleanup(func() { desyncCaps = prev })
	return Profile{ID: "profile-desync-only", Name: "Desync only", Type: "local", Kind: profileKindDesyncOnly, Desync: &s}
}

func writeDesyncOnlyTest(p Profile, dataDir string, enableTun bool) error {
	traffic := "proxy"
	if enableTun {
		traffic = "tun"
	}
	return writeDesyncOnlyConfig(p, dataDir, 9090, 7890, "s", traffic, true, enableTun)
}

func readGenerated(t *testing.T, dataDir string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dataDir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// The Desync routes come first, everything else ends at MATCH,DIRECT, the
// route groups end at PASS (which therefore falls through to DIRECT), and no
// subscription is involved: nothing fetched, no body cache, no provider.
func TestWriteDesyncOnly(t *testing.T) {
	for _, tun := range []bool{false, true} {
		dataDir := t.TempDir()
		p := desyncOnlyTestProfile(t, DesyncSettings{Enabled: true, YouTube: true, Custom: []DesyncCustomEntry{{ID: "aa11", Domain: "example.org", Enabled: true}}})
		if err := writeDesyncOnlyTest(p, dataDir, tun); err != nil {
			t.Fatalf("tun=%v: %v", tun, err)
		}
		m := readGenerated(t, dataDir)
		if m["mode"] != "rule" {
			t.Fatalf("mode = %v", m["mode"])
		}
		rules := desyncSlice(m["rules"])
		if len(rules) < 2 || rules[len(rules)-1] != "MATCH,DIRECT" {
			t.Fatalf("rules = %v", rules)
		}
		if rules[0] != desync.Rules([]string{"example.org"}, desync.CustomRoute("aa11"))[0] || rules[2] != desync.Rules(desync.YouTubeDomains, desync.YouTubeRoute)[0] {
			t.Fatalf("first rules = %v, want the site's route, then YouTube's", rules[:3])
		}
		for _, r := range rules[:len(rules)-1] {
			s, _ := r.(string)
			if isCustomDesyncRule(s) || stringsHasRoute(s, desync.YouTubeRoute) {
				continue
			}
			t.Fatalf("unexpected rule %q in a Desync-only config", s)
		}
		for _, raw := range desyncSlice(m["proxy-groups"]) {
			g := raw.(map[string]any)
			members := desyncSlice(g["proxies"])
			if g[desync.ManagedKey] != true || members[len(members)-1] != "PASS" {
				t.Fatalf("group %v", g)
			}
		}
		for _, raw := range desyncSlice(m["proxies"]) {
			if raw.(map[string]any)[desync.ManagedKey] != true {
				t.Fatalf("a non-Desync proxy: %v", raw)
			}
		}
		if _, has := m["proxy-providers"]; has {
			t.Fatal("a Desync-only config has a proxy provider")
		}
		if tunBlock, _ := m["tun"].(map[string]any); tunBlock["enable"] != tun {
			t.Fatalf("tun.enable = %v, want %v", tunBlock["enable"], tun)
		}
		if _, has := m["dns"].(map[string]any); !has {
			t.Fatal("no default DNS block")
		}
		if m["external-controller"] != "127.0.0.1:9090" || m["secret"] != "s" || m["mixed-port"] != 7890 {
			t.Fatalf("runtime overlay missing: controller %v, secret %v, mixed-port %v", m["external-controller"], m["secret"], m["mixed-port"])
		}
		if len(readSubscriptionBodyCache(dataDir)) != 0 {
			t.Fatal("a Desync-only generation wrote a subscription body cache")
		}
	}
}

func stringsHasRoute(rule, route string) bool {
	return len(rule) > len(route) && rule[len(rule)-len(route)-1:] == ","+route
}

// Desync off is not a state a Desync-only profile has (profileDesyncSettings
// turns it on), so its config always carries the routes it selects; with
// nothing selected it is plain direct.
func TestWriteDesyncOnlyWithNothingSelected(t *testing.T) {
	dataDir := t.TempDir()
	p := desyncOnlyTestProfile(t, DesyncSettings{})
	if err := writeDesyncOnlyTest(p, dataDir, false); err != nil {
		t.Fatal(err)
	}
	m := readGenerated(t, dataDir)
	if rules := desyncSlice(m["rules"]); len(rules) != 1 || rules[0] != "MATCH,DIRECT" {
		t.Fatalf("rules = %v", rules)
	}
	if groups := desyncSlice(m["proxy-groups"]); len(groups) != 0 {
		t.Fatalf("groups with nothing selected: %v", groups)
	}
}

// A subscription, template or script on a Desync-only profile is a bug
// upstream of the generation (the setters refuse them, loading drops them);
// refuse instead of building something else.
func TestWriteDesyncOnlyRejectsSubscriptionInputs(t *testing.T) {
	for name, set := range map[string]func(*Profile){
		"url":    func(p *Profile) { p.URL = "https://example.com/s" },
		"age":    func(p *Profile) { p.AgeSecretKey = "AGE-SECRET-KEY-1" },
		"extend": func(p *Profile) { p.MergeTemplate = "prepend: {}" },
		"proxy":  func(p *Profile) { p.ProxyTemplate = "append: {}" },
		"rules":  func(p *Profile) { p.RulesTemplate = "append: {}" },
		"script": func(p *Profile) { p.ScriptOverride = "function main(c){return c}" },
	} {
		dataDir := t.TempDir()
		p := desyncOnlyTestProfile(t, DesyncSettings{Enabled: true, YouTube: true})
		set(&p)
		if err := writeDesyncOnlyTest(p, dataDir, false); !errors.Is(err, errDesyncOnlyInput) {
			t.Errorf("%s: err = %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(dataDir, "config.yaml")); err == nil {
			t.Errorf("%s: config.yaml written", name)
		}
	}
}

// A generation registers the profile's settings only while it runs: the
// pipeline of anything else (an import's validation, another profile's
// directory) writes no Desync routes.
func TestDesyncGenerationIsScopedToItsDirectory(t *testing.T) {
	prev := desyncCaps
	desyncCaps = desynctest.Windows()
	t.Cleanup(func() { desyncCaps = prev })
	on := DesyncSettings{Enabled: true, YouTube: true}
	dir, other := t.TempDir(), t.TempDir()
	if err := withDesyncGeneration(dir, on, func() error {
		if s := desyncSettingsForGeneration(other); s.Enabled {
			t.Error("another directory got the settings")
		}
		if s := desyncSettingsForGeneration(dir); !s.Enabled || !s.YouTube {
			t.Errorf("settings for the directory = %+v", s)
		}
		return withDesyncGeneration(dir, on, func() error { return nil })
	}); err != nil {
		t.Fatal(err)
	}
	if s := desyncSettingsForGeneration(dir); s.Enabled {
		t.Error("the registration outlived its generation")
	}
	m := map[string]any{"rules": []any{"MATCH,DIRECT"}}
	applyDesyncGeneration(m, dir)
	if len(desyncSlice(m["rules"])) != 1 {
		t.Fatalf("an unregistered generation got routes: %v", m["rules"])
	}
}
