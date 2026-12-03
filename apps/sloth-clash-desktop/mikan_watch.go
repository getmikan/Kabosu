package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"SlothClashDesktop/mikanapi"
)

// The background work for the active mikan subscription (mikan #303, #304):
// while connected, the long-poll of GET app/changes that applies a changed
// subscription at once (mikan_changes.go); the reports of the servers' reach
// after the core's delay tests and connection failures (mikan_reach*.go).
//
// runMikanLoop supervises it. On every app state change and once a minute it
// looks at the connection, the active profile and the reach switch, and starts
// or stops three tasks, each with a context of its own:
//
//	changes  connected, the panel names connections' versions, and no 404
//	         from GET app/changes for this subscription within mikanOffFor
//	reach    the reach switch on, and no 404 from POST app/reach for this
//	         subscription within mikanOffFor nor since (no fetch of the
//	         subscription came after it): keeps the results and sends them
//	corelog  the reach task runs and the app is connected: notes the failed
//	         dials the core logs and the checks it makes on its own
//
// all of them for the active profile only, while its subscription is a mikan
// panel's. Another subscription (another profile, or the link changed) stops
// all of them and drops the results not yet sent; so does the switch turned
// off. Nothing of this is kept on disk.

const (
	mikanWatchTick     = time.Minute      // the supervisor looks again at least this often
	mikanOffFor        = 6 * time.Hour    // a feature the panel answered 404 is not asked for again within this
	mikanApplyGap      = 30 * time.Second // between two applies of the subscription
	mikanStaleApplyGap = 10 * time.Minute // between two applies a reach answer asked for (stale)
	mikanRetryDefault  = time.Minute      // the wait after a 429 that names none
	mikanJitter        = 0.2              // a backoff varies by up to this share either way
)

// The diagnostics categories of the background work (appendRuntimeDiag). They
// carry codes and counts only: never a link, a proxy name or a server.
const (
	mikanDiagChanges = "mikan.changes"
	mikanDiagReach   = "mikan.reach"
	mikanDiagStopped = "stopped"
)

// mikanFeature names a background feature the panel may lack (it answered 404).
type mikanFeature string

const (
	mikanFeatureChanges mikanFeature = "changes"
	mikanFeatureReach   mikanFeature = "reach"
)

type mikanOffKey struct {
	feature mikanFeature
	key     string // mikanKey
}

// mikanOff is a feature the panel answered 404 for one subscription: it is not
// asked again before until and, with untilFetch, while the subscription's
// cached body is still the one of the 404 (body): only a fetch of the
// subscription may bring a newer panel or edge.
type mikanOff struct {
	until      time.Time
	untilFetch bool
	body       mikanFileStamp
}

// mikanWatcher is the state of that work: which subscription it follows and
// what it learnt of its panel. Usable from its zero value.
type mikanWatcher struct {
	once sync.Once
	kick chan struct{} // 1 slot: the supervisor has something to look at

	// Test seams, set before runMikanLoop starts; nil means the real clock and
	// the app's own subscription refresh (mikanApply).
	clock mikanClock
	apply func(profileID string) error

	wg sync.WaitGroup // the tasks' goroutines

	mu             sync.Mutex
	key            string // mikanKey of the subscription the tasks follow; "" none
	changes        *mikanTask
	reach          *mikanTask
	corelog        *mikanTask
	collector      *reachCollector // the reach task's results; nil while it does not run
	off            map[mikanOffKey]mikanOff
	lastApply      time.Time
	lastStaleApply time.Time
}

// mikanTask is one task of the supervisor: cancel stops it, done is closed once
// its goroutine returned (stopped, or ended by itself on a 404).
type mikanTask struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func (t *mikanTask) running() bool {
	if t == nil {
		return false
	}
	select {
	case <-t.done:
		return false
	default:
		return true
	}
}

// mikanClock is the time the background work keeps; tests put a fake in its
// place to drive the waits without sleeping.
type mikanClock interface {
	Now() time.Time
	// Sleep waits d, or until wake has something (nil: never) or ctx is done;
	// false once ctx is done.
	Sleep(ctx context.Context, d time.Duration, wake <-chan struct{}) bool
}

type realMikanClock struct{}

func (realMikanClock) Now() time.Time { return time.Now() }

