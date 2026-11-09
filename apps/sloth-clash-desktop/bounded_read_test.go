package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/age"
	"github.com/metacubex/age/armor"
)

// padJSON right-pads a JSON document with spaces to exactly size bytes, so the
// padded body still decodes to the same value.
func padJSON(t *testing.T, doc []byte, size int) []byte {
	t.Helper()
	if len(doc) > size {
		t.Fatalf("fixture of %d bytes cannot be padded to %d", len(doc), size)
	}
	return append(append([]byte(nil), doc...), bytes.Repeat([]byte(" "), size-len(doc))...)
}

// padYAML right-pads a YAML document with a trailing comment line to exactly
// size bytes, so the padded body still parses to the same document.
func padYAML(t *testing.T, body []byte, size int) []byte {
	t.Helper()
	if len(body)+2 > size || !bytes.HasSuffix(body, []byte("\n")) {
		t.Fatalf("fixture of %d bytes cannot be padded to %d", len(body), size)
	}
	out := append(append([]byte(nil), body...), '#')
	out = append(out, bytes.Repeat([]byte("x"), size-len(body)-2)...)
	return append(out, '\n')
}

// coreJSONServer is a fake controller answering routes (path only) with 200.
func coreJSONServer(t *testing.T, routes map[string][]byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

func TestReadBoundedAtAndOverLimit(t *testing.T) {
	got, err := readBounded(bytes.NewReader(bytes.Repeat([]byte("a"), 1024)), "x", 1024)
	if err != nil || len(got) != 1024 {
		t.Fatalf("at limit: %d bytes, %v", len(got), err)
	}
	got, err = readBounded(bytes.NewReader(bytes.Repeat([]byte("a"), 1025)), "GET /thing", 1024)
	if err == nil || got != nil || err.Error() != "GET /thing response exceeds the 1 KiB limit" || !isReadLimitError(err) {
		t.Fatalf("over limit: %d bytes, %v", len(got), err)
	}
	if isReadLimitError(fmt.Errorf("wrapped: %w", io.ErrUnexpectedEOF)) {
		t.Fatal("an unrelated error is a limit error")
	}
	if !isReadLimitError(fmt.Errorf("wrapped: %w", err)) {
		t.Fatal("a wrapped limit error is not recognised")
	}
	for limit, want := range map[int64]string{32 << 20: "32 MiB", 512 << 10: "512 KiB", 1000: "1000 bytes"} {
		if got := formatByteLimit(limit); got != want {
			t.Fatalf("formatByteLimit(%d) = %q, want %q", limit, got, want)
		}
	}
}

func TestCoreJSONLimitForRoute(t *testing.T) {
	cases := map[string]int64{
		"/connections":                        coreConnectionsMaxJSONBytes,
		"/connections?x=1":                    coreConnectionsMaxJSONBytes,
		"/proxies":                            coreProxiesMaxJSONBytes,
		"/proxies/":                           coreProxiesMaxJSONBytes,
		"/rules":                              coreRulesMaxJSONBytes,
		"/providers/rules":                    coreRulesMaxJSONBytes,
		"/version":                            coreVersionMaxJSONBytes,
		"/proxies/node/delay?url=x":           coreDelayMaxJSONBytes,
		"/group/Auto/delay?url=x":             coreDefaultMaxJSONBytes,
		"/proxies/Auto":                       coreDefaultMaxJSONBytes,
		"/configs":                            coreDefaultMaxJSONBytes,
		"/providers/proxies/sub1/healthcheck": coreDefaultMaxJSONBytes,
	}
	for route, want := range cases {
		if got := coreJSONLimitForRoute(route); got != want {
			t.Fatalf("coreJSONLimitForRoute(%q) = %d, want %d", route, got, want)
		}
	}
}

func ipcTestResponse(status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body))}
}

