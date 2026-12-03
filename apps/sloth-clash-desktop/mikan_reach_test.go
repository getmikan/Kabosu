package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

// reachCall is one POST app/reach the fake took.
type reachCall = mikanWatchCall[mikanapi.ReachReport, *mikanapi.ReachAnswer]

// reachTestWrite caches body as the subscription's and writes config as the
// running config, both dated at, the config built from a profile that came at
// profileAt (config.at): what the core runs since then.
func reachTestWrite(t *testing.T, dir, body, config string, at time.Time, profileAt int64) {
	t.Helper()
	mikanWatchWriteBody(t, dir, body)
	if err := os.WriteFile(reachRunningConfigPath(dir), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	writeProfileAtFile(appliedAtPath(dir), profileAt)
	for _, path := range []string{subscriptionBodyCachePath(dir), reachRunningConfigPath(dir)} {
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

// reachTestCollector is a collector of the body, its index read, made the
// reach task's of a for the profile, as the supervisor does. The core runs
// the config built from that very body since start, the body's profile
// fetched then.
func reachTestCollector(t *testing.T, a *App, p Profile, dir, body string, start time.Time) *reachCollector {
	t.Helper()
	reachTestWrite(t, dir, body, body, start, start.Unix())
	return reachTestFollow(t, a, p, dir, start)
}

// reachTestFollow is a collector of the files in dir as they are, its index
// read, made the reach task's of a for the profile.
func reachTestFollow(t *testing.T, a *App, p Profile, dir string, start time.Time) *reachCollector {
	t.Helper()
	c := newReachCollector(dir, start)
	if err := c.refreshIndex(); err != nil {
		t.Fatal(err)
	}
	a.mikanWatch.mu.Lock()
	a.mikanWatch.key, a.mikanWatch.collector = mikanKey(p), c
	a.mikanWatch.mu.Unlock()
	return c
}

// reachTestPending is what waits, by server.
func reachTestPending(c *reachCollector) map[string]reachNote {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]reachNote, len(c.pending))
	for k, v := range c.pending {
		out[k] = v
	}
	return out
}

// reachTestRun starts the reach task of p on a fake panel and the fake clock;
// it is stopped and waited for when the test ends. done is closed once it ended
// by itself.
func reachTestRun(t *testing.T, a *App, p Profile, c *reachCollector, fake *mikanWatchFake) chan struct{} {
	t.Helper()
	mikanWatchUseFake(t, fake)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.runReachSender(ctx, mikanKey(p), p, c)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return done
}

func reachTestGap(a, b *reachCall) time.Duration { return b.at.Sub(a.at) }

func reachTestNames(r mikanapi.ReachReport) string {
	names := make([]string, len(r.Results))
	for i, x := range r.Results {
		names[i] = x.Proxy
	}
	return strings.Join(names, ", ")
}

func TestReachDelayNote(t *testing.T) {
	cases := []struct {
		ms, status int
		want       mikanapi.Outcome
		ok         bool
	}{
		{143, 200, mikanapi.OK, true},
		{0, 504, mikanapi.Timeout, true},
		{0, 503, mikanapi.Other, true},
		{0, 200, mikanapi.Other, true},
		{-1, 200, mikanapi.Other, true},
		{0, 400, "", false},
		{0, 404, "", false},
		{0, 500, "", false},
	}
	for _, tc := range cases {
		n, ok := reachDelayNote(tc.ms, tc.status)
		if ok != tc.ok || n.Result != tc.want {
			t.Fatalf("delay %d, status %d: %+v %v", tc.ms, tc.status, n, ok)
		}
		if n.Result != mikanapi.OK && n.Ms != 0 {
			t.Fatalf("a failure kept ms: %+v", n)
		}
	}
}

func TestReachHooksKeepOnlyServersOfTheBody(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-hooks")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock

	// Without the reach task nothing is kept, and nothing breaks.
	a.reachNoteDelay("NL Reality", 120, 200)
	a.reachNoteGroupDelay(map[string]int{"NL Reality": 120})

	c := reachTestCollector(t, a, p, dir, mikanWatchBody, clock.Now())
	a.reachNoteDelay("NL Reality", 120, 200)
	a.reachNoteDelay("My own proxy", 50, 200) // the user's: not in the body
	a.reachNoteDelay("Main", 70, 200)         // a group
	a.reachNoteDelay("DIRECT", 1, 200)
	a.reachNoteDelay("DE SS", 0, 504)
	a.reachNoteDelay("HY2", 0, 400) // says nothing of the server
	a.reachNoteGroupDelay(map[string]int{"NL Trojan": 80, "HY2": 0, "Main": 75, "Somewhere else": 30})
	got := reachTestPending(c)
	if len(got) != 3 {
		t.Fatalf("kept: %+v", got)
	}
	if n := got["NL Reality"]; n.Result != mikanapi.OK || n.Ms != 120 || !n.At.Equal(clock.Now()) {
		t.Fatalf("NL Reality: %+v", n)
	}
	if n := got["DE SS"]; n.Result != mikanapi.Timeout || n.Ms != 0 {
		t.Fatalf("DE SS: %+v", n)
	}
	if n := got["NL Trojan"]; n.Result != mikanapi.OK || n.Ms != 80 {
		t.Fatalf("NL Trojan: %+v", n)
	}
	select {
	case <-c.wake:
	default:
		t.Fatal("a kept result did not wake the task")
	}

	// The latest result of a server wins.
	clock.advance(time.Second)
	a.reachNoteDelay("NL Reality", 0, 503)
	if n := reachTestPending(c)["NL Reality"]; n.Result != mikanapi.Other {
		t.Fatalf("NL Reality after a failure: %+v", n)
	}
}

// reachTestResults is a batch's results by server.
func reachTestResults(b reachBatch) map[string]mikanapi.ReachResult {
	out := make(map[string]mikanapi.ReachResult, len(b))
	for _, r := range b.results() {
		out[r.Proxy] = r
	}
	return out
}

func TestReachResultsGoWithTheServerTheCoreTested(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-tested")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	t0 := clock.Now()
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, t0.Add(-time.Minute))
	a.reachNoteDelay("NL Reality", 0, http.StatusGatewayTimeout) // the core dialed port 443
	a.reachNoteDelay("DE SS", 0, http.StatusGatewayTimeout)
	// What a report would carry now: the sender reads the files again first.
	sent := func() map[string]mikanapi.ReachResult {
		t.Helper()
		if err := c.refreshIndex(); err != nil {
			t.Fatal(err)
		}
		return reachTestResults(c.batch(clock.Now(), nil))
	}

	// A refresh caches a body that moved NL Reality to 8443 while the core
	// still runs 443: its result names neither until the two agree.
	moved := strings.Replace(mikanWatchBody, "port: 443, uuid", "port: 8443, uuid", 1)
	if moved == mikanWatchBody {
		t.Fatal("the test body did not change")
	}
	mikanWatchWriteBody(t, dir, moved)
	a.reachNoteDelay("NL Reality", 0, http.StatusGatewayTimeout)
	clock.advance(time.Minute)
	got := sent()
	if _, ok := got["NL Reality"]; ok || len(got) != 1 || got["DE SS"].Port != 8388 {
		t.Fatalf("the cached body ahead of the running config: %+v", got)
	}

	// Tested on 443, then both the body and the config move to 8443 before
	// the report: the result of 443 never goes as one of 8443, even with the
	// profile's time the same (two fetches within a second).
	profileAt := t0.Add(-time.Minute).Unix()
	reachTestWrite(t, dir, mikanWatchBody, mikanWatchBody, t0, profileAt)
	a.reachNoteDelay("NL Reality", 0, http.StatusGatewayTimeout)
	reachTestWrite(t, dir, moved, moved, clock.Now(), profileAt)
	if got = sent(); len(got) != 1 || got["DE SS"].Port != 8388 {
		t.Fatalf("a result of port 443 went as 8443's: %+v", got)
	}
	// A test of the server the core runs now goes.
	a.reachNoteDelay("NL Reality", 90, http.StatusOK)
	got = sent()
	want := mikanapi.ReachResult{Proxy: "NL Reality", Server: "nl.example.test", Port: 8443, SNI: "www.example.com", Result: mikanapi.OK, Ms: 90}
	if got["NL Reality"] != want {
		t.Fatalf("a test of the config the core runs: %+v", got)
	}
}