func (realMikanClock) Sleep(ctx context.Context, d time.Duration, wake <-chan struct{}) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
	case <-wake:
	}
	return true
}

func (w *mikanWatcher) clockOf() mikanClock {
	if w.clock != nil {
		return w.clock
	}
	return realMikanClock{}
}

func (w *mikanWatcher) clockNow() time.Time { return w.clockOf().Now() }

func (w *mikanWatcher) kicks() chan struct{} {
	w.once.Do(func() { w.kick = make(chan struct{}, 1) })
	return w.kick
}

// runMikanLoop runs for the app's lifetime (startup, under runGuardedLoop): it
// starts and stops the work as the connection, the active profile and the
// reach setting change, until ctx is done; then it stops every task and waits
// for them.
func (a *App) runMikanLoop(ctx context.Context) {
	kick := a.mikanWatch.kicks()
	tick := time.NewTicker(mikanWatchTick)
	defer tick.Stop()
	defer a.mikanStopAll()
	for {
		a.mikanReconcile(ctx, a.mikanSnapshot())
		select {
		case <-ctx.Done():
			return
		case <-kick:
		case <-tick.C:
		}
	}
}

// mikanStateChanged is told of every app state change (emitAppStateChanged,
// after its debounce) and of the reach setting. It must not block: a kick
// already waiting covers this one too.
func (a *App) mikanStateChanged() {
	select {
	case a.mikanWatch.kicks() <- struct{}{}:
	default:
	}
}

// mikanSnapshot is what the supervisor decides by. It is read first, so that no
// lock of the supervisor is held across the reads.
type mikanSnapshot struct {
	p         Profile
	mikan     bool // p is the active profile and its subscription a mikan panel's
	connected bool
	versioned bool           // p's panel names connections' versions (mikanChangesSince)
	reachOn   bool           // the reach switch
	dir       string         // p's runtime dir
	body      mikanFileStamp // of p's cached body: a fetch since a 404 lets reports go again
}

func (a *App) mikanSnapshot() mikanSnapshot {
	p, ok := a.activeMikanProfile()
	a.mu.RLock()
	connected := a.state.Connection.Status == ConnConnected
	a.mu.RUnlock()
	s := mikanSnapshot{p: p, mikan: ok, connected: connected, reachOn: currentDesktopPrefs().Privacy.IsReachReportsEnabled()}
	if !ok {
		return s
	}
	if root, err := slothDataRoot(); err == nil {
		s.dir = filepath.Join(root, "runtime", p.ID)
		s.body = mikanBodyStampOf(s.dir)
	}
	if connected {
		_, s.versioned = mikanChangesSince(p)
	}
	return s
}

// mikanReconcile starts and stops the tasks to match s.
func (a *App) mikanReconcile(ctx context.Context, s mikanSnapshot) {
	w := &a.mikanWatch
	key := ""
	if s.mikan {
		key = mikanKey(s.p)
	}
	now := w.clockNow()
	w.mu.Lock()
	defer w.mu.Unlock()
	if key != w.key {
		a.mikanStopLocked()
		w.key = key
	}
	if key == "" {
		return
	}
	wantReach := s.reachOn && !w.offLocked(mikanFeatureReach, key, now, s.body)
	a.mikanKeepChangesLocked(ctx, s, s.connected && s.versioned && !w.offLocked(mikanFeatureChanges, key, now, s.body))
	a.mikanKeepReachLocked(ctx, s, key, wantReach)
	a.mikanKeepCoreLogLocked(ctx, s, key, wantReach && s.connected)
}

func (a *App) mikanKeepChangesLocked(ctx context.Context, s mikanSnapshot, want bool) {
	w := &a.mikanWatch
	switch {
	case want && !w.changes.running():
		p, dir := s.p, s.dir
		w.changes = w.goLocked(ctx, func(ctx context.Context) { a.runMikanChanges(ctx, p, dir) })
	case !want:
		a.mikanStopTaskLocked(&w.changes, mikanDiagChanges)
	}
}

func (a *App) mikanKeepReachLocked(ctx context.Context, s mikanSnapshot, key string, want bool) {
	w := &a.mikanWatch
	switch {
	case want && !w.reach.running():
		c := newReachCollector(s.dir, w.clockNow())
		w.collector = c
		p := s.p
		w.reach = w.goLocked(ctx, func(ctx context.Context) { a.runReachSender(ctx, key, p, c) })
	case !want:
		// What waits is dropped, never sent.
		w.collector = nil
		a.mikanStopTaskLocked(&w.reach, mikanDiagReach)
	}
}

