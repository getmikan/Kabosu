package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

func TestMikanBaseIdentityHeaders(t *testing.T) {
	for _, hwid := range []bool{true, false} {
		prefsMu.Lock()
		prev := prefsCurrent.Privacy
		prefsCurrent.Privacy.HwidEnabled = &hwid
		prefsMu.Unlock()
		req, _ := http.NewRequest(http.MethodGet, "https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx/app/state", nil)
		applyMikanAppHeaders(req)
		prefsMu.Lock()
		prefsCurrent.Privacy = prev
		prefsMu.Unlock()
		if got := req.Header.Get(mikanapi.AppHeader); got != "kabosu/"+AppVersion {
			t.Fatalf("X-Mikan-App = %q", got)
		}
		if got := req.Header.Get(mikanapi.FeaturesHeader); got != "groups, conn, sections" {
			t.Fatalf("X-Mikan-Features = %q", got)
		}
		if req.Header.Get("User-Agent") != "kabosu://" || req.Header.Get("x-device-os") == "" {
			t.Fatalf("the app call lost the fetch's headers: %v", req.Header)
		}
		if (req.Header.Get("x-hwid") != "") != hwid {
			t.Fatalf("x-hwid with the switch %v: %q", hwid, req.Header.Get("x-hwid"))
		}
	}
}

func TestMikanBasePanelDetection(t *testing.T) {
	const link = "https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx"
	plain := http.Header{}
	plain.Set("Profile-Title", "Provider")
	if p := parseSubscriptionPanel(link, plain); p == nil || p.Mikan || p.MikanConn != "" {
		t.Fatalf("a plain provider counted as mikan: %+v", p)
	}
	h := http.Header{}
	h.Set("X-Mikan-Conn", "1043.0f9e8d7c6b5a4932")
	if p := parseSubscriptionPanel(link, h); p == nil || !p.Mikan || p.MikanConn != "1043.0f9e8d7c6b5a4932" {
		t.Fatalf("conn version lost: %+v", p)
	}
	h = http.Header{}
	h.Set("X-Mikan-Groups", "garbage")
	if p := parseSubscriptionPanel(link, h); p == nil || !p.Mikan || p.MikanConn != "" {
		t.Fatalf("an older panel (groups only) not seen as mikan: %+v", p)
	}
	if parseSubscriptionPanel("http://panel.example.test/sub/x", h) != nil {
		t.Fatal("a plain-http subscription got panel metadata")
	}
}

func TestMikanBaseProfileIsMikan(t *testing.T) {
	sub := func(id string, panel *SubscriptionPanel) Profile {
		return Profile{ID: "mikan-base-" + id, Type: "subscription", URL: "https://panel.example.test/sub/" + id, Panel: panel}
	}
	cases := []struct {
		p    Profile
		want bool
	}{
		{sub("a", &SubscriptionPanel{Mikan: true}), true},
		{sub("b", &SubscriptionPanel{Groups: &MikanGroups{}}), true},
		{sub("c", &SubscriptionPanel{}), false},
		{sub("d", nil), false},
		{Profile{ID: "mikan-base-e", Type: "local", Panel: &SubscriptionPanel{Mikan: true}}, false},
	}
	for _, tc := range cases {
		if got := profileIsMikan(tc.p); got != tc.want {
			t.Fatalf("profileIsMikan(%s) = %v", tc.p.ID, got)
		}
	}
	if mikanKey(cases[0].p) == mikanKey(sub("a2", &SubscriptionPanel{Mikan: true})) {
		t.Fatal("two subscriptions share a key")
	}
}

func TestMikanBaseFailureCodes(t *testing.T) {
	after := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		err        error
		code       string
		retryAfter int
		after      int64
	}{
		{nil, "", 0, 0},
		{&mikanapi.Error{Status: 404}, mikanCodeNotSupported, 0, 0},
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeTooManyRequests, RetryAfter: 1500 * time.Millisecond}, mikanapi.CodeTooManyRequests, 2, 0},
		{&mikanapi.Error{Status: 429}, mikanapi.CodeTooManyRequests, 0, 0},
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeUnbindCooldown, UnbindAfter: after}, mikanapi.CodeUnbindCooldown, 0, after.Unix()},
		{&mikanapi.Error{Status: 403, Code: mikanapi.CodeReportsOff}, mikanapi.CodeReportsOff, 0, 0},
		{&mikanapi.Error{Status: 502}, mikanCodeFailed, 0, 0},
		{fmt.Errorf("mikan panel: state: %w: %w", mikanapi.ErrUnreachable, errors.New("dial tcp: i/o timeout")), mikanCodeOffline, 0, 0},
		{mikanapi.ErrTooLarge, mikanapi.CodeTooLarge, 0, 0},
		{errors.New("mikan panel: state: bad answer"), mikanCodeFailed, 0, 0},
	}
	for _, tc := range cases {
		code, retryAfter, after := mikanFailure(tc.err)
		if code != tc.code || retryAfter != tc.retryAfter || after != tc.after {
			t.Fatalf("mikanFailure(%v) = %q %d %d", tc.err, code, retryAfter, after)
		}
	}
}