// A result goes only in a report of the profile it was checked against: a
// build of a profile fetched later drops it, though its server is the same.
// With the newer time the panel would take a server it changed in between
// (other keys at the same address) as failing the new way.
func TestReachResultsGoWithTheirProfile(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-profile-at")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	t0 := clock.Now()
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, t0)
	report := func() mikanapi.ReachReport {
		t.Helper()
		if err := c.refreshIndex(); err != nil {
			t.Fatal(err)
		}
		return c.batch(clock.Now(), nil).report()
	}

	a.reachNoteDelay("NL Reality", 0, http.StatusGatewayTimeout)
	a.reachNoteDelay("DE SS", 40, http.StatusOK)
	if r := report(); r.ProfileAt != t0.Unix() || reachTestNames(r) != "DE SS, NL Reality" {
		t.Fatalf("a report of the profile the core runs: %d %s", r.ProfileAt, reachTestNames(r))
	}

	// The subscription is fetched again and the config built of it: what was
	// checked against the profile of t0 goes neither with its time nor at all.
	clock.advance(time.Minute)
	later := clock.Now()
	reachTestWrite(t, dir, mikanWatchBody, mikanWatchBody, later, later.Unix())
	a.reachNoteDelay("HY2", 30, http.StatusOK)
	history := map[string]reachNote{"NL Trojan": {Result: mikanapi.OK, Ms: 80, At: later}}
	if err := c.refreshIndex(); err != nil {
		t.Fatal(err)
	}
	b := c.batch(later, history)
	r := b.report()
	if r.ProfileAt != later.Unix() || reachTestNames(r) != "HY2, NL Trojan" {
		t.Fatalf("after a build of a newer profile: %d %s", r.ProfileAt, reachTestNames(r))
	}
	if _, waiting := reachTestPending(c)["NL Reality"]; waiting {
		t.Fatal("a result of the older profile still waits")
	}

	// A config whose profile has no known time (built by hand, or by an older
	// Kabosu) keeps and sends nothing; what waited goes.
	writeProfileAtFile(appliedAtPath(dir), 0)
	a.reachNoteDelay("DE SS", 10, http.StatusOK)
	a.reachNoteDelay("NL Reality", 20, http.StatusOK)
	if b := c.batch(clock.Now(), history); len(b) != 0 {
		t.Fatalf("a report without the profile's time: %+v", b)
	}
	if _, waiting := c.dueAt(time.Time{}); waiting {
		t.Fatal("results wait for a profile without a time")
	}
}