func TestReadSlothIPCBodyRefusesOversizedJSON(t *testing.T) {
	doc := []byte(`{"code":0,"message":"ok","data":{"version":"1.2.3"}}`)
	got, err := readSlothIPCBody(ipcTestResponse(200, padJSON(t, doc, slothIPCMaxBodyBytes)), http.MethodGet, "/version")
	if err != nil || len(got) != slothIPCMaxBodyBytes {
		t.Fatalf("at limit: %d bytes, %v", len(got), err)
	}
	var env struct{ Message string }
	if err := json.Unmarshal(got, &env); err != nil || env.Message != "ok" {
		t.Fatalf("at-limit envelope did not parse: %+v %v", env, err)
	}
	_, err = readSlothIPCBody(ipcTestResponse(200, padJSON(t, doc, slothIPCMaxBodyBytes+1)), http.MethodGet, "/version")
	if err == nil || err.Error() != "IPC GET /version response exceeds the 512 KiB limit" {
		t.Fatalf("oversized 2xx body: %v", err)
	}
	// Error bodies are only quoted, so they are still truncated, not refused.
	got, err = readSlothIPCBody(ipcTestResponse(500, bytes.Repeat([]byte("e"), slothIPCMaxBodyBytes+10)), http.MethodPost, "/clash/start")
	if err != nil || len(got) != slothIPCMaxBodyBytes {
		t.Fatalf("oversized error body: %d bytes, %v", len(got), err)
	}
}

func TestFetchVersionAtAndOverLimit(t *testing.T) {
	doc := []byte(`{"meta":true,"version":"v1.19.28"}`)
	at := coreJSONServer(t, map[string][]byte{"/version": padJSON(t, doc, coreVersionMaxJSONBytes)})
	if v, err := fetchVersionAt(at, ""); err != nil || v != "v1.19.28" {
		t.Fatalf("at limit: %q %v", v, err)
	}
	over := coreJSONServer(t, map[string][]byte{"/version": padJSON(t, doc, coreVersionMaxJSONBytes+1)})
	if _, err := fetchVersionAt(over, ""); err == nil || err.Error() != "GET /version response exceeds the 64 KiB limit" {
		t.Fatalf("oversized body: %v", err)
	}
}

func TestFetchMihomoDelayAtAndOverLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	doc := []byte(`{"delay":123}`)
	at := coreJSONServer(t, map[string][]byte{"/proxies/node/delay": padJSON(t, doc, coreDelayMaxJSONBytes)})
	if ms, err := fetchMihomoDelayToURL(ctx, at, "", "node", "http://example.test/204"); err != nil || ms != 123 {
		t.Fatalf("at limit: %d %v", ms, err)
	}
	over := coreJSONServer(t, map[string][]byte{"/proxies/node/delay": padJSON(t, doc, coreDelayMaxJSONBytes+1)})
	if _, err := fetchMihomoDelayToURL(ctx, over, "", "node", "http://example.test/204"); err == nil ||
		err.Error() != "GET /proxies/<name>/delay response exceeds the 4 KiB limit" {
		t.Fatalf("oversized body: %v", err)
	}
}

// /proxies above the former 4 MiB cap is read whole; past its own cap it is
// refused instead of failing as "unexpected end of JSON input".
func TestPullProxyGroupsAtAndOverLimit(t *testing.T) {
	doc := []byte(`{"proxies":{"GLOBAL":{"type":"Selector","now":"a","all":["a"]},"a":{"type":"Shadowsocks"}}}`)
	at := coreJSONServer(t, map[string][]byte{"/proxies": padJSON(t, doc, 5<<20)})
	if _, err := pullProxyGroupsFromCore(at, ""); err != nil {
		t.Fatalf("5 MiB /proxies: %v", err)
	}
	over := coreJSONServer(t, map[string][]byte{"/proxies": padJSON(t, doc, coreProxiesMaxJSONBytes+1)})
	if _, err := pullProxyGroupsFromCore(over, ""); err == nil || err.Error() != "GET /proxies response exceeds the 48 MiB limit" {
		t.Fatalf("oversized /proxies: %v", err)
	}
}

