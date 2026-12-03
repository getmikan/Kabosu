package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"sort"
	"sync"
	"time"

	"SlothClashDesktop/mikanapi"
)

// Reports of the servers' reach to the mikan panel (mikan #304, POST
// app/reach): which of the subscription's servers got through and which did
// not, from the core's delay tests, its own health checks (the history the
// core keeps) and the failed dials it logs (mikan_reach_corelog.go).
//
// The hooks and the core-log reader note results in the reach task's
// collector; the task sends them in batches, no sooner than the panel asked.
// Only servers the subscription's cached body and the running config give
// alike are ever kept or sent (reachIndex), each result pinned to the server
// as the core dialed it and to the time of the profile it was dialed by: a
// proxy the user added, a group, DIRECT stay on the device, and a result goes
// only while its server is still dialed that way, from that very profile.
// Nothing is kept on disk; the switch turned off drops what waits.
//
// A report names one profile (profile_at): the one the core runs now. A result
// checked against an older one, which a build has replaced since, is dropped
// rather than sent with its own time. With the newer time it would pass a
// server the panel changed in between (other keys at the same address) as
// failing the new way. With its own time it would need a report of its own:
// the panel reads one report of a device in ten minutes, so it would go a
// report later, of a config the core no longer runs, and its stale answer
// would fetch again the profile the app already has. The core checks the
// servers of the new config soon enough (its health checks).

const (
	reachFirstDelay = 10 * time.Second // from the first result to its report: a burst of tests goes in one
	reachMinNext    = time.Minute      // the shortest wait between two reports, whatever next says
	reachMaxNext    = time.Hour        // the longest wait an answer's next may ask (the panel asks about 15 min)
	reachMaxAge     = 30 * time.Minute // older results are dropped unsent
	reachBackoff    = time.Minute      // the first wait after a failed report, doubled each time
	reachBackoffMax = 30 * time.Minute
	// reachMaxBody is the most a report's JSON may take: the panel refuses more
	// (413 too_large).
	reachMaxBody = 64 << 10
)

// reachNote is one result of a server: how its check ended, when, and how the
// server was dialed.
type reachNote struct {
	Result mikanapi.Outcome
	Ms     int // with OK: the latency
	At     time.Time
	// Target is the server as the index gave it when the result was kept: the
	// result goes only while the index still gives it so.
	Target reachTarget
	// ProfileAt is the time of the profile the server was dialed by, the
	// index's when the result was kept: the result goes only in a report of
	// that profile.
	ProfileAt int64
}

// reachNoteDelay is told of the core's delay test of one proxy
// (TestProxyDelay): ms > 0 when it got through; status is the HTTP status of the
// core's answer (504: the test timed out).
func (a *App) reachNoteDelay(name string, ms int, status int) {
	n, ok := reachDelayNote(ms, status)
	if !ok {
		return
	}
	c := a.mikanWatch.activeCollector()
	if c == nil {
		return
	}
	now := a.mikanWatch.clockNow()
	n.At = now
	// The core tested the config it runs now, which a build may have
	// replaced since the index was last read.
	a.reachRefreshIndex(c)
	c.add(now, map[string]reachNote{name: n})
}

// reachNoteGroupDelay is told of the core's delay test of a group
// (TestProxyGroupDelay): the proxies that got through, with their ms. The core
// keeps the failures in its history, where the reports read them.
func (a *App) reachNoteGroupDelay(measured map[string]int) {
	c := a.mikanWatch.activeCollector()
	if c == nil {
		return
	}
	now := a.mikanWatch.clockNow()
	notes := make(map[string]reachNote, len(measured))
	for name, ms := range measured {
		if ms > 0 {
			notes[name] = reachNote{Result: mikanapi.OK, Ms: ms, At: now}
		}
	}
	if len(notes) == 0 {
		return
	}
	a.reachRefreshIndex(c)
	c.add(now, notes)
}

// reachDelayNote reads a delay test: 200 with a delay got through; 504 timed
// out; 503 (the core failed to dial) or 200 without a delay failed otherwise.
// Any other status says nothing of the server (a bad request, no such proxy).
func reachDelayNote(ms, status int) (reachNote, bool) {
	switch {
	case status == http.StatusOK && ms > 0:
		return reachNote{Result: mikanapi.OK, Ms: ms}, true
	case status == http.StatusGatewayTimeout:
		return reachNote{Result: mikanapi.Timeout}, true
	case status == http.StatusServiceUnavailable, status == http.StatusOK:
		return reachNote{Result: mikanapi.Other}, true
	}
	return reachNote{}, false
}

