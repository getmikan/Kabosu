package main

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSubscriptionAddress(t *testing.T) {
	for raw, want := range map[string]string{
		"https://sub.example.com/api/sub/abc": "https://sub.example.com/api/sub/abc",
		"  https://sub.example.com/x  ":       "https://sub.example.com/x",
		"HTTPS://sub.example.com/x":           "HTTPS://sub.example.com/x",
		"http://sub.example.com/x":            "",
		"https:///x":                          "",
		"https://user:pass@sub.example.com/x": "",
		"https://sub.example.com/a b":         "",
		"sub.example.com/x":                   "",
		"":                                    "",
		"https://sub.example.com/" + strings.Repeat("a", 2048): "",
	} {
		if got := subscriptionAddress(raw); got != want {
			t.Errorf("subscriptionAddress(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestParseAutoConnect(t *testing.T) {
	for raw, want := range map[string]string{
		"boot":            autoConnectBoot,
		"open":            autoConnectOpen,
		"boot, open":      autoConnectAlways,
		"always":          autoConnectAlways,
		"ALWAYS":          autoConnectAlways,
		"true":            autoConnectAlways,
		"none":            autoConnectNone,
		"open, off":       autoConnectNone,
		"base64:Ym9vdA==": autoConnectBoot,
		"later":           "",
		"":                "",
	} {
		if got := parseAutoConnect(raw); got != want {
			t.Errorf("parseAutoConnect(%q) = %q, want %q", raw, got, want)
		}
	}
}

// The headers count only on an https subscription, like the other panel headers.
func TestParseSubscriptionPanelReadsMoveHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("X-Subscription-Url", "https://new.example.com/sub/abc")
	h.Set("X-Subscription-Fallback-Url", "https://spare.example.net/sub/abc")
	h.Set("X-Auto-Connect", "open")
	p := parseSubscriptionPanel("https://old.example.com/sub/abc", h)
	if p == nil || p.MoveTo != "https://new.example.com/sub/abc" || p.FallbackURL != "https://spare.example.net/sub/abc" || p.AutoConnect != autoConnectOpen {
		t.Fatalf("panel = %+v", p)
	}
	if p := parseSubscriptionPanel("http://old.example.com/sub/abc", h); p != nil {
		t.Fatalf("plain http subscription got panel headers: %+v", p)
	}
	h.Set("X-Subscription-Url", "http://new.example.com/sub/abc")
	if p := parseSubscriptionPanel("https://old.example.com/sub/abc", h); p == nil || p.MoveTo != "" {
		t.Fatalf("plain http address accepted: %+v", p)
	}
}

func TestSubscriptionFallbackWorthy(t *testing.T) {
	for status, want := range map[int]bool{0: true, 404: true, 500: true, 502: true, 401: false, 402: false, 403: false, 410: false, 429: false} {
		if got := subscriptionFallbackWorthy(SubscriptionPeek{HTTPStatus: status}); got != want {
			t.Errorf("status %d: fallbackWorthy = %v, want %v", status, got, want)
		}
	}
}

// moveTestServer is an https subscription: status 0 serves body with header;
// parked serves the page of a parked domain in its place.
type moveTestServer struct {
	srv    *httptest.Server
	status atomic.Int32
	parked atomic.Bool
	header atomic.Pointer[http.Header]
	body   string
}

func newMoveTestServer(t *testing.T, body string) *moveTestServer {
	t.Helper()
	m := &moveTestServer{body: body}
	m.header.Store(&http.Header{})
	m.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if m.parked.Load() {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("\n  <!DOCTYPE html><html><body>This domain is for sale</body></html>"))
			return
		}
		for k, v := range *m.header.Load() {
			w.Header()[k] = v
		}
		if s := int(m.status.Load()); s != 0 {
			w.WriteHeader(s)
			return
		}
		w.Header().Set("Content-Type", "text/yaml")
		_, _ = w.Write([]byte(m.body))
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *moveTestServer) url() string { return m.srv.URL + "/sub/token" }

func (m *moveTestServer) setHeader(k, v string) {
	h := http.Header{}
	h.Set(k, v)
	m.header.Store(&h)
}

// trustMoveTestServers lets the subscription client (http.DefaultTransport)
// reach the test servers' self-signed certificates.
func trustMoveTestServers(t *testing.T, servers ...*moveTestServer) {
	t.Helper()
	pool := x509.NewCertPool()
	for _, s := range servers {
		pool.AddCert(s.srv.Certificate())
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	old := http.DefaultTransport
	http.DefaultTransport = tr
	t.Cleanup(func() { http.DefaultTransport = old })
}

func moveTestBody(name string) string {
	return strings.ReplaceAll(updateStatusTestYAML, "name: a,", "name: "+name+",")
}

func moveTestCache(t *testing.T, id string) string {
	t.Helper()
	root, err := slothDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	return string(readSubscriptionBodyCache(filepath.Join(root, "runtime", id)))
}

func TestRefreshMovesSubscriptionToNewAddress(t *testing.T) {
	oldSrv := newMoveTestServer(t, moveTestBody("old"))
	newSrv := newMoveTestServer(t, moveTestBody("new"))
	trustMoveTestServers(t, oldSrv, newSrv)
	oldSrv.setHeader("X-Subscription-Url", newSrv.url())

	const id = "profile-920001"
	a := &App{profiles: []Profile{{ID: id, Name: "moving", Type: "subscription", URL: oldSrv.url()}}}

	// The new address does not answer yet: the profile stays, with the old body.
	newSrv.status.Store(http.StatusBadGateway)
	state, err := a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := state.Profile.Profiles[0]; got.URL != oldSrv.url() || got.LastUpdateError != "" {
		t.Fatalf("after a failed move: URL %q, error %q", got.URL, got.LastUpdateError)
	}
	if body := moveTestCache(t, id); !strings.Contains(body, "name: old,") {
		t.Fatalf("cache after a failed move: %q", body)
	}

	// Now it answers: the profile moves, the body comes from the new address.
	newSrv.status.Store(0)
	state, err = a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := state.Profile.Profiles[0]; got.URL != newSrv.url() || got.LastUpdateError != "" {
		t.Fatalf("after the move: URL %q, error %q", got.URL, got.LastUpdateError)
	}
	if body := moveTestCache(t, id); !strings.Contains(body, "name: new,") {
		t.Fatalf("cache after the move: %q", body)
	}
}

func TestRefreshUsesSpareAddress(t *testing.T) {
	mainSrv := newMoveTestServer(t, moveTestBody("main"))
	spareSrv := newMoveTestServer(t, moveTestBody("spare"))
	trustMoveTestServers(t, mainSrv, spareSrv)
	mainSrv.setHeader("X-Subscription-Fallback-Url", spareSrv.url())

	const id = "profile-920002"
	a := &App{profiles: []Profile{{ID: id, Name: "spare", Type: "subscription", URL: mainSrv.url()}}}
	// The first good answer names the spare address; nothing moves yet.
	state, err := a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := state.Profile.Profiles[0]; got.URL != mainSrv.url() {
		t.Fatalf("moved while the main address works: %q", got.URL)
	}

	// An answer about the account is the same from any address: no spare.
	mainSrv.status.Store(http.StatusForbidden)
	if _, err := a.refreshProfileSubscription(id, false); err == nil {
		t.Fatal("refresh of a refused subscription succeeded")
	}
	if got := a.profiles[0].URL; got != mainSrv.url() {
		t.Fatalf("moved on a refusal: %q", got)
	}

	// The main address fails: the spare one answers and becomes the profile's.
	mainSrv.status.Store(http.StatusBadGateway)
	state, err = a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := state.Profile.Profiles[0]; got.URL != spareSrv.url() || got.LastUpdateError != "" {
		t.Fatalf("after the fallback: URL %q, error %q", got.URL, got.LastUpdateError)
	}
	if body := moveTestCache(t, id); !strings.Contains(body, "name: spare,") {
		t.Fatalf("cache after the fallback: %q", body)
	}
}

// A typo or a lapsed domain can answer 200 with a web page: no move there.
func TestRefreshDoesNotMoveToWebPage(t *testing.T) {
	oldSrv := newMoveTestServer(t, moveTestBody("old"))
	newSrv := newMoveTestServer(t, moveTestBody("new"))
	trustMoveTestServers(t, oldSrv, newSrv)
	oldSrv.setHeader("X-Subscription-Url", newSrv.url())
	newSrv.parked.Store(true)

	const id = "profile-920005"
	a := &App{profiles: []Profile{{ID: id, Name: "typo", Type: "subscription", URL: oldSrv.url()}}}
	state, err := a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := state.Profile.Profiles[0]; got.URL != oldSrv.url() || got.LastUpdateError != "" {
		t.Fatalf("after a move to a web page: URL %q, error %q", got.URL, got.LastUpdateError)
	}
	if body := moveTestCache(t, id); !strings.Contains(body, "name: old,") {
		t.Fatalf("cache after a move to a web page: %q", body)
	}
}

// A parked domain answers with a web page: the refresh goes to the spare
// address, and while that fails too the profile keeps it for the next one.
func TestRefreshLeavesParkedDomainForSpare(t *testing.T) {
	mainSrv := newMoveTestServer(t, moveTestBody("main"))
	spareSrv := newMoveTestServer(t, moveTestBody("spare"))
	trustMoveTestServers(t, mainSrv, spareSrv)
	mainSrv.setHeader("X-Subscription-Fallback-Url", spareSrv.url())

	const id = "profile-920004"
	a := &App{profiles: []Profile{{ID: id, Name: "parked", Type: "subscription", URL: mainSrv.url()}}}
	if _, err := a.refreshProfileSubscription(id, false); err != nil {
		t.Fatalf("refresh: %v", err)
	}

	mainSrv.parked.Store(true)
	spareSrv.status.Store(http.StatusBadGateway)
	if _, err := a.refreshProfileSubscription(id, false); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	got := a.profiles[0]
	if got.URL != mainSrv.url() || got.LastUpdateError == "" {
		t.Fatalf("parked page with the spare down: URL %q, error %q", got.URL, got.LastUpdateError)
	}
	if got.Panel == nil || got.Panel.FallbackURL != spareSrv.url() {
		t.Fatalf("the parked page made the profile forget its spare address: %+v", got.Panel)
	}
	if body := moveTestCache(t, id); !strings.Contains(body, "name: main,") {
		t.Fatalf("the parked page replaced the last good body: %q", body)
	}

	spareSrv.status.Store(0)
	state, err := a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := state.Profile.Profiles[0]; got.URL != spareSrv.url() || got.LastUpdateError != "" {
		t.Fatalf("after the fallback: URL %q, error %q", got.URL, got.LastUpdateError)
	}
	if body := moveTestCache(t, id); !strings.Contains(body, "name: spare,") {
		t.Fatalf("cache after the fallback: %q", body)
	}
}

func TestLooksLikeWebPage(t *testing.T) {
	for body, want := range map[string]bool{
		"<!DOCTYPE html><html>":         true,
		"\xef\xbb\xbf\n <html lang=en>": true,
		"<?xml version=\"1.0\"?>":       true,
		"proxies:\n  - name: a":         false,
		"dmxlc3M6Ly8=":                  false,
		"vless://id@host:443":           false,
		"{\"outbounds\": []}":           false,
		"":                              false,
		"   ":                           false,
	} {
		if got := looksLikeWebPage([]byte(body)); got != want {
			t.Errorf("looksLikeWebPage(%q) = %v, want %v", body, got, want)
		}
	}
}

// Over plain http anyone on the path could add the header: it is ignored.
func TestRefreshIgnoresMoveOverHTTP(t *testing.T) {
	newSrv := newMoveTestServer(t, moveTestBody("new"))
	trustMoveTestServers(t, newSrv)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Subscription-Url", newSrv.url())
		_, _ = w.Write([]byte(moveTestBody("plain")))
	}))
	t.Cleanup(plain.Close)

	const id = "profile-920003"
	a := &App{profiles: []Profile{{ID: id, Name: "plain", Type: "subscription", URL: plain.URL + "/sub/token"}}}
	state, err := a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := state.Profile.Profiles[0].URL; got != plain.URL+"/sub/token" {
		t.Fatalf("plain http subscription moved to %q", got)
	}
}
