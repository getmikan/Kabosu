package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"SlothClashDesktop/internal/desync"
)

func TestDesyncSettingsValidation(t *testing.T) {
	valid := DesyncSettings{Enabled: true, YouTube: true, Discord: true}
	if _, err := validateDesyncSettings(valid, "windows", true); err != nil {
		t.Fatal(err)
	}
	if _, err := validateDesyncSettings(valid, "linux", true); err == nil {
		t.Fatal("accepted unsupported fake platform")
	}
	if _, err := validateDesyncSettings(valid, "windows", false); err == nil {
		t.Fatal("accepted unsupported core")
	}
	if _, err := validateDesyncSettings(DesyncSettings{Enabled: true}, "windows", true); err == nil {
		t.Fatal("accepted empty enabled selection")
	}
	valid.Enabled = false
	if got, err := validateDesyncSettings(valid, "linux", false); err != nil || got.Enabled {
		t.Fatalf("disable must remain available: %+v %v", got, err)
	}
}

func TestDesyncOverlaySurvivesUserScript(t *testing.T) {
	doc := representativeFullProfile()
	var result scriptResult
	script := `function main(config) {
        config.proxies = config.proxies.filter(function(p) { return p.name.indexOf('KABOSU-DESYNC-') !== 0 })
        config.rules = ['MATCH,DIRECT']
        return config
    }`
	dataDir := t.TempDir()
	if err := withDesyncGeneration(dataDir, DesyncSettings{Enabled: true, YouTube: true, Discord: true}, func() error {
		return finalizeRuntimeConfigPipelineWithScript(doc, dataDir, 7890, 9090, "local", "proxy", true, false, script, &result)
	}); err != nil {
		t.Fatal(err)
	}
	if !result.Applied {
		t.Fatalf("script did not run: %s", result.Err)
	}
	managed := 0
	for _, raw := range doc["proxies"].([]any) {
		if entry, ok := raw.(map[string]any); ok && entry[desync.ManagedKey] == true {
			managed++
		}
	}
	if managed != len(desync.Candidates("youtube", desyncCaps))+len(desync.Candidates("discord", desyncCaps)) {
		t.Fatal("enabled routes were not restored through the complete script/finalization pipeline")
	}
	if doc["rules"].([]any)[len(doc["rules"].([]any))-1] != "MATCH,DIRECT" {
		t.Fatal("profile fallback changed")
	}
}

// A probe names its outbound explicitly: Citrus's transfer test, or the delay
// test with detail=1 on a core without it.
func TestDesyncDiagnosticUsesExplicitNamedOutbound(t *testing.T) {
	for _, test := range []struct {
		features []string
		path     string
	}{
		{[]string{"desync-outbound", "desync-udp", "transfer-test"}, "/transfer"},
		{[]string{"desync-outbound"}, "/delay"},
	} {
		withDesyncCoreFeatures(t, test.features...)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/proxies/"+desync.DiscordRoute+test.path || r.URL.Query().Get("url") != "https://discord.com/api/v10/gateway" || r.Header.Get("Authorization") != "Bearer local-secret" || r.URL.Query().Get("expected") != "200-299" {
				t.Errorf("unexpected probe: %s %v", r.URL, r.Header)
			}
			_, _ = w.Write([]byte(`{"delay":12}`))
		}))
		delay, err := probeDesyncOutbound(context.Background(), strings.TrimPrefix(server.URL, "http://"), "local-secret", desync.DiscordRoute, "https://discord.com/api/v10/gateway")
		server.Close()
		if err != nil || delay != 12 {
			t.Fatalf("%s probe: %d %v", test.path, delay, err)
		}
	}
}

func TestDesyncUDPValidation(t *testing.T) {
	// A selection saved before voice existed does not gain it.
	withDesyncPrefs(t, DesyncSettings{Enabled: true, YouTube: true, Discord: true})
	if got := currentDesyncSettings(); got.DiscordUDP {
		t.Fatalf("voice switched on by itself: %+v", got)
	}
	if _, err := validateDesyncSettings(DesyncSettings{Enabled: true, DiscordUDP: true}, "linux", true); err == nil {
		t.Fatal("UDP fake accepted on an unsupported platform")
	}
	if got, err := validateDesyncSettings(DesyncSettings{DiscordUDP: true}, "linux", false); err != nil || got.Enabled {
		t.Fatalf("UDP settings prevented disable: %+v %v", got, err)
	}
}

func TestDesyncDiagnosticPreservesCoreFailure(t *testing.T) {
	for _, body := range []string{
		`{"message":"TLS handshake failed: context deadline exceeded"}`,
		`TLS handshake failed: context deadline exceeded`,
		`{"message":"TLS handshake failed: https://example.test/?token=private-test-token"}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(body))
		}))
		_, err := probeDesyncOutbound(context.Background(), strings.TrimPrefix(server.URL, "http://"), "", desync.YouTubeRoute, "https://www.youtube.com/generate_204")
		server.Close()
		if err == nil || !strings.Contains(err.Error(), "HTTP 503: TLS handshake failed") || strings.Contains(err.Error(), "private-test-token") {
			t.Fatalf("lost failure detail or exposed a credential: %v", err)
		}
	}
}