// reachCollector keeps the results of one subscription until they are sent:
// the latest per server of its index, at most MaxReachResults servers. The
// hooks call it from the UI bridge, so it never waits on more than its lock.
type reachCollector struct {
	dir  string        // the profile's runtime dir: its cached body and running config are the index's
	wake chan struct{} // 1 slot: a result came

	mu      sync.Mutex
	index   *reachIndex // nil until first read
	pending map[string]reachNote
	firstAt time.Time // when the first result now waiting came; zero with none
	// floor: the core's history counts after this, the last report's reading,
	// else the start: tests made while the switch was off never go.
	floor time.Time
}

func newReachCollector(dir string, start time.Time) *reachCollector {
	return &reachCollector{dir: dir, wake: make(chan struct{}, 1), pending: map[string]reachNote{}, floor: start}
}

// add keeps the notes of servers of the index, each unless a newer one waits.
func (c *reachCollector) add(now time.Time, notes map[string]reachNote) {
	c.mu.Lock()
	added := c.addLocked(now, notes)
	c.mu.Unlock()
	if added {
		c.signal()
	}
}

// addHistory keeps the records of the core's history a report would carry:
// checks made since the last report.
func (c *reachCollector) addHistory(now time.Time, history map[string]reachNote) {
	c.mu.Lock()
	added := c.index.dated() && c.addLocked(now, c.newsLocked(history, now))
	c.mu.Unlock()
	if added {
		c.signal()
	}
}

// newsLocked are the records of history a report would carry
// (historyCountsLocked); the index must be read.
func (c *reachCollector) newsLocked(history map[string]reachNote, now time.Time) map[string]reachNote {
	news := make(map[string]reachNote, len(history))
	for name, n := range history {
		if c.historyCountsLocked(name, n, now) {
			news[name] = n
		}
	}
	return news
}

// signal wakes the sender: a result came.
func (c *reachCollector) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// waiting reports results waiting to be sent.
func (c *reachCollector) waiting() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.pending) > 0
}

// addLocked keeps the notes of servers of the index, each pinned to the server
// as the index gives it and to the index's profile, unless a newer one waits.
// Without the profile's time nothing is kept: no report could carry it.
func (c *reachCollector) addLocked(now time.Time, notes map[string]reachNote) bool {
	if !c.index.dated() {
		return false
	}
	added := false
	for name, n := range notes {
		t, ok := c.index.byName[name]
		if !ok {
			continue
		}
		if old, ok := c.pending[name]; ok && old.At.After(n.At) {
			continue
		}
		n.Target, n.ProfileAt = t, c.index.profileAt
		c.pending[name] = n
		added = true
	}
	if !added {
		return false
	}
	if c.firstAt.IsZero() {
		c.firstAt = now
	}
	c.trimLocked()
	return true
}

// trimLocked keeps the newest MaxReachResults results.
func (c *reachCollector) trimLocked() {
	if len(c.pending) <= mikanapi.MaxReachResults {
		return
	}
	for _, s := range reachSorted(c.pending)[mikanapi.MaxReachResults:] {
		delete(c.pending, s.name)
	}
}

// pruneLocked drops old results, results of servers the index no longer gives
// as they were checked (another body, another build): such a result is of a
// server the panel may no longer have, or has elsewhere; and results checked
// against another profile than the index's, which the core no longer runs.
func (c *reachCollector) pruneLocked(now time.Time) {
	for name, n := range c.pending {
		t, ok := c.index.byName[name]
		if !ok || t != n.Target || n.ProfileAt != c.index.profileAt || n.At.Before(now.Add(-reachMaxAge)) {
			delete(c.pending, name)
		}
	}
	if len(c.pending) == 0 {
		c.firstAt = time.Time{}
	}
}

// dueAt is when the results waiting may go: reachFirstDelay after the first of
// them came, and not before nextAt; false with none waiting.
func (c *reachCollector) dueAt(nextAt time.Time) (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		return time.Time{}, false
	}
	due := c.firstAt.Add(reachFirstDelay)
	if nextAt.After(due) {
		due = nextAt
	}
	return due, true
}

// reachSent is one result of a report, by the server it names.
type reachSent struct {
	name string
	note reachNote
}

// reachBatch is one report's results, newest first, all pinned to one profile
// (batch keeps only those of the index's).
type reachBatch []reachSent

// report is the batch as POST app/reach takes it.
func (b reachBatch) report() mikanapi.ReachReport {
	r := b.envelope()
	r.Results = b.results()
	return r
}

// envelope is the report of the batch without its results.
func (b reachBatch) envelope() mikanapi.ReachReport {
	r := mikanapi.ReachReport{Network: reachNetwork(), Results: []mikanapi.ReachResult{}}
	if len(b) > 0 {
		r.ProfileAt = b[0].note.ProfileAt
	}
	return r
}