// The profile's time is written after the config: a read in between takes the
// config with the time before, and the next read, the time's stamp moved, the
// new one.
func TestReachIndexReadsTheProfileTimeAgain(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-profile-at-read")
	a := mikanWatchApp(p)
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, t0)
	if got := c.indexNow().profileAt; got != t0.Unix() {
		t.Fatalf("profile time %d, want %d", got, t0.Unix())
	}
	writeProfileAtFile(appliedAtPath(dir), t0.Unix()+60)
	if err := c.refreshIndex(); err != nil {
		t.Fatal(err)
	}
	if got := c.indexNow().profileAt; got != t0.Unix()+60 {
		t.Fatalf("after the time was written: %d", got)
	}
}

func TestReachBatchNewestFirstWithinTheLimits(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-batch")
	a := mikanWatchApp(p)
	var body strings.Builder
	body.WriteString("proxies:\n")
	long := strings.Repeat("n", reachMaxName-4)
	for i := range 300 {
		fmt.Fprintf(&body, "  - {name: \"%s%04d\", type: trojan, server: s%d.example.test, port: 443, password: x, sni: s%d.example.com}\n", long, i, i, i)
	}
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := reachTestCollector(t, a, p, dir, body.String(), t0)
	notes := map[string]reachNote{}
	for i := range 300 {
		notes[fmt.Sprintf("%s%04d", long, i)] = reachNote{Result: mikanapi.OK, Ms: 100, At: t0.Add(time.Duration(i) * time.Second)}
	}
	now := t0.Add(10 * time.Minute)
	c.add(now, notes)
	if n := len(reachTestPending(c)); n != mikanapi.MaxReachResults {
		t.Fatalf("%d results kept, not the newest %d", n, mikanapi.MaxReachResults)
	}
	b := c.batch(now, nil)
	report, err := json.Marshal(mikanapi.ReachReport{Network: reachNetwork(), Results: b.results()})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || len(b) >= mikanapi.MaxReachResults || len(report) > reachMaxBody {
		t.Fatalf("a batch of %d results, %d bytes", len(b), len(report))
	}
	for i := 1; i < len(b); i++ {
		if !b[i-1].note.At.After(b[i].note.At) {
			t.Fatal("the batch is not newest first")
		}
	}
	if b[0].name != fmt.Sprintf("%s%04d", long, 299) {
		t.Fatalf("the newest result is not first: %s", b[0].name)
	}
	c.settle(b, now)
	if left := len(reachTestPending(c)); left != mikanapi.MaxReachResults-len(b) {
		t.Fatalf("after the report %d wait, want %d", left, mikanapi.MaxReachResults-len(b))
	}
}

