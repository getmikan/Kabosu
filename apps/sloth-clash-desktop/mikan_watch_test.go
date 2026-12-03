package main

import (
	"context"
	"embed"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

// The background work's tests drive time with mikanWatchClock and the panel with
// mikanWatchFake; every task they start is stopped and waited for.

const (
	mikanWatchWait = 5 * time.Second // the longest a test waits for what it expects
	mikanWatchV1   = "1.0123456789abcdef"
	mikanWatchV2   = "2.0123456789abcdef"
	mikanWatchV3   = "3.0123456789abcdef"
	// mikanWatchBody is a subscription body of a mikan panel: what may be
	// reported is these servers and nothing else.
	mikanWatchBody = `proxies:
  - {name: "NL Reality", type: vless, server: nl.example.test, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, servername: www.example.com, network: tcp}
  - {name: "NL Trojan", type: trojan, server: nl.example.test, port: 8443, password: secret, sni: trojan.example.com}
  - {name: "DE SS", type: ss, server: de.example.test, port: 8388, cipher: aes-128-gcm, password: secret}
  - {name: "HY2", type: hysteria2, server: hy.example.test, port: 443, password: secret, sni: hy.example.com}
proxy-groups:
  - {name: Main, type: select, proxies: ["NL Reality", "NL Trojan", "DE SS", "HY2", DIRECT]}
rules:
  - MATCH,Main
`
)

// mikanWatchClock is a clock the tests drive: Sleep moves it on at once.
type mikanWatchClock struct {
	mu  sync.Mutex
	now time.Time
}

func newMikanWatchClock() *mikanWatchClock {
	return &mikanWatchClock{now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
}

func (c *mikanWatchClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *mikanWatchClock) Sleep(ctx context.Context, d time.Duration, _ <-chan struct{}) bool {
	if ctx.Err() != nil {
		return false
	}
	c.advance(d)
	return true
}

func (c *mikanWatchClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d > 0 {
		c.now = c.now.Add(d)
	}
}

// mikanWatchFake is a panel the tests drive: each call of changes and reach
// waits for the test to answer it (mikanWatchNext), so the test sees every
// request as it is made.
type mikanWatchFake struct {
	clock   *mikanWatchClock // nil: the real time
	changes chan *mikanWatchCall[mikanapi.ChangesQuery, *mikanapi.Changes]
	reach   chan *mikanWatchCall[mikanapi.ReachReport, *mikanapi.ReachAnswer]
}

var _ mikanapi.API = (*mikanWatchFake)(nil)

// mikanWatchCall is one request the fake took.
type mikanWatchCall[Q, A any] struct {
	q      Q
	at     time.Time       // the clock when it came
	ctx    context.Context // done once the caller gave up on it
	answer chan mikanWatchAnswer[A]
}

type mikanWatchAnswer[A any] struct {
	a   A
	err error
}

func (c *mikanWatchCall[Q, A]) reply(a A, err error) {
	c.answer <- mikanWatchAnswer[A]{a: a, err: err}
}

func newMikanWatchFake(clock *mikanWatchClock) *mikanWatchFake {
	return &mikanWatchFake{
		clock:   clock,
		changes: make(chan *mikanWatchCall[mikanapi.ChangesQuery, *mikanapi.Changes]),
		reach:   make(chan *mikanWatchCall[mikanapi.ReachReport, *mikanapi.ReachAnswer]),
	}
}

func (f *mikanWatchFake) now() time.Time {
	if f.clock == nil {
		return time.Now()
	}
	return f.clock.Now()
}

func (f *mikanWatchFake) State(context.Context) (*mikanapi.State, error) {
	return nil, errors.New("mikanWatchFake: no state in these tests")
}

func (f *mikanWatchFake) Unbind(context.Context, int64) error {
	return errors.New("mikanWatchFake: no unbind in these tests")
}

func (f *mikanWatchFake) Report(context.Context, mikanapi.Report) (*mikanapi.ReportReceipt, error) {
	return nil, errors.New("mikanWatchFake: no problem reports in these tests")
}

func (f *mikanWatchFake) Changes(ctx context.Context, q mikanapi.ChangesQuery) (*mikanapi.Changes, error) {
	return mikanWatchAsk(ctx, f.changes, f.now(), q)
}

func (f *mikanWatchFake) Reach(ctx context.Context, r mikanapi.ReachReport) (*mikanapi.ReachAnswer, error) {
	return mikanWatchAsk(ctx, f.reach, f.now(), r)
}

func mikanWatchAsk[Q, A any](ctx context.Context, calls chan *mikanWatchCall[Q, A], at time.Time, q Q) (A, error) {
	call := &mikanWatchCall[Q, A]{q: q, at: at, ctx: ctx, answer: make(chan mikanWatchAnswer[A], 1)}
	var zero A
	select {
	case calls <- call:
	case <-ctx.Done():
		return zero, ctx.Err()
	}
	select {
	case ans := <-call.answer:
		return ans.a, ans.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// mikanWatchNext is the next request on calls.
func mikanWatchNext[Q, A any](t *testing.T, calls chan *mikanWatchCall[Q, A]) *mikanWatchCall[Q, A] {
	t.Helper()
	select {
	case c := <-calls:
		return c
	case <-time.After(mikanWatchWait):
		t.Fatal("the panel was not asked")
		return nil
	}
}

// mikanWatchGone waits until the caller gave up on call (its context ended).
func mikanWatchGone[Q, A any](t *testing.T, call *mikanWatchCall[Q, A]) {
	t.Helper()
	select {
	case <-call.ctx.Done():
	case <-time.After(mikanWatchWait):
		t.Fatal("the request in flight was not cancelled")
	}
}

// mikanWatchUseFake makes every panel client the fake.
func mikanWatchUseFake(t *testing.T, f mikanapi.API) {
	prev := newMikanAPI
	newMikanAPI = func(string) (mikanapi.API, error) { return f, nil }
	t.Cleanup(func() { newMikanAPI = prev })
}

// mikanWatchProfile is a profile of a mikan subscription, the last fetch named
// mikanWatchV1, with its runtime dir under the test data root (removed when
// the test ends).
func mikanWatchProfile(t *testing.T, id string) (Profile, string) {
	t.Helper()
	root, err := slothDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "runtime", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return Profile{
		ID:    id,
		Name:  id,
		Type:  "subscription",
		URL:   "https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx?format=clash",
		Panel: &SubscriptionPanel{Mikan: true, MikanConn: mikanWatchV1},
	}, dir
}

// mikanWatchWriteBody caches body as the profile's subscription body.
func mikanWatchWriteBody(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(subscriptionBodyCachePath(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// mikanWatchApp is an app with the profiles, the first one active.
func mikanWatchApp(profiles ...Profile) *App {
	var bundle embed.FS
	a := NewApp(bundle)
	a.profiles = append([]Profile(nil), profiles...)
	a.state.Profile.Profiles = a.profiles
	if len(profiles) > 0 {
		a.state.Profile.ActiveProfileID = profiles[0].ID
	}
	return a
}

func mikanWatchStatus(a *App, status ConnStatus) {
	a.mu.Lock()
	a.state.Connection.Status = status
	a.mu.Unlock()
}

// mikanWatchReachSwitch sets the reach switch for the test; its value comes
// back when the test ends.
func mikanWatchReachSwitch(t *testing.T, on bool) {
	prefsMu.Lock()
	prev := prefsCurrent.Privacy.ReachReports
	prefsMu.Unlock()
	t.Cleanup(func() {
		prefsMu.Lock()
		prefsCurrent.Privacy.ReachReports = prev
		prefsMu.Unlock()
	})
	mikanWatchSetReach(on)
}

func mikanWatchSetReach(on bool) {
	prefsMu.Lock()
	prefsCurrent.Privacy.ReachReports = &on
	prefsMu.Unlock()
}

// mikanWatchTasks reads which tasks run.
func mikanWatchTasks(a *App) (changes, reach, corelog bool, c *reachCollector) {
	w := &a.mikanWatch
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.changes.running(), w.reach.running(), w.corelog.running(), w.collector
}

// mikanWatchKey is the subscription the tasks follow.
func mikanWatchKey(a *App) string {
	a.mikanWatch.mu.Lock()
	defer a.mikanWatch.mu.Unlock()
	return a.mikanWatch.key
}

// mikanWatchEventually waits until ok holds.
func mikanWatchEventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(mikanWatchWait)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestMikanWatchFollowsConnectionAndProfile(t *testing.T) {
	fake := newMikanWatchFake(nil)
	mikanWatchUseFake(t, fake)
	mikanWatchReachSwitch(t, false)
	pa, dirA := mikanWatchProfile(t, "mikan-watch-sup-a")
	// The running config was built from the body the last fetch named.
	writeKeptFile(appliedConnPath(dirA), mikanWatchV1)
	pb, _ := mikanWatchProfile(t, "mikan-watch-sup-b")
	a := mikanWatchApp(pa, pb)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); a.mikanStopAll() })
	pass := func() { a.mikanReconcile(ctx, a.mikanSnapshot()) }

	pass()
	if changes, reach, corelog, _ := mikanWatchTasks(a); changes || reach || corelog {
		t.Fatal("work runs while disconnected with the reach switch off")
	}

	mikanWatchStatus(a, ConnConnected)
	pass()
	call := mikanWatchNext(t, fake.changes)
	if call.q.Since != mikanWatchV1 || call.q.Wait != mikanapi.MaxWait || call.q.Format != "clash" {
		t.Fatalf("first question: %+v", call.q)
	}

	mikanWatchStatus(a, ConnDisconnected)
	pass()
	mikanWatchGone(t, call)
	if changes, _, _, _ := mikanWatchTasks(a); changes {
		t.Fatal("the changes watch outlived the connection")
	}

	mikanWatchStatus(a, ConnConnected)
	pass()
	call = mikanWatchNext(t, fake.changes)
	a.mu.Lock()
	a.state.Profile.ActiveProfileID = pb.ID
	a.mu.Unlock()
	pass()
	mikanWatchGone(t, call)
	call = mikanWatchNext(t, fake.changes)
	if mikanWatchKey(a) != mikanKey(pb) {
		t.Fatal("the watch did not follow the profile switch")
	}

	a.mu.Lock()
	a.profiles[1].URL = "https://panel.example.test/sub/ZyXwVuTsRqPoNmLkJiHgFeDc"
	a.mu.Unlock()
	pass()
	mikanWatchGone(t, call)
	mikanWatchNext(t, fake.changes)
	a.mu.RLock()
	moved := a.profiles[1]
	a.mu.RUnlock()
	if mikanWatchKey(a) != mikanKey(moved) {
		t.Fatal("a changed link kept the old subscription's watch")
	}

	// A profile that is not a mikan panel's has none of it.
	a.mu.Lock()
	a.profiles[1].Panel = &SubscriptionPanel{}
	a.mu.Unlock()
	pass()
	if changes, reach, corelog, _ := mikanWatchTasks(a); changes || reach || corelog {
		t.Fatal("work runs for a subscription that is not a mikan panel's")
	}
}

func TestMikanWatchNeedsAVersion(t *testing.T) {
	fake := newMikanWatchFake(nil)
	mikanWatchUseFake(t, fake)
	mikanWatchReachSwitch(t, false)
	p, _ := mikanWatchProfile(t, "mikan-watch-noversion")
	p.Panel = &SubscriptionPanel{Mikan: true}
	a := mikanWatchApp(p)
	mikanWatchStatus(a, ConnConnected)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); a.mikanStopAll() })
	a.mikanReconcile(ctx, a.mikanSnapshot())
	if changes, _, _, _ := mikanWatchTasks(a); changes {
		t.Fatal("the changes watch started for a panel that names no version")
	}
}

func TestMikanWatchLoopKicksAndStops(t *testing.T) {
	fake := newMikanWatchFake(nil)
	mikanWatchUseFake(t, fake)
	mikanWatchReachSwitch(t, false)
	p, _ := mikanWatchProfile(t, "mikan-watch-loop")
	a := mikanWatchApp(p)
	// A kick before the loop starts must neither block nor be lost.
	a.mikanStateChanged()
	a.mikanStateChanged()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); a.runMikanLoop(ctx) }()
	t.Cleanup(func() { cancel(); <-done })

	mikanWatchStatus(a, ConnConnected)
	a.mikanStateChanged()
	call := mikanWatchNext(t, fake.changes)
	cancel()
	select {
	case <-done:
	case <-time.After(mikanWatchWait):
		t.Fatal("the loop did not end with its context")
	}
	mikanWatchGone(t, call)
	if changes, _, _, _ := mikanWatchTasks(a); changes {
		t.Fatal("a task outlived the loop")
	}
}