func (b reachBatch) results() []mikanapi.ReachResult {
	out := make([]mikanapi.ReachResult, len(b))
	for i, s := range b {
		out[i] = s.result()
	}
	return out
}

func (s reachSent) result() mikanapi.ReachResult {
	t := s.note.Target
	r := mikanapi.ReachResult{Proxy: s.name, Server: t.Server, Port: t.Port, SNI: t.SNI, Result: s.note.Result}
	if s.note.Result == mikanapi.OK {
		r.Ms = s.note.Ms
	}
	return r
}

// batch is the next report at now: the results waiting and the core's history
// records past floor, the newer one per server (a waiting one on a tie), none
// older than reachMaxAge and all of the index's profile; newest first, at most
// MaxReachResults and reachMaxBody. The core's records that do not fit are not
// kept. None while the index's profile has no known time: what waits then is
// of a profile the core no longer runs, and goes.
func (c *reachCollector) batch(now time.Time, history map[string]reachNote) reachBatch {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.index == nil {
		return nil
	}
	c.pruneLocked(now)
	if !c.index.dated() {
		return nil
	}
	all := make(map[string]reachNote, len(c.pending))
	for name, n := range c.pending {
		all[name] = n
	}
	for name, n := range history {
		if !c.historyCountsLocked(name, n, now) {
			continue
		}
		if old, waiting := all[name]; !waiting || old.At.Before(n.At) {
			// The core's history is of the config it runs now.
			n.Target, n.ProfileAt = c.index.byName[name], c.index.profileAt
			all[name] = n
		}
	}
	return reachFit(reachSorted(all))
}

// historyCountsLocked: a record of the core's history is news for a report: a
// server of the index, checked after the last report read the history, and
// not too long ago.
func (c *reachCollector) historyCountsLocked(name string, n reachNote, now time.Time) bool {
	_, indexed := c.index.byName[name]
	return indexed && n.At.After(c.floor) && !n.At.Before(now.Add(-reachMaxAge))
}

// reachSorted lists notes by server, newest first (by name on a tie).
func reachSorted(notes map[string]reachNote) reachBatch {
	out := make(reachBatch, 0, len(notes))
	for name, n := range notes {
		out = append(out, reachSent{name: name, note: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].note.At.Equal(out[j].note.At) {
			return out[i].note.At.After(out[j].note.At)
		}
		return out[i].name < out[j].name
	})
	return out
}

// reachFit is the head of b one report takes: MaxReachResults results and
// reachMaxBody bytes of JSON at most (counted with HTML escaping, which the
// client does not do, so never less than sent). The first result always fits:
// a name is at most reachMaxName bytes.
func reachFit(b reachBatch) reachBatch {
	b = b[:min(len(b), mikanapi.MaxReachResults)]
	size := reachJSONSize(b.envelope())
	for i, s := range b {
		size += reachJSONSize(s.result()) + len(",")
		if i > 0 && size > reachMaxBody {
			return b[:i]
		}
	}
	return b
}

// reachJSONSize is the length of v's JSON. v holds strings and numbers only,
// which always encode.
func reachJSONSize(v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		return reachMaxBody
	}
	return len(b)
}

// settle forgets what a report carried (the panel answered it, or refused it as
// it was): a result noted since, newer, stays. The core's history counts after
// readAt from now on.
func (c *reachCollector) settle(b reachBatch, readAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range b {
		if n, ok := c.pending[s.name]; ok && !n.At.After(s.note.At) {
			delete(c.pending, s.name)
		}
	}
	if readAt.After(c.floor) {
		c.floor = readAt
	}
	c.firstAt = time.Time{}
	if len(c.pending) > 0 {
		c.firstAt = readAt
	}
}

// drop forgets every result waiting.
func (c *reachCollector) drop() {
	c.mu.Lock()
	clear(c.pending)
	c.firstAt = time.Time{}
	c.mu.Unlock()
}

// reachSender is the reach task of one subscription: it sends what its
// collector holds.
type reachSender struct {
	a      *App
	key    string
	p      Profile
	c      *reachCollector
	api    mikanapi.API
	clock  mikanClock
	nextAt time.Time // no report before this: the panel's next, a 429's wait or a backoff
	fails  int       // failed reports in a row
}

// runReachSender sends p's results until ctx is done or the panel shows it
// takes no reports (404).
func (a *App) runReachSender(ctx context.Context, key string, p Profile, c *reachCollector) {
	w := &a.mikanWatch
	api, err := newMikanAPI(p.URL)
	if err != nil {
		code, _, _ := mikanFailure(err)
		a.appendRuntimeDiag(mikanDiagReach, code)
		w.setOffUntilFetch(mikanFeatureReach, key, w.clockNow(), mikanBodyStampOf(c.dir))
		return
	}
	s := &reachSender{a: a, key: key, p: p, c: c, api: api, clock: w.clockOf()}
	a.reachRefreshIndex(c)
	for s.next(ctx) {
	}
}

