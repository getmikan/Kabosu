package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

// mikanChangesCall is one GET app/changes the fake took.
type mikanChangesCall = mikanWatchCall[mikanapi.ChangesQuery, *mikanapi.Changes]

// mikanWatchRunChanges starts the long-poll of p on a fake panel and a fake
// clock; the run is stopped and waited for when the test ends. done is closed
// once the run ended by itself.
func mikanWatchRunChanges(t *testing.T, a *App, p Profile, dir string) (fake *mikanWatchFake, clock *mikanWatchClock, done chan struct{}) {
	t.Helper()
	clock = newMikanWatchClock()
	fake = newMikanWatchFake(clock)
	mikanWatchUseFake(t, fake)
	a.mikanWatch.clock = clock
	ctx, cancel := context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() {
		defer close(done)
		a.runMikanChanges(ctx, p, dir)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return fake, clock, done
}

func mikanWatchUnchanged(version string, next int) *mikanapi.Changes {
	return &mikanapi.Changes{Version: version, Next: next}
}

func mikanWatchChanged() *mikanapi.Changes {
	return &mikanapi.Changes{Changed: true, Version: "9.ffffffffffffffff"}
}

// mikanWatchGap is the time between two requests.
func mikanWatchGap(a, b *mikanChangesCall) time.Duration { return b.at.Sub(a.at) }

// mikanWatchFetched plays a body fetch of the given version, as a refresh does:
// a new body in the cache and its version next to it. It runs in the task's
// goroutine, so it reports a failure without stopping the test there.
func mikanWatchFetched(t *testing.T, dir, version string) {
	body := mikanWatchBody + "# " + version + " " + time.Now().String() + "\n"
	if err := os.WriteFile(subscriptionBodyCachePath(dir), []byte(body), 0o600); err != nil {
		t.Error(err)
	}
	writeKeptFile(subscriptionConnCachePath(dir), version)
}

func TestMikanChangesSinceChain(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-since")
	cases := []struct {
		name, applied, cached, panel string
		since                        string
		versioned                    bool
	}{
		{"the running config's", mikanWatchV1, mikanWatchV2, mikanWatchV3, mikanWatchV1, true},
		{"unknown while the cached body has one: none", "", mikanWatchV2, mikanWatchV3, "", true},
		{"unknown while the last fetch named one: none", "", "", mikanWatchV3, "", true},
		{"no version anywhere: nothing to ask", "", "", "", "", false},
	}
	for _, tc := range cases {
		writeKeptFile(appliedConnPath(dir), tc.applied)
		writeKeptFile(subscriptionConnCachePath(dir), tc.cached)
		p.Panel = &SubscriptionPanel{Mikan: true, MikanConn: tc.panel}
		since, versioned := mikanChangesSince(p)
		if since != tc.since || versioned != tc.versioned {
			t.Fatalf("%s: since %q versioned %v", tc.name, since, versioned)
		}
	}
	if got := mikanLinkFormat("https://panel.example.test/sub/x?format=sing-box&x=1"); got != "sing-box" {
		t.Fatalf("format %q", got)
	}
	if got := mikanLinkFormat("https://panel.example.test/sub/x"); got != "" {
		t.Fatalf("format of a link without one: %q", got)
	}
}

func TestMikanChangesLongPoll(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-poll")
	writeKeptFile(appliedConnPath(dir), mikanWatchV1)
	writeKeptFile(subscriptionConnCachePath(dir), mikanWatchV2)
	a := mikanWatchApp(p)
	a.mikanWatch.apply = func(string) error {
		t.Error("applied without a change")
		return nil
	}
	fake, _, _ := mikanWatchRunChanges(t, a, p, dir)

	c1 := mikanWatchNext(t, fake.changes)
	if c1.q.Since != mikanWatchV1 || c1.q.Wait != 20*time.Second || c1.q.Format != "clash" {
		t.Fatalf("the first question asks about the running config: %+v", c1.q)
	}
	const counterMoved = "7.0123456789abcdef"
	c1.reply(mikanWatchUnchanged(counterMoved, 0), nil)
	c2 := mikanWatchNext(t, fake.changes)
	if c2.q.Since != counterMoved {
		t.Fatalf("an unchanged answer's version was not taken: %q", c2.q.Since)
	}
	if gap := mikanWatchGap(c1, c2); gap != mikanChangesGap {
		t.Fatalf("next 0 after an answer at once: %v between the requests", gap)
	}
	c2.reply(mikanWatchUnchanged("", 30), nil)
	c3 := mikanWatchNext(t, fake.changes)
	if c3.q.Since != counterMoved || mikanWatchGap(c2, c3) != 30*time.Second {
		t.Fatalf("next 30: since %q after %v", c3.q.Since, mikanWatchGap(c2, c3))
	}

	// The config was built again meanwhile (a manual refresh): that is what runs.
	writeKeptFile(appliedConnPath(dir), mikanWatchV3)
	c3.reply(mikanWatchUnchanged(counterMoved, 0), nil)
	c4 := mikanWatchNext(t, fake.changes)
	if c4.q.Since != mikanWatchV3 {
		t.Fatalf("a rebuilt config's version was not adopted: %q", c4.q.Since)
	}
}

func TestMikanChangesAppliesOnceAndPaces(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-apply")
	writeKeptFile(appliedConnPath(dir), mikanWatchV1)
	mikanWatchWriteBody(t, dir, mikanWatchBody)
	a := mikanWatchApp(p)
	var applies []time.Time
	versions := []string{mikanWatchV2, mikanWatchV3}
	a.mikanWatch.apply = func(id string) error {
		if id != p.ID {
			t.Errorf("applied profile %q", id)
		}
		// The refresh fetches the body and its version.
		v := versions[len(applies)]
		applies = append(applies, a.mikanWatch.clockNow())
		mikanWatchFetched(t, dir, v)
		return nil
	}
	fake, _, _ := mikanWatchRunChanges(t, a, p, dir)

	c1 := mikanWatchNext(t, fake.changes)
	c1.reply(mikanWatchChanged(), nil)
	c2 := mikanWatchNext(t, fake.changes)
	if len(applies) != 1 {
		t.Fatalf("a change applied %d times", len(applies))
	}
	if c2.q.Since != mikanWatchV2 {
		t.Fatalf("after the apply since is the fetched body's version, not the answer's: %q", c2.q.Since)
	}
	c2.reply(mikanWatchChanged(), nil)
	c3 := mikanWatchNext(t, fake.changes)
	if len(applies) != 2 || applies[1].Sub(applies[0]) < mikanApplyGap {
		t.Fatalf("two applies %v apart", applies[1].Sub(applies[0]))
	}
	if c3.q.Since != mikanWatchV3 {
		t.Fatalf("since after the second apply: %q", c3.q.Since)
	}
}

func TestMikanChangesAsksWithoutAVersionTheConfigLacks(t *testing.T) {
	// The config runs a body cached before the panel named versions; the
	// connect-time refresh has cached a newer body with one since.
	p, dir := mikanWatchProfile(t, "mikan-watch-unknown")
	mikanWatchFetched(t, dir, mikanWatchV2)
	if since, versioned := mikanChangesSince(p); since != "" || !versioned {
		t.Fatalf("since %q, versioned %v", since, versioned)
	}
	a := mikanWatchApp(p)
	var applies atomic.Int32
	a.mikanWatch.apply = func(string) error {
		// The refresh fetches the body again and the config is built from it.
		applies.Add(1)
		mikanWatchFetched(t, dir, mikanWatchV2)
		writeKeptFile(appliedConnPath(dir), mikanWatchV2)
		return nil
	}
	fake, _, _ := mikanWatchRunChanges(t, a, p, dir)

	c1 := mikanWatchNext(t, fake.changes)
	if c1.q.Since != "" {
		t.Fatalf("asked about the cached body's version, not the running config's: %q", c1.q.Since)
	}
	// The panel answers a question without a version as a change.
	c1.reply(mikanWatchChanged(), nil)
	c2 := mikanWatchNext(t, fake.changes)
	if applies.Load() != 1 || c2.q.Since != mikanWatchV2 {
		t.Fatalf("after %d applies since %q", applies.Load(), c2.q.Since)
	}
	c2.reply(mikanWatchUnchanged(mikanWatchV2, 0), nil)
	if c3 := mikanWatchNext(t, fake.changes); c3.q.Since != mikanWatchV2 || applies.Load() != 1 {
		t.Fatalf("an unchanged answer applied again or moved since: %q", c3.q.Since)
	}
}

func TestMikanChangesApplyFailureKeepsSince(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-applyfail")
	writeKeptFile(appliedConnPath(dir), mikanWatchV1)
	mikanWatchWriteBody(t, dir, mikanWatchBody)
	a := mikanWatchApp(p)
	var step atomic.Int32
	a.mikanWatch.apply = func(string) error {
		switch step.Add(1) {
		case 1:
			return errors.New("peek failed")
		case 2:
			return nil // returned, but no body came
		default:
			// A body came, with the very version the panel called changed.
			mikanWatchFetched(t, dir, mikanWatchV1)
			return nil
		}
	}
	fake, _, _ := mikanWatchRunChanges(t, a, p, dir)
	call := mikanWatchNext(t, fake.changes)
	for i, want := range []time.Duration{mikanChangesBackoff, 2 * mikanChangesBackoff, 4 * mikanChangesBackoff} {
		call.reply(mikanWatchChanged(), nil)
		next := mikanWatchNext(t, fake.changes)
		if next.q.Since != mikanWatchV1 {
			t.Fatalf("failed apply %d moved since to %q", i+1, next.q.Since)
		}
		// The gap holds the apply's own pacing and the backoff.
		if gap := mikanWatchGap(call, next); gap < time.Duration(float64(want)*0.8) {
			t.Fatalf("failed apply %d: asked again after %v", i+1, gap)
		}
		call = next
	}
}

func TestMikanChangesNotFoundStopsForSixHours(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-404")
	a := mikanWatchApp(p)
	fake, clock, done := mikanWatchRunChanges(t, a, p, dir)
	mikanWatchNext(t, fake.changes).reply(nil, &mikanapi.Error{Status: 404})
	select {
	case <-done:
	case <-time.After(mikanWatchWait):
		t.Fatal("a 404 did not end the watch")
	}
	// The changes wait for no fetch of the subscription: the body is the same.
	key, now, body := mikanKey(p), clock.Now(), mikanBodyStampOf(dir)
	w := &a.mikanWatch
	w.mu.Lock()
	off, later := w.offLocked(mikanFeatureChanges, key, now, body), w.offLocked(mikanFeatureChanges, key, now.Add(mikanOffFor-time.Second), body)
	after, reachOff := w.offLocked(mikanFeatureChanges, key, now.Add(mikanOffFor), body), w.offLocked(mikanFeatureReach, key, now, body)
	w.mu.Unlock()
	if !off || !later || after || reachOff {
		t.Fatalf("404 off: now %v, before six hours %v, after %v, reach %v", off, later, after, reachOff)
	}

	// The supervisor does not start it again for this subscription.
	mikanWatchReachSwitch(t, false)
	mikanWatchStatus(a, ConnConnected)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); a.mikanStopAll() })
	a.mikanReconcile(ctx, a.mikanSnapshot())
	if changes, _, _, _ := mikanWatchTasks(a); changes {
		t.Fatal("the supervisor asked again within six hours of a 404")
	}
}