func TestMikanWatchSwitchOffDropsPending(t *testing.T) {
	fake := newMikanWatchFake(nil)
	mikanWatchUseFake(t, fake)
	mikanWatchReachSwitch(t, true)
	p, dir := mikanWatchProfile(t, "mikan-watch-switch")
	reachTestWrite(t, dir, mikanWatchBody, mikanWatchBody, time.Now(), time.Now().Unix())
	a := mikanWatchApp(p)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); a.mikanStopAll() })
	pass := func() { a.mikanReconcile(ctx, a.mikanSnapshot()) }

	pass()
	_, reach, corelog, c := mikanWatchTasks(a)
	if !reach || corelog || c == nil {
		t.Fatalf("disconnected with the switch on: reach %v, core log %v", reach, corelog)
	}
	mikanWatchEventually(t, "the index is read", func() bool { return c.indexNow() != nil })
	a.reachNoteDelay("NL Reality", 120, 200)
	if _, ok := c.dueAt(time.Time{}); !ok {
		t.Fatal("a delay test of a server of the body was not kept")
	}

	mikanWatchStatus(a, ConnConnected)
	pass()
	if _, reach, corelog, _ := mikanWatchTasks(a); !reach || !corelog {
		t.Fatal("connected: the core log is not read")
	}

	mikanWatchSetReach(false)
	pass()
	if _, reach, corelog, cur := mikanWatchTasks(a); reach || corelog || cur != nil {
		t.Fatal("the switch off left the reports running")
	}
	a.reachNoteDelay("NL Trojan", 90, 200)

	mikanWatchSetReach(true)
	pass()
	_, _, _, fresh := mikanWatchTasks(a)
	if fresh == nil || fresh == c {
		t.Fatal("the switch on again did not start afresh")
	}
	if _, ok := fresh.dueAt(time.Time{}); ok {
		t.Fatal("results noted before or while the switch was off survived it")
	}
}