func TestReachBatchCapsTheCount(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-count")
	a := mikanWatchApp(p)
	var body strings.Builder
	body.WriteString("proxies:\n")
	for i := range 300 {
		fmt.Fprintf(&body, "  - {name: \"n%03d\", type: ss, server: s.example.test, port: %d, cipher: aes-128-gcm, password: x}\n", i, 1000+i)
	}
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := reachTestCollector(t, a, p, dir, body.String(), t0)
	notes := map[string]reachNote{}
	for i := range 300 {
		notes[fmt.Sprintf("n%03d", i)] = reachNote{Result: mikanapi.Refused, At: t0.Add(time.Duration(i) * time.Second)}
	}
	c.add(t0.Add(5*time.Minute), notes)
	if b := c.batch(t0.Add(5*time.Minute), nil); len(b) != mikanapi.MaxReachResults {
		t.Fatalf("a batch of %d short results", len(b))
	}
}

func TestReachBatchMergesTheCoreHistory(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-history")
	a := mikanWatchApp(p)
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, t0)
	c.add(t0.Add(5*time.Second), map[string]reachNote{
		"NL Reality": {Result: mikanapi.OK, Ms: 90, At: t0.Add(5 * time.Second)},
		"NL Trojan":  {Result: mikanapi.Timeout, At: t0.Add(6 * time.Second)},
	})
	history := map[string]reachNote{
		"NL Reality":   {Result: mikanapi.Other, At: t0.Add(7 * time.Second)},      // newer: wins
		"NL Trojan":    {Result: mikanapi.OK, Ms: 50, At: t0.Add(6 * time.Second)}, // a tie: the noted one wins
		"DE SS":        {Result: mikanapi.OK, Ms: 40, At: t0.Add(-time.Second)},    // before the start
		"HY2":          {Result: mikanapi.OK, Ms: 30, At: t0.Add(2 * time.Second)},
		"My own proxy": {Result: mikanapi.OK, Ms: 20, At: t0.Add(3 * time.Second)},
	}
	now := t0.Add(20 * time.Second)
	b := c.batch(now, history)
	got := map[string]reachSent{}
	for _, s := range b {
		got[s.name] = s
	}
	if len(got) != 3 || got["NL Reality"].note.Result != mikanapi.Other || got["NL Trojan"].note.Result != mikanapi.Timeout || got["HY2"].note.Ms != 30 {
		t.Fatalf("merged: %+v", b)
	}
	c.settle(b, now)
	if b := c.batch(now.Add(time.Minute), history); len(b) != 0 {
		t.Fatalf("history read by the last report was sent again: %+v", b)
	}
	old := map[string]reachNote{"HY2": {Result: mikanapi.OK, Ms: 30, At: now.Add(time.Second)}}
	if b := c.batch(now.Add(time.Second+reachMaxAge+time.Second), old); len(b) != 0 {
		t.Fatal("a record older than reachMaxAge was sent")
	}
}