// The Rules screen parses the whole /rules body: it must never be cut to a
// display length (that turned a populated core into an empty table).
func TestRulesOverviewKeepsWholeJSON(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`{"rules":[`)
	const n = 5000
	for i := range n {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `{"type":"DomainSuffix","payload":"site%d.example.com","proxy":"Proxy"}`, i)
	}
	sb.WriteString(`]}`)
	rules := []byte(sb.String())
	if len(rules) < 256<<10 {
		t.Fatalf("fixture (%d bytes) must exceed the former 256 KiB read cap", len(rules))
	}
	listen := coreJSONServer(t, map[string][]byte{
		"/rules":           rules,
		"/providers/rules": []byte(`{"providers":{}}`),
	})
	out := (&App{}).rulesOverviewFetch(listen, "")
	if out.LastError != "" || !out.Reachable {
		t.Fatalf("overview: %+v", out.LastError)
	}
	var parsed struct {
		Rules []json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal([]byte(out.RulesBody), &parsed); err != nil || len(parsed.Rules) != n {
		t.Fatalf("rules body: %d rules, %v", len(parsed.Rules), err)
	}
	if out.RuleProvidersBody != `{"providers":{}}` {
		t.Fatalf("providers body: %q", out.RuleProvidersBody)
	}

	broken := coreJSONServer(t, map[string][]byte{"/rules": []byte(`{"rules":[`)})
	if out := (&App{}).rulesOverviewFetch(broken, ""); out.LastError == "" || out.Reachable {
		t.Fatalf("invalid rules JSON accepted: %+v", out)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// stubGitHubHTTP serves routes (keyed by URL path) through githubAPIHTTPClient
// for the duration of the test.
func stubGitHubHTTP(t *testing.T, status int, routes map[string][]byte) {
	t.Helper()
	prev := githubAPIHTTPClient
	githubAPIHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, ok := routes[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s", r.URL)
			return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
		}
		return &http.Response{StatusCode: status, Status: strconv.Itoa(status) + " " + http.StatusText(status), Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})}
	t.Cleanup(func() { githubAPIHTTPClient = prev })
}

func TestFetchLatestGitHubReleaseAtAndOverLimit(t *testing.T) {
	const path = "/repos/" + githubOwner + "/" + githubRepo + "/releases/latest"
	doc := []byte(`{"tag_name":"v1.0.0","html_url":"https://example.test/r","body":"notes"}`)

	stubGitHubHTTP(t, 200, map[string][]byte{path: padJSON(t, doc, githubReleaseMaxJSONBytes)})
	tag, htmlURL, notes, _, _, err := fetchLatestGitHubRelease(updateChannelStable)
	if err != nil || tag != "v1.0.0" || htmlURL != "https://example.test/r" || notes != "notes" {
		t.Fatalf("at limit: %q %q %q %v", tag, htmlURL, notes, err)
	}

	stubGitHubHTTP(t, 200, map[string][]byte{path: padJSON(t, doc, githubReleaseMaxJSONBytes+1)})
	if _, _, _, _, _, err := fetchLatestGitHubRelease(updateChannelStable); err == nil || err.Error() != "GitHub API response exceeds the 8 MiB limit" {
		t.Fatalf("oversized body: %v", err)
	}

	// Error bodies are only quoted: an oversized one still reports the status.
	stubGitHubHTTP(t, 403, map[string][]byte{path: bytes.Repeat([]byte("e"), githubReleaseMaxJSONBytes+10)})
	want := "GitHub API 403 Forbidden: " + strings.Repeat("e", 200)
	if _, _, _, _, _, err := fetchLatestGitHubRelease(updateChannelStable); err == nil || err.Error() != want {
		t.Fatalf("oversized error body: %v", err)
	}
}

func TestDownloadAssetBytesAtAndOverLimit(t *testing.T) {
	const limit = 64 * 1024
	at := bytes.Repeat([]byte("a"), limit)
	stubGitHubHTTP(t, 200, map[string][]byte{"/at": at, "/over": append(append([]byte(nil), at...), 'a')})
	got, err := downloadAssetBytes("https://example.test/at", limit)
	if err != nil || !bytes.Equal(got, at) {
		t.Fatalf("at limit: %d bytes, %v", len(got), err)
	}
	got, err = downloadAssetBytes("https://example.test/over", limit)
	if err == nil || got != nil || err.Error() != "release asset response exceeds the 64 KiB limit" {
		t.Fatalf("oversized asset: %d bytes, %v", len(got), err)
	}
}