func TestMikanWatchBackoffDoublesToTheCap(t *testing.T) {
	const base, ceiling = 30 * time.Second, 15 * time.Minute
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, ceiling, ceiling}
	for i, d := range want {
		n := i + 1
		if got := mikanBackoff(n, base, ceiling, 0.5); got != d {
			t.Fatalf("failure %d: %v, want %v", n, got, d)
		}
		if lo := mikanBackoff(n, base, ceiling, 0); lo != time.Duration(float64(d)*0.8) {
			t.Fatalf("failure %d: shortest %v", n, lo)
		}
		if hi := mikanBackoff(n, base, ceiling, 0.999999); hi > time.Duration(float64(d)*1.2) || hi < time.Duration(float64(d)*1.19) {
			t.Fatalf("failure %d: longest %v", n, hi)
		}
	}
	if got := mikanBackoff(1000, base, ceiling, 0.5); got != ceiling {
		t.Fatalf("a long run of failures: %v", got)
	}
}

func TestMikanWatchNextWaitIsBounded(t *testing.T) {
	cases := []struct {
		next          int
		ceiling, want time.Duration
	}{
		{0, time.Minute, 0},
		{-5, time.Minute, 0},
		{30, mikanChangesMaxNext, 30 * time.Second},
		{900, mikanChangesMaxNext, mikanChangesMaxNext},
		{1 << 40, reachMaxNext, reachMaxNext},
		{math.MaxInt, reachMaxNext, reachMaxNext},
	}
	for _, tc := range cases {
		if got := mikanNextWait(tc.next, tc.ceiling); got != tc.want {
			t.Fatalf("mikanNextWait(%d, %v) = %v, want %v", tc.next, tc.ceiling, got, tc.want)
		}
	}
}