func TestReachSenderPacesItsReports(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-pace")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	a.mikanWatch.apply = func(string) error {
		t.Error("applied without a stale answer")
		return nil
	}
	fake := newMikanWatchFake(clock)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, clock.Now())
	reachTestRun(t, a, p, c, fake)

	// Both at once: the task sends as soon as the fake clock lets it.
	t0 := clock.Now()
	c.add(t0, map[string]reachNote{
		"NL Reality": {Result: mikanapi.OK, Ms: 143, At: t0},
		"DE SS":      {Result: mikanapi.Timeout, At: t0},
	})
	r1 := mikanWatchNext(t, fake.reach)
	if r1.at.Sub(t0) != reachFirstDelay {
		t.Fatalf("the first report went %v after its first result", r1.at.Sub(t0))
	}
	if r1.q.ProfileAt != t0.Unix() {
		t.Fatalf("profile_at %d, want the running config's profile, %d", r1.q.ProfileAt, t0.Unix())
	}
	if r1.q.Network != nil {
		t.Fatal("a desktop report named a network")
	}
	raw, _ := json.Marshal(r1.q)
	if strings.Contains(string(raw), "network") {
		t.Fatalf("the report's JSON holds a network: %s", raw)
	}
	want := map[string]mikanapi.ReachResult{
		"NL Reality": {Proxy: "NL Reality", Server: "nl.example.test", Port: 443, SNI: "www.example.com", Result: mikanapi.OK, Ms: 143},
		"DE SS":      {Proxy: "DE SS", Server: "de.example.test", Port: 8388, Result: mikanapi.Timeout},
	}
	if len(r1.q.Results) != len(want) {
		t.Fatalf("results: %+v", r1.q.Results)
	}
	for _, r := range r1.q.Results {
		if r != want[r.Proxy] {
			t.Fatalf("result %+v, want %+v", r, want[r.Proxy])
		}
	}
	r1.reply(&mikanapi.ReachAnswer{Accepted: 2, Counted: true, Next: 900}, nil)

	a.reachNoteDelay("NL Trojan", 80, 200)
	r2 := mikanWatchNext(t, fake.reach)
	if gap := reachTestGap(r1, r2); gap != 900*time.Second {
		t.Fatalf("the next report went %v after an answer asking for 900 s", gap)
	}
	if reachTestNames(r2.q) != "NL Trojan" {
		t.Fatalf("sent again: %s", reachTestNames(r2.q))
	}
	r2.reply(&mikanapi.ReachAnswer{Next: 5}, nil)

	a.reachNoteDelay("HY2", 30, 200)
	r3 := mikanWatchNext(t, fake.reach)
	if gap := reachTestGap(r2, r3); gap != reachMinNext {
		t.Fatalf("next 5: the next report went after %v", gap)
	}
	r3.reply(&mikanapi.ReachAnswer{}, nil)
}

func TestReachSenderAppliesStaleProfiles(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-stale")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	var applies atomic.Int32
	a.mikanWatch.apply = func(id string) error {
		if id != p.ID {
			t.Errorf("applied profile %q", id)
		}
		applies.Add(1)
		return nil
	}
	fake := newMikanWatchFake(clock)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, clock.Now())
	reachTestRun(t, a, p, c, fake)

	answers := []struct {
		stale   int
		applies int32
	}{
		{2, 1}, // stale: fetched again
		{1, 1}, // a minute later: not yet again
		{0, 1},
	}
	for i, ans := range answers {
		a.reachNoteDelay("NL Reality", 100+i, 200)
		r := mikanWatchNext(t, fake.reach)
		r.reply(&mikanapi.ReachAnswer{Accepted: 1, Stale: ans.stale, Next: 60}, nil)
		a.reachNoteDelay("NL Trojan", 100+i, 200)
		r = mikanWatchNext(t, fake.reach)
		if got := applies.Load(); got != ans.applies {
			t.Fatalf("answer %d: %d applies", i+1, got)
		}
		r.reply(&mikanapi.ReachAnswer{Accepted: 1, Next: 60}, nil)
	}
	clock.advance(mikanStaleApplyGap)
	a.reachNoteDelay("HY2", 10, 200)
	r := mikanWatchNext(t, fake.reach)
	r.reply(&mikanapi.ReachAnswer{Stale: 1, Next: 60}, nil)
	a.reachNoteDelay("HY2", 11, 200)
	r = mikanWatchNext(t, fake.reach)
	if applies.Load() != 2 {
		t.Fatal("ten minutes after a stale apply another stale answer did not apply")
	}
	r.reply(&mikanapi.ReachAnswer{}, nil)
}