// next waits for the next report and sends it; false once the task is over.
func (s *reachSender) next(ctx context.Context) bool {
	due, ok := s.c.dueAt(s.nextAt)
	if !ok {
		select {
		case <-ctx.Done():
			return false
		case <-s.c.wake:
			return true
		}
	}
	if wait := due.Sub(s.clock.Now()); wait > 0 {
		return s.clock.Sleep(ctx, wait, s.c.wake)
	}
	return s.send(ctx)
}

// send reports what waits; false once the task is over.
func (s *reachSender) send(ctx context.Context) bool {
	s.a.reachRefreshIndex(s.c)
	history := s.a.reachCoreHistory(ctx)
	readAt := s.clock.Now()
	batch := s.c.batch(readAt, history)
	if len(batch) == 0 {
		// Every result was too old, or of a server no longer dialed as it was
		// checked, or by a profile the core no longer runs.
		return true
	}
	ans, err := s.api.Reach(ctx, batch.report())
	if ctx.Err() != nil {
		return false
	}
	if err != nil {
		return s.failed(batch, readAt, err)
	}
	s.answered(batch, readAt, ans)
	return true
}

// answered takes the panel's answer: what was sent is done, the next report
// waits as long as the panel asked, and a profile the panel found stale is
// fetched again. A routine answer is not logged: one comes every quarter of an
// hour and would crowd the other diagnostics out of their ring.
func (s *reachSender) answered(batch reachBatch, readAt time.Time, ans *mikanapi.ReachAnswer) {
	s.fails = 0
	s.c.settle(batch, readAt)
	s.nextAt = s.clock.Now().Add(max(mikanNextWait(ans.Next, reachMaxNext), reachMinNext))
	if ans.Stale > 0 {
		s.applyStale(len(batch), ans.Stale)
	}
}

// applyStale fetches the subscription again after an answer found the app's
// profile older than the panel's (stale of sent results), paced by
// claimStaleApply.
func (s *reachSender) applyStale(sent, stale int) {
	w := &s.a.mikanWatch
	if !w.claimStaleApply(s.clock.Now()) {
		return
	}
	err := s.a.mikanApply(s.p.ID)
	w.markApply(s.clock.Now())
	outcome := "applied"
	if err != nil {
		outcome = "apply_failed"
	}
	s.a.appendRuntimeDiag(mikanDiagReach, fmt.Sprintf("stale %d of %d: %s", stale, sent, outcome))
}

// failed takes a report the panel did not answer or refused; false once the
// task is over (404: no reports here for this subscription).
func (s *reachSender) failed(batch reachBatch, readAt time.Time, err error) bool {
	code, _, _ := mikanFailure(err)
	s.a.appendRuntimeDiag(mikanDiagReach, code)
	now := s.clock.Now()
	e := mikanapi.AsError(err)
	wait, asked := mikanAskedToWait(err)
	switch {
	case mikanapi.IsNotFound(err):
		s.stop(now)
		return false
	case asked:
		// The same report goes again once the panel or the edge said (a
		// mikan-sub edge passes a few reports at once).
		s.nextAt = now.Add(mikanRetryWait(wait, reachMinNext))
	case e != nil && (e.Status == http.StatusBadRequest || e.Status == http.StatusRequestEntityTooLarge):
		// The panel will not take this batch as it is: it goes. A 400 of a
		// well-formed batch is its profile_at past the panel's clock (the
		// device's own, the answer having had no Date), which the next batch
		// of the same profile repeats: it waits as after a failure.
		s.c.settle(batch, readAt)
		fallthrough
	default:
		s.backOff(now)
	}
	return true
}

// backOff makes the next report wait after a failure, longer each time in a
// row.
func (s *reachSender) backOff(now time.Time) {
	s.fails++
	s.nextAt = now.Add(mikanBackoff(s.fails, reachBackoff, reachBackoffMax, rand.Float64()))
}

// stop ends the reports of the subscription after a 404: the panel or the edge
// has no reports API (older than 0.5.2.1), or the admin turned reports off.
// What waits goes, and no report is sent before mikanOffFor passed and the
// subscription was fetched again (a newer panel or edge comes with a profile
// update), or the app starts again.
func (s *reachSender) stop(now time.Time) {
	s.c.drop()
	s.a.mikanWatch.setOffUntilFetch(mikanFeatureReach, s.key, now, mikanBodyStampOf(s.c.dir))
	// The supervisor stops the core-log reader and forgets the collector.
	s.a.mikanStateChanged()
}