func (a *App) mikanKeepCoreLogLocked(ctx context.Context, s mikanSnapshot, key string, want bool) {
	w := &a.mikanWatch
	switch {
	case want && !w.corelog.running():
		id := s.p.ID
		w.corelog = w.goLocked(ctx, func(ctx context.Context) { a.runReachCoreLog(ctx, key, id) })
	case !want:
		a.mikanStopTaskLocked(&w.corelog, "")
	}
}

// goLocked runs a task in a goroutine of its own, tracked by w.wg.
func (w *mikanWatcher) goLocked(ctx context.Context, run func(context.Context)) *mikanTask {
	ctx, cancel := context.WithCancel(ctx)
	t := &mikanTask{cancel: cancel, done: make(chan struct{})}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer close(t.done)
		defer cancel()
		defer recoverGoroutine("mikan")
		run(ctx)
	}()
	return t
}

// mikanStopTaskLocked stops *t, if any, without waiting for it: a task notices
// at once but for a subscription refresh in flight, which ends on its own.
// diag names the category a stop of a running task is logged in; "" none.
func (a *App) mikanStopTaskLocked(t **mikanTask, diag string) {
	if *t == nil {
		return
	}
	if (*t).running() && diag != "" {
		a.appendRuntimeDiag(diag, mikanDiagStopped)
	}
	(*t).cancel()
	*t = nil
}

// mikanStopLocked stops every task and drops the results not yet sent.
func (a *App) mikanStopLocked() {
	w := &a.mikanWatch
	w.collector = nil
	a.mikanStopTaskLocked(&w.changes, mikanDiagChanges)
	a.mikanStopTaskLocked(&w.reach, mikanDiagReach)
	a.mikanStopTaskLocked(&w.corelog, "")
}

// mikanStopAll stops every task and waits for their goroutines.
func (a *App) mikanStopAll() {
	w := &a.mikanWatch
	w.mu.Lock()
	a.mikanStopLocked()
	w.key = ""
	w.mu.Unlock()
	w.wg.Wait()
}

// offLocked reports f off for the subscription key at now, its cached body
// being body.
func (w *mikanWatcher) offLocked(f mikanFeature, key string, now time.Time, body mikanFileStamp) bool {
	o, ok := w.off[mikanOffKey{f, key}]
	return ok && (now.Before(o.until) || o.untilFetch && body == o.body)
}

// setOff remembers the panel's 404 of f for the subscription key: it is not
// asked again within mikanOffFor.
func (w *mikanWatcher) setOff(f mikanFeature, key string, now time.Time) {
	w.putOff(f, key, now, mikanOff{until: now.Add(mikanOffFor)})
}

// setOffUntilFetch remembers the panel's 404 of f for the subscription key,
// whose cached body is body: it is not asked again within mikanOffFor, nor
// before the subscription was fetched again.
func (w *mikanWatcher) setOffUntilFetch(f mikanFeature, key string, now time.Time, body mikanFileStamp) {
	w.putOff(f, key, now, mikanOff{until: now.Add(mikanOffFor), untilFetch: true, body: body})
}

// putOff keeps o for f of key and forgets what is over: an off past its time
// that waits for no fetch. One that does stays until its key is set again; a
// subscription has one of each at most.
func (w *mikanWatcher) putOff(f mikanFeature, key string, now time.Time, o mikanOff) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for k, old := range w.off {
		if !now.Before(old.until) && !old.untilFetch {
			delete(w.off, k)
		}
	}
	if w.off == nil {
		w.off = map[mikanOffKey]mikanOff{}
	}
	w.off[mikanOffKey{f, key}] = o
}

// collectorOf is the reach task's collector while it follows the subscription
// key; nil otherwise.
func (w *mikanWatcher) collectorOf(key string) *reachCollector {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.key != key {
		return nil
	}
	return w.collector
}

// activeCollector is the reach task's collector; nil while it does not run.
func (w *mikanWatcher) activeCollector() *reachCollector {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.collector
}