func TestReachSenderFailures(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-reachfail")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	fake := newMikanWatchFake(clock)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, clock.Now())
	done := reachTestRun(t, a, p, c, fake)
	within := func(gap, want time.Duration) bool {
		return gap >= time.Duration(float64(want)*0.8) && gap <= time.Duration(float64(want)*1.2)
	}

	a.reachNoteDelay("NL Reality", 100, 200)
	r := mikanWatchNext(t, fake.reach)
	r.reply(nil, &mikanapi.Error{Status: 429, Code: mikanapi.CodeTooManyRequests, RetryAfter: 300 * time.Second})
	next := mikanWatchNext(t, fake.reach) // what waits stays
	if gap := reachTestGap(r, next); gap != 300*time.Second || reachTestNames(next.q) != "NL Reality" {
		t.Fatalf("after a 429: %v later, %s", gap, reachTestNames(next.q))
	}
	next.reply(nil, &mikanapi.Error{Status: 429})
	r = mikanWatchNext(t, fake.reach)
	if gap := reachTestGap(next, r); gap != reachMinNext {
		t.Fatalf("a 429 without Retry-After waited %v", gap)
	}

	// A mikan-sub edge with its slots for reports full: the same report again
	// once Retry-After passed. It is no failure: the backoff below starts anew.
	r.reply(nil, &mikanapi.Error{Status: 503, RetryAfter: 120 * time.Second})
	next = mikanWatchNext(t, fake.reach)
	if gap := reachTestGap(r, next); gap != 120*time.Second || reachTestNames(next.q) != "NL Reality" {
		t.Fatalf("after a 503 with Retry-After: %v later, %s", gap, reachTestNames(next.q))
	}

	// A batch the panel will not take (its profile_at past the panel's clock):
	// it goes, and the next report waits as after a failure.
	next.reply(nil, &mikanapi.Error{Status: 400, Code: mikanapi.CodeBadRequest})
	mikanWatchEventually(t, "a batch the panel refused as bad is dropped", func() bool {
		_, waiting := c.dueAt(time.Time{})
		return !waiting
	})
	unreachable := fmt.Errorf("mikan panel: reach: %w: %w", mikanapi.ErrUnreachable, errors.New("i/o timeout"))
	a.reachNoteDelay("NL Trojan", 100, 200)
	r = mikanWatchNext(t, fake.reach)
	if gap := reachTestGap(next, r); !within(gap, reachBackoff) || reachTestNames(r.q) != "NL Trojan" {
		t.Fatalf("after a 400: again after %v with %s", gap, reachTestNames(r.q))
	}
	for i, answer := range []error{unreachable, unreachable, &mikanapi.Error{Status: 503}} {
		want := reachBackoff << (i + 1)
		r.reply(nil, answer)
		next := mikanWatchNext(t, fake.reach)
		if gap := reachTestGap(r, next); !within(gap, want) || reachTestNames(next.q) != "NL Trojan" {
			t.Fatalf("failure %d (%v): again after %v with %s", i+2, answer, gap, reachTestNames(next.q))
		}
		r = next
	}

	// No reports here: none until mikanOffFor passed and the subscription was
	// fetched again.
	body := mikanBodyStampOf(dir)
	r.reply(nil, &mikanapi.Error{Status: 404})
	select {
	case <-done:
	case <-time.After(mikanWatchWait):
		t.Fatal("a 404 did not end the reports")
	}
	if _, ok := c.dueAt(time.Time{}); ok {
		t.Fatal("a 404 kept what waits")
	}
	clock.advance(time.Second)
	mikanWatchWriteBody(t, dir, mikanWatchBody) // a fetch since the 404
	fetched := mikanBodyStampOf(dir)
	if fetched == body {
		t.Fatal("the fetch left the body's stamp")
	}
	w, key, now := &a.mikanWatch, mikanKey(p), clock.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, tc := range []struct {
		what string
		at   time.Time
		body mikanFileStamp
		off  bool
	}{
		{"within six hours", now.Add(mikanOffFor - 2*time.Second), body, true},
		{"within six hours, fetched since", now.Add(mikanOffFor - 2*time.Second), fetched, true},
		{"six hours later, not fetched since", now.Add(mikanOffFor + time.Hour), body, true},
		{"six hours later, fetched since", now.Add(mikanOffFor), fetched, false},
	} {
		if got := w.offLocked(mikanFeatureReach, key, tc.at, tc.body); got != tc.off {
			t.Errorf("%s: off %v, want %v", tc.what, got, tc.off)
		}
	}
}