// An oversized checksums file or signature is refused before signature
// verification instead of being verified (or parsed) truncated.
func TestResolveInstallerDigestRefusesOversizedAssets(t *testing.T) {
	const releasePath = "/repos/" + githubOwner + "/" + githubRepo + "/releases/tags/v9.9.9"
	release := []byte(`{"assets":[` +
		`{"name":"SHA256SUMS","browser_download_url":"https://example.test/SHA256SUMS"},` +
		`{"name":"SHA256SUMS.minisig","browser_download_url":"https://example.test/SHA256SUMS.minisig"}]}`)
	checksums := []byte(strings.Repeat("0", 64) + "  Kabosu-amd64-installer.exe\n")

	cases := []struct {
		name      string
		checksums []byte
		signature []byte
		want      string
	}{
		{"checksums", padJSON(t, checksums, 1*1024*1024+1), []byte("sig"), "download checksums: release asset response exceeds the 1 MiB limit"},
		{"signature", checksums, bytes.Repeat([]byte("s"), 64*1024+1), "download signature: release asset response exceeds the 64 KiB limit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubGitHubHTTP(t, 200, map[string][]byte{
				releasePath:           release,
				"/SHA256SUMS":         tc.checksums,
				"/SHA256SUMS.minisig": tc.signature,
			})
			digest, verified, err := (&App{}).resolveInstallerDigest("v9.9.9", "Kabosu-amd64-installer.exe")
			if err == nil || err.Error() != tc.want || digest != "" || verified {
				t.Fatalf("got %q %v %v, want error %q", digest, verified, err, tc.want)
			}
		})
	}
}

// --- Subscription bodies ---------------------------------------------------

const limitTestSubscriptionYAML = "proxies:\n  - {name: a, type: ss, server: 1.1.1.1, port: 443, cipher: aes-128-gcm, password: x}\nproxy-groups:\n  - {name: Proxy, type: select, proxies: [a]}\nrules:\n  - MATCH,Proxy\n"

func limitTestSubscriptionServer(t *testing.T, body *atomic.Pointer[[]byte]) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/yaml")
		_, _ = w.Write(*body.Load())
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/sub"
}

func fetchLimitTestSubscription(t *testing.T, url, ageKey string) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	body, _, err := fetchSubscriptionBody(ctx, url, ageKey)
	return body, err
}