func TestMikanBaseSameURLHost(t *testing.T) {
	const sub = "https://Panel.Example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx?format=clash"
	for link, want := range map[string]bool{
		"https://panel.example.test/brand/logo.png":      true,
		"https://panel.example.test:8443/brand/logo.png": false,
		"https://cdn.example.test/logo.png":              false,
		"":                                               false,
	} {
		if got := sameURLHost(link, sub); got != want {
			t.Fatalf("sameURLHost(%q) = %v", link, got)
		}
	}
	if sameURLHost("https://panel.example.test/logo", "") {
		t.Fatal("a logo matched a missing subscription link")
	}
}

func TestMikanBaseAppliedConnFollowsTheBuild(t *testing.T) {
	const body = "proxies:\n  - {name: node, type: ss, server: 127.0.0.1, port: 8388, cipher: aes-128-gcm, password: x}\n" +
		"proxy-groups:\n  - {name: Main, type: select, proxies: [node, DIRECT]}\nrules:\n  - MATCH,Main\n"
	var version atomic.Value
	version.Store("1.0123456789abcdef")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(mikanapi.ConnHeader, version.Load().(string))
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	dir := t.TempDir()
	build := func() {
		t.Helper()
		if outcome, err := tryWriteMergedFullProfile(dir, srv.URL, "", "", "", "", 9090, 7890, "s", "proxy", true, false); err != nil || outcome != pipelineOK {
			t.Fatalf("build: %s %v", outcome, err)
		}
	}
	applied := func() string { return readMikanConnFile(appliedConnPath(dir)) }
	cached := func() string { return readMikanConnFile(subscriptionConnCachePath(dir)) }

	build() // first build: no cache, the body is fetched now
	if applied() != "1.0123456789abcdef" || cached() != "1.0123456789abcdef" {
		t.Fatalf("first build: applied %q cached %q", applied(), cached())
	}
	version.Store("2.0123456789abcdef")
	build() // from the cache; the next body is fetched in the background
	deadline := time.Now().Add(10 * time.Second)
	for cached() != "2.0123456789abcdef" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if applied() != "1.0123456789abcdef" || cached() != "2.0123456789abcdef" {
		t.Fatalf("after a background refresh: applied %q (want the built body's) cached %q", applied(), cached())
	}
	build()
	if applied() != "2.0123456789abcdef" {
		t.Fatalf("rebuild from the new cache: applied %q", applied())
	}
	writeKeptFile(appliedConnPath(dir), "")
	if _, err := os.Stat(appliedConnPath(dir)); !os.IsNotExist(err) {
		t.Fatal("an empty version left its file")
	}
	if err := os.WriteFile(appliedConnPath(dir), []byte("not a version"), 0o600); err != nil {
		t.Fatal(err)
	}
	if applied() != "" {
		t.Fatal("a broken file read as a version")
	}
}

// A fetched body's profile came at the Date of the answer that brought it, the
// panel's clock; at the device's clock as the fetch began only when the answer
// has no Date.
func TestMikanBaseProfileAtOfAnAnswer(t *testing.T) {
	start := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	h := http.Header{}
	h.Set(mikanapi.ConnHeader, "1796256000123.0f9e8d7c6b5a4932")
	for date, want := range map[string]time.Time{
		"Thu, 03 Dec 2026 11:58:00 GMT": time.Date(2026, 12, 3, 11, 58, 0, 0, time.UTC),
		"Thu, 03 Dec 2026 12:30:00 GMT": time.Date(2026, 12, 3, 12, 30, 0, 0, time.UTC), // the panel's clock, whichever way it is
		"":                              start,
		"yesterday":                     start,
	} {
		h.Set("Date", date)
		if m := subscriptionBodyMetaOf(h, start); m.at != want.Unix() || m.conn != "1796256000123.0f9e8d7c6b5a4932" {
			t.Fatalf("Date %q: %+v, want %d", date, m, want.Unix())
		}
	}
	if m := subscriptionBodyMetaOf(nil, start); m != (subscriptionBodyMeta{at: start.Unix()}) {
		t.Fatalf("no answer at all (mieru): %+v", m)
	}

	m := subscriptionBodyMeta{conn: "1.0123456789abcdef", at: 5}
	for again, want := range map[subscriptionBodyMeta]subscriptionBodyMeta{
		m:                                   m,
		{conn: "2.0123456789abcdef", at: 5}: {at: 5},
		{conn: "1.0123456789abcdef", at: 6}: {conn: "1.0123456789abcdef"},
		{}:                                  {},
	} {
		if got := m.keptBy(again); got != want {
			t.Fatalf("%+v read again as %+v: %+v, want %+v", m, again, got, want)
		}
	}

	path := filepath.Join(t.TempDir(), "subscription.cache.at")
	writeProfileAtFile(path, 1796256000)
	if got := readProfileAtFile(path); got != 1796256000 {
		t.Fatalf("read back %d", got)
	}
	writeProfileAtFile(path, 0)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an unknown time left its file")
	}
	for _, bad := range []string{"not a time", "-5", "0", "17962560001796256000"} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readProfileAtFile(path); got != 0 {
			t.Fatalf("%q read as %d", bad, got)
		}
	}
}