func TestReachSenderReadsTheCoreHistory(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-corehist")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	t0 := clock.Now()
	var reads atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxies" {
			http.NotFound(w, r)
			return
		}
		reads.Add(1)
		record := func(at time.Duration, delay int) string {
			return fmt.Sprintf(`{"time":%q,"delay":%d}`, t0.Add(at).Format(time.RFC3339Nano), delay)
		}
		_, _ = fmt.Fprintf(w, `{"proxies":{
			"NL Reality":{"type":"Vless","history":[%s,%s]},
			"DE SS":{"type":"Shadowsocks","history":[%s]},
			"NL Trojan":{"type":"Trojan","history":[%s]},
			"My own proxy":{"type":"Socks5","history":[%s]},
			"Main":{"type":"Selector","all":["NL Reality"],"history":[%s]}}}`,
			record(time.Second, 0), record(2*time.Second, 120), record(3*time.Second, 0),
			record(-time.Minute, 90), record(time.Second, 15), record(time.Second, 15))
	}))
	t.Cleanup(core.Close)
	a.mu.Lock()
	a.coreListen = strings.TrimPrefix(core.URL, "http://")
	a.state.Core.Running = true
	a.mu.Unlock()
	fake := newMikanWatchFake(clock)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, t0)
	reachTestRun(t, a, p, c, fake)

	clock.advance(5 * time.Second)
	a.reachNoteDelay("HY2", 30, 200)
	r := mikanWatchNext(t, fake.reach)
	if reads.Load() != 1 {
		t.Fatalf("the core's history was read %d times for one report", reads.Load())
	}
	if got := reachTestNames(r.q); got != "HY2, DE SS, NL Reality" {
		t.Fatalf("a report with the core's history: %s", got)
	}
	for _, x := range r.q.Results {
		switch x.Proxy {
		case "DE SS":
			if x.Result != mikanapi.Other || x.Ms != 0 {
				t.Fatalf("a failed check in the history: %+v", x)
			}
		case "NL Reality":
			if x.Result != mikanapi.OK || x.Ms != 120 {
				t.Fatalf("the newest record of a server: %+v", x)
			}
		}
	}
	r.reply(&mikanapi.ReachAnswer{Accepted: 3, Next: 60}, nil)
	a.reachNoteDelay("HY2", 31, 200)
	r = mikanWatchNext(t, fake.reach)
	if got := reachTestNames(r.q); got != "HY2" {
		t.Fatalf("history a report already read was sent again: %s", got)
	}
	r.reply(&mikanapi.ReachAnswer{}, nil)
}

func TestReachCoreHistoryIsNotedWhileNothingWaits(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-corehist-idle")
	a := mikanWatchApp(p)
	t0 := newMikanWatchClock().Now()
	var reads atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxies" {
			http.NotFound(w, r)
			return
		}
		reads.Add(1)
		record := func(at time.Duration, delay int) string {
			return fmt.Sprintf(`{"time":%q,"delay":%d}`, t0.Add(at).Format(time.RFC3339Nano), delay)
		}
		_, _ = fmt.Fprintf(w, `{"proxies":{
			"NL Reality":{"type":"Vless","history":[%s]},
			"DE SS":{"type":"Shadowsocks","history":[%s]},
			"NL Trojan":{"type":"Trojan","history":[%s]},
			"My own proxy":{"type":"Socks5","history":[%s]}}}`,
			record(time.Minute, 120), record(time.Minute, 0), record(-time.Minute, 90), record(time.Minute, 15))
	}))
	t.Cleanup(core.Close)
	a.mu.Lock()
	a.coreListen = strings.TrimPrefix(core.URL, "http://")
	a.state.Core.Running = true
	a.mu.Unlock()
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, t0)
	ctx, now := context.Background(), t0.Add(reachHistoryEvery)

	// The core's own checks since the start, of servers of the body only.
	a.reachNoteCoreHistory(ctx, c, now)
	got := reachTestPending(c)
	if len(got) != 2 || got["NL Reality"].Result != mikanapi.OK || got["NL Reality"].Ms != 120 || got["DE SS"].Result != mikanapi.Other {
		t.Fatalf("the core's own checks: %+v", got)
	}
	if _, ok := c.dueAt(time.Time{}); !ok {
		t.Fatal("the core's own checks wait for no report")
	}

	// Something waits: the report that takes it reads the history itself.
	a.reachNoteCoreHistory(ctx, c, now.Add(reachHistoryEvery))
	if reads.Load() != 1 {
		t.Fatalf("the history was read %d times while results waited", reads.Load())
	}

	// Once reported, the same checks are no news.
	c.settle(c.batch(now, nil), now)
	a.reachNoteCoreHistory(ctx, c, now.Add(2*reachHistoryEvery))
	if n := len(reachTestPending(c)); n != 0 || reads.Load() != 2 {
		t.Fatalf("after a report: %d waiting, %d reads", n, reads.Load())
	}
}