func TestMikanChangesTooManyRequestsWaits(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-429")
	a := mikanWatchApp(p)
	fake, _, _ := mikanWatchRunChanges(t, a, p, dir)
	call := mikanWatchNext(t, fake.changes)
	cases := []struct {
		err  *mikanapi.Error
		want time.Duration
	}{
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeTooManyRequests, RetryAfter: 45 * time.Second}, 45 * time.Second},
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeTooManyRequests, RetryAfter: 10 * time.Second}, mikanChangesRetryFloor},
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeTooManyRequests}, mikanRetryDefault},
		// A mikan-sub edge whose slots are full asks to come again too.
		{&mikanapi.Error{Status: 503, RetryAfter: 50 * time.Second}, 50 * time.Second},
	}
	for _, tc := range cases {
		call.reply(nil, tc.err)
		next := mikanWatchNext(t, fake.changes)
		if gap := mikanWatchGap(call, next); gap != tc.want {
			t.Fatalf("%d with Retry-After %v: asked again after %v, want %v", tc.err.Status, tc.err.RetryAfter, gap, tc.want)
		}
		call = next
	}
}

func TestMikanChangesBacksOffAndResets(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-backoff")
	a := mikanWatchApp(p)
	fake, _, _ := mikanWatchRunChanges(t, a, p, dir)
	unreachable := fmt.Errorf("mikan panel: changes: %w: %w", mikanapi.ErrUnreachable, errors.New("i/o timeout"))
	within := func(gap, want time.Duration) bool {
		return gap >= time.Duration(float64(want)*0.8) && gap <= time.Duration(float64(want)*1.2)
	}
	call := mikanWatchNext(t, fake.changes)
	waits := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for i, want := range waits {
		call.reply(nil, unreachable)
		next := mikanWatchNext(t, fake.changes)
		if gap := mikanWatchGap(call, next); !within(gap, want) {
			t.Fatalf("failure %d: asked again after %v, want %v ±20%%", i+1, gap, want)
		}
		call = next
	}
	call.reply(nil, &mikanapi.Error{Status: 500, Code: mikanapi.CodeInternal})
	call = mikanWatchNext(t, fake.changes)
	call.reply(mikanWatchUnchanged("", 0), nil)
	call = mikanWatchNext(t, fake.changes)
	call.reply(nil, unreachable)
	next := mikanWatchNext(t, fake.changes)
	if gap := mikanWatchGap(call, next); !within(gap, mikanChangesBackoff) {
		t.Fatalf("an answer did not reset the backoff: %v", gap)
	}
}

func TestMikanChangesCancelEndsTheRequestInFlight(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-cancel")
	a := mikanWatchApp(p)
	clock := newMikanWatchClock()
	fake := newMikanWatchFake(clock)
	mikanWatchUseFake(t, fake)
	a.mikanWatch.clock = clock
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.runMikanChanges(ctx, p, dir)
	}()
	call := mikanWatchNext(t, fake.changes)
	cancel()
	mikanWatchGone(t, call)
	select {
	case <-done:
	case <-time.After(mikanWatchWait):
		t.Fatal("the watch did not end with its context")
	}
}
