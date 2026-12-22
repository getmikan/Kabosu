package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"SlothClashDesktop/mikanapi"
)

// ---------------------------------------------------------------------------
// HTTP fetch + cache + tryWriteMergedFullProfile.
//
// Hot path summary:
//
//   tryWriteMergedFullProfile (called from writeRuntimeConfig)
//     ├── readSubscriptionBodyCache (cache hit → use immediately + bg refresh)
//     │       └── kickBackgroundSubscriptionRefresh
//     │           └── inflightSubscriptionFetch (singleflight dedup)
//     │               └── refreshSubscriptionBodyCache
//     │                       └── fetchSubscriptionBody (50 s timeout)
//     └── on cache miss: blocking fetchSubscriptionBody (55 s)
// ---------------------------------------------------------------------------

// Subscription size caps. A truncated body is worse than none: YAML cut at a
// node boundary still parses and silently drops nodes, groups and rules, so an
// oversized body is refused with an explicit error instead.
//
// Block YAML with mixed vless-reality / vmess-ws / ss2022 / hysteria2 nodes,
// five groups listing every node, per-country groups and 3000 inline rules
// costs ~825 B per node; 10k nodes = 7.9 MiB, which the former 6 MiB cap
// truncated. 32 MiB leaves 4x headroom (~40k nodes) while still bounding
// memory.
//
// The wire cap covers an age-armored body whose plaintext is at the content
// cap: base64 (4/3), armor line breaks (65/64) and per-chunk tags measure
// 1.355x, so 32 MiB of YAML arrives as 43.3 MiB; 48 MiB covers it.
const (
	subscriptionMaxBodyBytes = 32 << 20
	subscriptionMaxWireBytes = 48 << 20
)