// applyWait is how much of mikanApplyGap since the last apply is left at now.
func (w *mikanWatcher) applyWait(now time.Time) time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.lastApply.IsZero() {
		return 0
	}
	return w.lastApply.Add(mikanApplyGap).Sub(now)
}

// markApply records an apply at now. An apply is marked as it starts and as it
// ends, so the gap counts from its end and no stale apply begins meanwhile.
func (w *mikanWatcher) markApply(now time.Time) {
	w.mu.Lock()
	w.lastApply = now
	w.mu.Unlock()
}

// claimStaleApply reports whether an apply a reach answer asked for may begin at
// now, and marks it begun: at most one in mikanStaleApplyGap, and none within
// mikanApplyGap of another apply (that one brought the body already).
func (w *mikanWatcher) claimStaleApply(now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.lastStaleApply.IsZero() && now.Before(w.lastStaleApply.Add(mikanStaleApplyGap)) {
		return false
	}
	if !w.lastApply.IsZero() && now.Before(w.lastApply.Add(mikanApplyGap)) {
		return false
	}
	w.lastApply, w.lastStaleApply = now, now
	return true
}

// mikanApply applies the subscription of the profile the app's own way: the
// Refresh of the profile (peek and body fetch through the singleflight; it
// reconnects only when the profile is active, connected and the body came, and
// keeps the profile's own rules for building the config).
func (a *App) mikanApply(profileID string) error {
	if f := a.mikanWatch.apply; f != nil {
		return f(profileID)
	}
	_, err := a.refreshProfileSubscription(profileID, true)
	return err
}

// mikanFileStamp tells one write of a file from the next: every body fetch
// writes the cached body again, every build the running config.
type mikanFileStamp struct {
	size int64
	mod  int64 // unix nanoseconds
}

// mikanBodyStampOf is the stamp of the body cached in dir; the zero stamp when
// there is none to read.
func mikanBodyStampOf(dir string) mikanFileStamp {
	if dir == "" {
		return mikanFileStamp{}
	}
	return mikanFileStampOf(subscriptionBodyCachePath(dir))
}

// mikanFileStampOf is the stamp of the file at path; the zero stamp when there
// is none to read.
func mikanFileStampOf(path string) mikanFileStamp {
	st, err := os.Stat(path)
	if err != nil {
		return mikanFileStamp{}
	}
	return mikanFileStamp{size: st.Size(), mod: st.ModTime().UnixNano()}
}

// mikanNextWait is the wait an answer's next asks for (seconds), at most
// ceiling: a panel that names an absurd wait, or the wrong unit, must not stop
// the work until the next reconnect.
func mikanNextWait(next int, ceiling time.Duration) time.Duration {
	if next <= 0 {
		return 0
	}
	if int64(next) >= int64(ceiling/time.Second) {
		return ceiling
	}
	return time.Duration(next) * time.Second
}

// mikanBackoff is the wait after the n-th failure in a row (n >= 1): base,
// doubled each time up to ceiling, then varied by up to mikanJitter either way
// (r in [0, 1)), so that the apps of one panel do not all come back at once.
func mikanBackoff(n int, base, ceiling time.Duration, r float64) time.Duration {
	d := base
	for i := 1; i < n && d < ceiling; i++ {
		d *= 2
	}
	d = min(d, ceiling)
	return time.Duration(float64(d) * (1 - mikanJitter + 2*mikanJitter*r))
}

// mikanRetryWait is the wait a refusal asks for (mikanAskedToWait): its
// Retry-After, at least floor; mikanRetryDefault when it names none.
func mikanRetryWait(retryAfter, floor time.Duration) time.Duration {
	if retryAfter <= 0 {
		return mikanRetryDefault
	}
	return max(retryAfter, floor)
}

// mikanAskedToWait reports a refusal that says to come again later, and the
// wait it named: a 429, or a 503 with Retry-After (a mikan-sub edge whose
// slots are full). Neither is a failure of the panel, nor a 404's "no API".
func mikanAskedToWait(err error) (time.Duration, bool) {
	e := mikanapi.AsError(err)
	switch {
	case e == nil:
		return 0, false
	case e.Status == http.StatusTooManyRequests:
		return e.RetryAfter, true
	case e.Status == http.StatusServiceUnavailable && e.RetryAfter > 0:
		return e.RetryAfter, true
	}
	return 0, false
}