func TestMikanWatchRetryWait(t *testing.T) {
	cases := []struct{ retryAfter, floor, want time.Duration }{
		{0, 30 * time.Second, time.Minute},
		{10 * time.Second, 30 * time.Second, 30 * time.Second},
		{45 * time.Second, 30 * time.Second, 45 * time.Second},
		{30 * time.Second, time.Minute, time.Minute},
		{5 * time.Minute, time.Minute, 5 * time.Minute},
	}
	for _, tc := range cases {
		if got := mikanRetryWait(tc.retryAfter, tc.floor); got != tc.want {
			t.Fatalf("mikanRetryWait(%v, %v) = %v", tc.retryAfter, tc.floor, got)
		}
	}
	// A 429, with its wait or without one, and mikan-sub's 503 with
	// Retry-After ask to come again later; any other answer does not.
	for _, tc := range []struct {
		err   error
		wait  time.Duration
		asked bool
	}{
		{&mikanapi.Error{Status: 429, RetryAfter: time.Minute}, time.Minute, true},
		{&mikanapi.Error{Status: 429}, 0, true},
		{&mikanapi.Error{Status: 503, RetryAfter: time.Minute}, time.Minute, true},
		{&mikanapi.Error{Status: 503}, 0, false},
		{&mikanapi.Error{Status: 500, RetryAfter: time.Minute}, 0, false},
		{&mikanapi.Error{Status: 404}, 0, false},
		{errors.New("mikan panel: reach: panel unreachable"), 0, false},
	} {
		if wait, asked := mikanAskedToWait(tc.err); wait != tc.wait || asked != tc.asked {
			t.Fatalf("mikanAskedToWait(%v) = %v %v", tc.err, wait, asked)
		}
	}
}

func TestMikanWatchApplyPacing(t *testing.T) {
	var w mikanWatcher
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	if w.applyWait(t0) > 0 {
		t.Fatal("the first apply waited")
	}
	if !w.claimStaleApply(t0) {
		t.Fatal("the first stale apply was refused")
	}
	if w.claimStaleApply(t0.Add(time.Minute)) {
		t.Fatal("two stale applies within ten minutes")
	}
	if got := w.applyWait(t0.Add(10 * time.Second)); got != 20*time.Second {
		t.Fatalf("an apply 10 s after another waits %v", got)
	}
	w.markApply(t0.Add(9*time.Minute + 50*time.Second))
	if w.claimStaleApply(t0.Add(10 * time.Minute)) {
		t.Fatal("a stale apply right after another apply")
	}
	if !w.claimStaleApply(t0.Add(11 * time.Minute)) {
		t.Fatal("a stale apply eleven minutes later was refused")
	}
}