func ageArmorForTest(t *testing.T, recipient age.Recipient, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	aw := armor.NewWriter(&buf)
	w, err := age.Encrypt(aw, recipient)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := aw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A body above the former 6 MiB cap is read whole (it used to be cut and
// still parse with nodes missing); past the caps it is refused.
func TestFetchSubscriptionBodyAtAndOverLimit(t *testing.T) {
	yaml := []byte(limitTestSubscriptionYAML)
	var body atomic.Pointer[[]byte]
	url := limitTestSubscriptionServer(t, &body)

	at := padYAML(t, yaml, subscriptionMaxBodyBytes)
	body.Store(&at)
	got, err := fetchLimitTestSubscription(t, url, "")
	if err != nil || len(got) != subscriptionMaxBodyBytes {
		t.Fatalf("at limit: %d bytes, %v", len(got), err)
	}
	if doc, err := parseClashDocToMap(got); err != nil || !subscriptionDocIsFullProfile(doc) {
		t.Fatalf("at-limit body did not parse as a full profile: %v", err)
	}

	for _, tc := range []struct {
		size int
		want string
	}{
		{subscriptionMaxBodyBytes + 1, "subscription response exceeds the 32 MiB limit"},
		{subscriptionMaxWireBytes + 1, "subscription response exceeds the 48 MiB limit"},
	} {
		over := padYAML(t, yaml, tc.size)
		body.Store(&over)
		got, err := fetchLimitTestSubscription(t, url, "")
		if err == nil || err.Error() != tc.want || got != nil || !isReadLimitError(err) {
			t.Fatalf("size %d: %d bytes, %v", tc.size, len(got), err)
		}
		if isTransientFetchError(err) {
			t.Fatalf("an oversized body is classified as transient: %v", err)
		}
	}
}

func TestFetchAgeSubscriptionAtAndOverLimit(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	yaml := []byte(limitTestSubscriptionYAML)
	var body atomic.Pointer[[]byte]
	url := limitTestSubscriptionServer(t, &body)

	at := ageArmorForTest(t, id.Recipient(), padYAML(t, yaml, subscriptionMaxBodyBytes))
	if int64(len(at)) > subscriptionMaxWireBytes {
		t.Fatalf("an armored body at the content cap (%d bytes) does not fit the wire cap", len(at))
	}
	body.Store(&at)
	got, err := fetchLimitTestSubscription(t, url, id.String())
	if err != nil || len(got) != subscriptionMaxBodyBytes {
		t.Fatalf("at limit: %d bytes, %v", len(got), err)
	}

	over := ageArmorForTest(t, id.Recipient(), padYAML(t, yaml, subscriptionMaxBodyBytes+1))
	body.Store(&over)
	got, err = fetchLimitTestSubscription(t, url, id.String())
	if err == nil || err.Error() != "decrypted subscription response exceeds the 32 MiB limit" || got != nil {
		t.Fatalf("oversized plaintext: %d bytes, %v", len(got), err)
	}
}

// An oversized body on a first Connect must fail loudly, not fall back to the
// bare provider profile that hides why the groups and rules are gone.
func TestFullProfilePipelineRefusesOversizedSubscription(t *testing.T) {
	over := padYAML(t, []byte(limitTestSubscriptionYAML), subscriptionMaxBodyBytes+1)
	var body atomic.Pointer[[]byte]
	body.Store(&over)
	url := limitTestSubscriptionServer(t, &body)
	dataDir := t.TempDir()

	outcome, err := tryWriteMergedFullProfile(dataDir, url, "", "", "", "", 9090, 7890, "s", "proxy", true, false)
	if outcome != pipelineBodyTooLarge || outcome.useBareFallback() || !isReadLimitError(err) {
		t.Fatalf("outcome %s, err %v", outcome, err)
	}
	if _, statErr := os.Stat(subscriptionBodyCachePath(dataDir)); !os.IsNotExist(statErr) {
		t.Fatalf("oversized body reached the cache: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dataDir, "config.yaml")); !os.IsNotExist(statErr) {
		t.Fatalf("a config was written from the oversized body: %v", statErr)
	}
}

// The explicit Refresh tolerates transient body failures, but an oversized
// body reaches the UI. LastUpdated stays put (the body was not refreshed); the
// attempt and its error are recorded instead, which keeps the auto-update loop
// from re-downloading it every minute, and the last good cache survives.
func TestRefreshProfileSubscriptionSurfacesOversizedBody(t *testing.T) {
	small := []byte(limitTestSubscriptionYAML)
	var body atomic.Pointer[[]byte]
	body.Store(&small)
	url := limitTestSubscriptionServer(t, &body)
	const profileID = "profile-920001"
	root, err := slothDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(root, "runtime", profileID)
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })

	a := &App{profiles: []Profile{{ID: profileID, Name: "big", Type: "subscription", URL: url}}}
	if _, err := a.refreshProfileSubscription(profileID, false); err != nil {
		t.Fatalf("normal refresh: %v", err)
	}
	if cached := readSubscriptionBodyCache(dataDir); !bytes.Equal(cached, small) {
		t.Fatalf("normal refresh cached %d bytes, want %d", len(cached), len(small))
	}

	over := padYAML(t, small, subscriptionMaxBodyBytes+1)
	body.Store(&over)
	const lastGood = int64(1000)
	a.profiles[0].LastUpdated = lastGood
	state, err := a.refreshProfileSubscription(profileID, false)
	if err == nil || err.Error() != "subscription response exceeds the 32 MiB limit" {
		t.Fatalf("oversized refresh: %v", err)
	}
	got := state.Profile.Profiles[0]
	if got.LastUpdated != lastGood {
		t.Fatalf("LastUpdated = %d, want %d (an oversized body is not an update)", got.LastUpdated, lastGood)
	}
	if got.LastUpdateAttempt <= lastGood || got.LastUpdateError != "subscription response exceeds the 32 MiB limit" || got.LastUpdateErrorTransient {
		t.Fatalf("attempt=%d error=%q transient=%v", got.LastUpdateAttempt, got.LastUpdateError, got.LastUpdateErrorTransient)
	}
	if !bytes.Equal(readSubscriptionBodyCache(dataDir), small) {
		t.Fatal("oversized refresh replaced the last-known-good cache")
	}
}