// fetchSubscriptionBody returns the (decrypted) subscription body plus the
// response headers of the successful GET — the same response carries the
// optional brand manifest (branding.go), so callers can capture it without a
// second billed request. Header is nil for non-HTTP sources (mieru).
func fetchSubscriptionBody(ctx context.Context, rawURL string, ageKey string) ([]byte, http.Header, error) {
	norm, err := normalizeSubscriptionURL(rawURL)
	if err != nil {
		return nil, nil, err
	}
	if subscriptionURLIsMieru(norm) {
		b, err := buildMieruSubscriptionYAML(norm)
		return b, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, norm, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", subscriptionUserAgentCurrent())
	applySubscriptionIdentityHeaders(req)

	client := &http.Client{
		Timeout: 50 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return checkSubscriptionRedirect(req, via)
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, nil, fmt.Errorf("subscription HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	body, err := readBounded(resp.Body, "subscription", subscriptionMaxWireBytes)
	if err != nil {
		return nil, nil, err
	}
	// Providers may ship the body age-encrypted; decrypt BEFORE caching/parsing
	// so every downstream consumer keeps seeing plain YAML.
	body, err = decryptSubscriptionBodyIfAge(body, ageKey)
	if err != nil {
		return nil, nil, err
	}
	// The wire cap leaves room for age armor; the content cap applies to what
	// the pipeline actually parses, encrypted or not.
	if int64(len(body)) > subscriptionMaxBodyBytes {
		return nil, nil, &readLimitError{What: "subscription", Limit: subscriptionMaxBodyBytes}
	}
	return body, resp.Header, nil
}

// subscriptionBodyCachePath returns the on-disk location where we persist the
// last-known-good subscription body bytes for a given runtime dataDir. The
// cache is the PRIMARY source on every Connect — the HTTP fetch runs in the
// background to refresh the cache for the NEXT connect, so Connect itself is
// never blocked on a slow / flaky subscription provider (previously a single
// slow origin could add 5–50 s of latency to Connect). This mirrors
// clash-verge-rev's behaviour: the runtime uses the last profile file on disk
// and subscription updates are a separate scheduled / manual operation.
func subscriptionBodyCachePath(dataDir string) string {
	return filepath.Join(dataDir, "subscription.cache.yaml")
}

func writeSubscriptionBodyCache(dataDir string, body []byte) {
	if dataDir == "" || len(body) == 0 {
		return
	}
	_ = os.MkdirAll(dataDir, 0o755)
	_ = atomicWriteFile(subscriptionBodyCachePath(dataDir), body, 0o600)
}

func readSubscriptionBodyCache(dataDir string) []byte {
	if dataDir == "" {
		return nil
	}
	b, err := os.ReadFile(subscriptionBodyCachePath(dataDir))
	if err != nil {
		return nil
	}
	return b
}

// refreshSubscriptionBodyCache synchronously fetches the subscription body and
// writes it to the on-disk cache. Called from RefreshProfileSubscription and
// the background auto-update loop so the next Connect for that profile uses
// the freshly fetched body (cache-first semantics). On fetch failure it
// leaves the existing cache untouched — a transient flap must never wipe the
// last-known-good body.
func refreshSubscriptionBodyCache(ctx context.Context, dataDir, subURL, ageKey string) error {
	if strings.TrimSpace(dataDir) == "" || strings.TrimSpace(subURL) == "" {
		return nil
	}
	start := time.Now()
	body, hdr, err := fetchSubscriptionBody(ctx, subURL, ageKey)
	if err == nil && len(bytes.TrimSpace(body)) == 0 {
		err = errEmptySubscriptionBody
	}
	// A web page never replaces the last good body: a parked domain would
	// otherwise leave the profile with nothing to connect to.
	if err == nil && looksLikeWebPage(body) {
		err = errWebPageSubscriptionBody
	}
	if err != nil {
		return err
	}
	writeSubscriptionBodyCache(dataDir, body)
	writeSubscriptionBodyMeta(dataDir, subscriptionBodyMetaOf(hdr, start))
	persistBrandManifestFromHeaders(dataDir, subURL, hdr)
	recordDesyncProviderHeaders(dataDir, subURL, hdr)
	return nil
}

// The connections' version (X-Mikan-Conn) of the cached body and of the body
// the runtime config was last built from. They differ after a background
// refresh: Connect uses the cached body and fetches the next one meanwhile, so
// the version the panel's GET app/changes must compare with is the applied one.
func subscriptionConnCachePath(dataDir string) string {
	return filepath.Join(dataDir, "subscription.cache.conn")
}

func appliedConnPath(dataDir string) string {
	return filepath.Join(dataDir, "config.conn")
}

// writeKeptFile keeps a value next to the file it belongs to (a version, a
// profile's time); "" (unknown: a panel without versions, no mikan panel at
// all) removes it.
func writeKeptFile(path, value string) {
	if value == "" {
		_ = os.Remove(path)
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = atomicWriteFile(path, []byte(value), 0o600)
}

// readMikanConnFile returns a kept version; "" when absent or not a version.
func readMikanConnFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 64 {
		return ""
	}
	h := http.Header{}
	h.Set(mikanapi.ConnHeader, string(b))
	return mikanapi.ConnOf(h)
}

// When the app got the profile of the cached body and of the body the runtime
// config was last built from, unix seconds: a mikan panel's POST app/reach
// takes the profile its checks ran against by it (profile_at) and counts a
// server it changed since as stale.
func subscriptionAtCachePath(dataDir string) string {
	return filepath.Join(dataDir, "subscription.cache.at")
}

func appliedAtPath(dataDir string) string {
	return filepath.Join(dataDir, "config.at")
}

// profileAtMaxBytes is the longest a kept profile's time may be: the digits
// of an int64.
const profileAtMaxBytes = 19

// subscriptionBodyMeta is what is kept next to a body: its connections'
// version and when its profile came. Zero values are unknown.
type subscriptionBodyMeta struct {
	conn string
	at   int64
}

// subscriptionBodyMetaOf is the meta of a body fetched from start on: the
// version its answer names, and the answer's Date, which is the panel's clock
// (a mikan-sub edge passes the panel's on). Only an answer without one (a
// mieru link has no answer at all) takes the device's clock as the fetch
// began: never a later one, which would pass a server the panel changed
// meanwhile as checked the new way.
func subscriptionBodyMetaOf(hdr http.Header, start time.Time) subscriptionBodyMeta {
	m := subscriptionBodyMeta{conn: mikanapi.ConnOf(hdr), at: start.Unix()}
	if t, err := http.ParseTime(hdr.Get("Date")); err == nil && t.Unix() > 0 {
		m.at = t.Unix()
	}
	return m
}

// writeSubscriptionBodyMeta keeps the cached body's meta, after the body: a
// build reads it on both sides of the body (keptBy), so it never pairs an
// older body with a newer time.
func writeSubscriptionBodyMeta(dataDir string, m subscriptionBodyMeta) {
	writeKeptFile(subscriptionConnCachePath(dataDir), m.conn)
	writeProfileAtFile(subscriptionAtCachePath(dataDir), m.at)
}

func readSubscriptionBodyMeta(dataDir string) subscriptionBodyMeta {
	return subscriptionBodyMeta{conn: readMikanConnFile(subscriptionConnCachePath(dataDir)), at: readProfileAtFile(subscriptionAtCachePath(dataDir))}
}

// keptBy is m as read again after the body: what changed in between (a
// background refresh landed) is unknown rather than paired with the wrong
// body.
func (m subscriptionBodyMeta) keptBy(again subscriptionBodyMeta) subscriptionBodyMeta {
	if again.conn != m.conn {
		m.conn = ""
	}
	if again.at != m.at {
		m.at = 0
	}
	return m
}

// writeAppliedMeta keeps the meta of the body the runtime config was built
// from, after the config: the reach index reads the time before the config,
// so a newer time never goes with an older config.
func writeAppliedMeta(dataDir string, m subscriptionBodyMeta) {
	writeKeptFile(appliedConnPath(dataDir), m.conn)
	writeProfileAtFile(appliedAtPath(dataDir), m.at)
}

// writeProfileAtFile keeps a profile's time next to the file it belongs to;
// 0 (unknown) removes it.
func writeProfileAtFile(path string, at int64) {
	value := ""
	if at > 0 {
		value = strconv.FormatInt(at, 10)
	}
	writeKeptFile(path, value)
}

// readProfileAtFile returns a kept profile's time; 0 when absent or not one.
func readProfileAtFile(path string) int64 {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > profileAtMaxBytes {
		return 0
	}
	at, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || at <= 0 {
		return 0
	}
	return at
}

// ---------------------------------------------------------------------------
// Singleflight dedup for subscription fetches.
//
// Background and explicit refreshes share one inflight map so:
//   1. Two concurrent background ticks for the same profile collapse to one fetch.
//   2. An explicit "Refresh subscription" click during a background fetch
//      attaches to the in-flight call and returns the same result — no double
//      write to the cache file, no double-billed origin request.
// ---------------------------------------------------------------------------

type subscriptionFetchInFlight struct {
	done chan struct{}
	err  error
}

var inflightSubscriptionFetch sync.Map // dataDir -> *subscriptionFetchInFlight

// runSubscriptionFetchOnce ensures only one fetch is in flight per dataDir.
// All callers — background ticks and explicit refresh clicks alike — share
// the same outcome. If a fetch is already running, this call blocks (subject
// to its own ctx) until that fetch completes and then returns its error.
func runSubscriptionFetchOnce(ctx context.Context, dataDir, subURL, ageKey string) error {
	if strings.TrimSpace(dataDir) == "" || strings.TrimSpace(subURL) == "" {
		return nil
	}
	candidate := &subscriptionFetchInFlight{done: make(chan struct{})}
	actual, loaded := inflightSubscriptionFetch.LoadOrStore(dataDir, candidate)
	if loaded {
		// Another goroutine is already fetching for this profile — wait.
		existing := actual.(*subscriptionFetchInFlight)
		select {
		case <-existing.done:
			return existing.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	defer func() {
		close(candidate.done)
		inflightSubscriptionFetch.Delete(dataDir)
	}()
	candidate.err = refreshSubscriptionBodyCache(ctx, dataDir, subURL, ageKey)
	return candidate.err
}

// kickBackgroundSubscriptionRefresh starts a fire-and-forget fetch using the
// shared singleflight gate. Errors are logged through the pipeline trace
// (previously they were swallowed via `_ = refresh(...)` which made stale-
// cache regressions invisible).
func kickBackgroundSubscriptionRefresh(dataDir, subURL, ageKey string) {
	if strings.TrimSpace(dataDir) == "" || strings.TrimSpace(subURL) == "" {
		return
	}
	go func() {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
		defer cancel()
		err := runSubscriptionFetchOnce(ctx, dataDir, subURL, ageKey)
		// Report the outcome on the profile (profile_update_status.go):
		// transient network failures are dropped there, a deterministic one
		// badges the profile, success clears a stale badge.
		recordPipelineBodyFetch(dataDir, err)
		fields := map[string]any{"dataDir": dataDir}
		if err != nil {
			fields["error"] = err.Error()
			traceEvent("pipeline.subscription.refresh_bg", "fail", time.Since(start), fields)
			return
		}
		traceEvent("pipeline.subscription.refresh_bg", "ok", time.Since(start), fields)
	}()
}

// ---------------------------------------------------------------------------
// Full-profile body → runtime config.yaml.
// ---------------------------------------------------------------------------

// tryWriteMergedFullProfile generates the runtime config.yaml from the active
// subscription body. The body source follows a cache-first policy:
//
//  1. If the dataDir already has a cached subscription body
//     (`subscription.cache.yaml` — written on first-ever Connect, by every
//     explicit "Refresh subscription", and by the background auto-update
//     loop), it is used as the source and Connect returns IMMEDIATELY
//     without any network I/O. A background refresh is kicked off for the
//     next Connect so subscription changes still propagate, just not on
//     the critical path.
//
//  2. If no cache exists (first-ever Connect, cache wiped by Clear cache,
//     brand-new profile), we do a synchronous fetch with a 55 s budget and
//     write the body to the cache. Subsequent connects fall into step 1.
//
//  3. If step 2's fetch fails the caller should fall back to the bare
//     `sub1 + Manual` profile.
//
// The returned pipelineOutcome explicitly tells the caller which branch was
// taken — replaces the prior `(bool, error)` return that conflated "not a
// full profile" with "fetch failed" with "merge template malformed".
// tryWriteMergedFullProfile builds the merged full profile with no script.
func tryWriteMergedFullProfile(
	dataDir, subURL, ageKey, extendTemplate, proxyTemplate, rulesTemplate string,
	ctrlPort, mixedPort int,
	secret, traffic string,
	withExternalController bool,
	enableTun bool,
) (pipelineOutcome, error) {
	return tryWriteMergedFullProfileWithScript(dataDir, subURL, ageKey, extendTemplate, proxyTemplate, rulesTemplate, "", ctrlPort, mixedPort, secret, traffic, withExternalController, enableTun, nil)
}

// tryWriteMergedFullProfileWithScript is the same build with the profile's
// JavaScript override threaded through to the pipeline.
func tryWriteMergedFullProfileWithScript(
	dataDir, subURL, ageKey, extendTemplate, proxyTemplate, rulesTemplate, script string,
	ctrlPort, mixedPort int,
	secret, traffic string,
	withExternalController bool,
	enableTun bool,
	scriptOut *scriptResult,
) (pipelineOutcome, error) {
	overallStart := time.Now()
	traceFields := map[string]any{
		"dataDir":   dataDir,
		"traffic":   traffic,
		"enableTun": enableTun,
	}

	var body []byte
	// The version and the profile's time are read on both sides of the body.
	meta := readSubscriptionBodyMeta(dataDir)
	cached := readSubscriptionBodyCache(dataDir)
	meta = meta.keptBy(readSubscriptionBodyMeta(dataDir))
	cacheHit := len(bytes.TrimSpace(cached)) > 0
	if cacheHit {
		body = cached
		traceEvent("pipeline.subscription.cache_hit", "ok", 0, traceFields)
		// Fresh-enough body is on disk; defer the network hit. Next Connect
		// will pick up whatever the origin ships, but THIS Connect does
		// not wait for it.
		kickBackgroundSubscriptionRefresh(dataDir, subURL, ageKey)
	} else {
		// First-ever Connect for this profile (or cache was wiped). We HAVE
		// to block on the network because there's no prior body to serve.
		fetchStart := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
		defer cancel()
		b, hdr, err := fetchSubscriptionBody(ctx, subURL, ageKey)
		fetchDur := time.Since(fetchStart)
		if err == nil {
			persistBrandManifestFromHeaders(dataDir, subURL, hdr)
			// The operator's Desync policy (desync_provider.go). A change
			// that turns Desync on or off regenerates the config once more.
			recordDesyncProviderHeaders(dataDir, subURL, hdr)
		}
		if err == nil && len(bytes.TrimSpace(b)) == 0 {
			err = errEmptySubscriptionBody
		}
		if err != nil {
			recordPipelineBodyFetch(dataDir, err)
			f := map[string]any{"dataDir": dataDir, "error": err.Error()}
			traceEvent("pipeline.subscription.fetch", "fail", fetchDur, f)
			if isReadLimitError(err) {
				return pipelineBodyTooLarge, err
			}
			return pipelineCacheMissNoNet, nil
		}
		traceEvent("pipeline.subscription.fetch", "ok", fetchDur, map[string]any{
			"dataDir":    dataDir,
			"body_bytes": len(b),
		})
		body = b
		meta = subscriptionBodyMetaOf(hdr, fetchStart)
		writeSubscriptionBodyCache(dataDir, body)
		writeSubscriptionBodyMeta(dataDir, meta)
		recordPipelineBodyFetch(dataDir, nil)
	}

	parseStart := time.Now()
	doc, err := parseClashDocToMap(body)
	if err != nil || doc == nil {
		f := map[string]any{"dataDir": dataDir}
		if err != nil {
			f["error"] = err.Error()
		}
		traceEvent("pipeline.subscription.parse", "fail", time.Since(parseStart), f)
		return pipelineParseFail, nil
	}
	if !subscriptionDocIsFullProfile(doc) {
		traceEvent("pipeline.subscription.parse", "skip", time.Since(parseStart), map[string]any{
			"dataDir": dataDir,
			"reason":  "not_full_profile",
		})
		return pipelineNotFullProfile, nil
	}
	traceEvent("pipeline.subscription.parse", "ok", time.Since(parseStart), traceFields)

	mergeStart := time.Now()
	if err := applyProfileMergeTemplate(doc, extendTemplate); err != nil {
		traceEvent("pipeline.subscription.merge", "fail", time.Since(mergeStart), map[string]any{
			"dataDir": dataDir,
			"stage":   "extend",
			"error":   err.Error(),
		})
		return pipelineTemplateFail, err
	}
	if err := applyProfileMergeTemplate(doc, proxyTemplate); err != nil {
		traceEvent("pipeline.subscription.merge", "fail", time.Since(mergeStart), map[string]any{
			"dataDir": dataDir,
			"stage":   "proxy",
			"error":   err.Error(),
		})
		return pipelineTemplateFail, err
	}
	if err := applyProfileMergeTemplate(doc, rulesTemplate); err != nil {
		traceEvent("pipeline.subscription.merge", "fail", time.Since(mergeStart), map[string]any{
			"dataDir": dataDir,
			"stage":   "rules",
			"error":   err.Error(),
		})
		return pipelineTemplateFail, err
	}
	traceEvent("pipeline.subscription.merge", "ok", time.Since(mergeStart), traceFields)

	finalizeStart := time.Now()
	if err := finalizeRuntimeConfigPipelineWithScript(
		doc,
		dataDir,
		mixedPort,
		ctrlPort,
		secret,
		traffic,
		withExternalController,
		enableTun,
		script,
		scriptOut,
	); err != nil {
		traceEvent("pipeline.subscription.finalize", "fail", time.Since(finalizeStart), map[string]any{
			"dataDir": dataDir,
			"error":   err.Error(),
		})
		return pipelineValidateFail, err
	}
	traceEvent("pipeline.subscription.finalize", "ok", time.Since(finalizeStart), traceFields)

	out, err := marshalRuntimeYAML(doc)
	if err != nil {
		traceEvent("pipeline.subscription.write", "fail", 0, map[string]any{
			"dataDir": dataDir,
			"error":   err.Error(),
			"stage":   "marshal",
		})
		return pipelineWriteFail, err
	}
	cfgPath := filepath.Join(dataDir, "config.yaml")
	if err := atomicWriteFile(cfgPath, out, 0o644); err != nil {
		traceEvent("pipeline.subscription.write", "fail", 0, map[string]any{
			"dataDir": dataDir,
			"error":   err.Error(),
			"stage":   "writeFile",
		})
		return pipelineWriteFail, err
	}
	writeAppliedMeta(dataDir, meta)
	traceEvent("pipeline.subscription.write", "ok", time.Since(overallStart), map[string]any{
		"dataDir":   dataDir,
		"cache_hit": cacheHit,
		"yaml_size": len(out),
	})
	return pipelineOK, nil
}