// The profile's time goes with the body as its version does: kept with the
// cached body and, once a config is built of that body, with the config. The
// running config keeps the time of its own body while a newer one is cached.
func TestMikanBaseProfileAtFollowsTheBody(t *testing.T) {
	const body = "proxies:\n  - {name: node, type: ss, server: 127.0.0.1, port: 8388, cipher: aes-128-gcm, password: x}\n" +
		"proxy-groups:\n  - {name: Main, type: select, proxies: [node, DIRECT]}\nrules:\n  - MATCH,Main\n"
	var date atomic.Value
	served := time.Date(2026, 12, 3, 11, 58, 0, 0, time.UTC)
	date.Store(served)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", date.Load().(time.Time).Format(http.TimeFormat))
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	dir := t.TempDir()
	build := func(link string) {
		t.Helper()
		if outcome, err := tryWriteMergedFullProfile(dir, link, "", "", "", "", 9090, 7890, "s", "proxy", true, false); err != nil || outcome != pipelineOK {
			t.Fatalf("build: %s %v", outcome, err)
		}
	}
	applied := func() int64 { return readProfileAtFile(appliedAtPath(dir)) }
	cached := func() int64 { return readProfileAtFile(subscriptionAtCachePath(dir)) }

	build(srv.URL) // no cached body: it is fetched now
	if applied() != served.Unix() || cached() != served.Unix() {
		t.Fatalf("first build: applied %d cached %d, want %d", applied(), cached(), served.Unix())
	}
	refreshed := served.Add(time.Hour)
	date.Store(refreshed)
	if err := refreshSubscriptionBodyCache(context.Background(), dir, srv.URL, ""); err != nil {
		t.Fatal(err)
	}
	if applied() != served.Unix() || cached() != refreshed.Unix() {
		t.Fatalf("after a refresh: applied %d (want the built body's) cached %d", applied(), cached())
	}
	// A build of the cached body; the refresh it starts finds the link out of
	// reach and brings nothing.
	offline := "http://127.0.0.1:1/sub/AbCdEfGhIjKlMnOpQrStUvWx"
	build(offline)
	if applied() != refreshed.Unix() {
		t.Fatalf("a build of the refreshed body: applied %d", applied())
	}
	// A body cached by an older Kabosu has no time: neither has a config
	// built of it, and no reach report may name its profile.
	writeProfileAtFile(subscriptionAtCachePath(dir), 0)
	build(offline)
	if _, err := os.Stat(appliedAtPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("a config of a body of unknown time has the time %d", applied())
	}
}

// A hand-edited config came from no body the app knows the time of.
func TestMikanBaseHandEditedConfigHasNoProfileTime(t *testing.T) {
	var bundle embed.FS
	a := NewApp(bundle)
	dir := t.TempDir()
	const config = "mixed-port: 7890\nproxies:\n  - {name: node, type: ss, server: 127.0.0.1, port: 8388, cipher: aes-128-gcm, password: x}\n" +
		"proxy-groups:\n  - {name: Main, type: select, proxies: [node, DIRECT]}\nrules:\n  - MATCH,Main\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	writeProfileAtFile(appliedAtPath(dir), 1796256000)
	if err := writeRuntimeConfigIfNeeded(a, "", dir, Profile{ID: "mikan-base-hand", SkipAutoConfig: true}, 9090, 7890, "s", "proxy", true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(appliedAtPath(dir)); !os.IsNotExist(err) {
		t.Fatal("a hand-edited config kept the time of a profile")
	}
}

func TestMikanBaseBareProviderNamesTheApp(t *testing.T) {
	var bundle embed.FS
	a := NewApp(bundle)
	dir := t.TempDir()
	// An unreachable link leaves no full profile: the core fetches it itself.
	if err := a.writeRuntimeConfig(dir, "https://127.0.0.1:1/sub/AbCdEfGhIjKlMnOpQrStUvWx", "", "", "", "", 9090, 7890, "s", "proxy", true, false); err != nil {
		t.Fatal(err)
	}
	cfg := readYAMLMapForTest(t, filepath.Join(dir, "config.yaml"))
	providers, _ := cfg["proxy-providers"].(map[string]any)
	sub1, _ := providers["sub1"].(map[string]any)
	header, _ := sub1["header"].(map[string]any)
	values, _ := header[mikanapi.AppHeader].([]any)
	if len(values) != 1 || values[0] != "kabosu/"+AppVersion {
		t.Fatalf("the core's own subscription fetch does not name the app: %#v", sub1)
	}
}

func TestMikanBaseReachSwitchDefaultsOn(t *testing.T) {
	var p PrivacySettings
	if !p.IsReachReportsEnabled() {
		t.Fatal("reach reports off by default")
	}
	off := false
	p.ReachReports = &off
	if p.IsReachReportsEnabled() {
		t.Fatal("the switch did not turn reach reports off")
	}
}
