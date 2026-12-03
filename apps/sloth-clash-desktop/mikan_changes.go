package main

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/url"
	"strings"
	"time"

	"SlothClashDesktop/mikanapi"
)

// GET app/changes (mikan #303, item 5): while connected, Kabosu asks the
// subscription's panel whether the servers of its profile changed since the
// version the running config was built from, each request held by the panel up
// to mikanapi.MaxWait for a change. On a change it applies the subscription at
// once, the app's own way (mikanApply), instead of at the next update.

const (
	mikanChangesGap        = 2 * time.Second  // between the starts of two requests, whatever next says
	mikanChangesMaxNext    = 15 * time.Minute // the longest wait an answer's next may ask (the panel asks 0 or 30 s)
	mikanChangesRetryFloor = 30 * time.Second // the shortest wait after a 429
	mikanChangesBackoff    = 30 * time.Second // the first wait after a failure, doubled each time
	mikanChangesBackoffMax = 15 * time.Minute
)

// errMikanNotApplied: the refresh returned, but no newer body with a version
// came: it failed quietly, the panel stopped naming versions, or the body came
// with the very version the panel had just called changed (then asking again at
// once would only fetch it again).
var errMikanNotApplied = errors.New("mikan changes: no newer subscription body came")

// mikanChanges is one run of the long-poll for a profile.
type mikanChanges struct {
	a       *App
	p       Profile
	key     string
	dir     string // p's runtime dir
	api     mikanapi.API
	clock   mikanClock
	format  string    // the link's ?format=: the panel compares the profile this fetch gets
	since   string    // the version asked about; "" for none, which the panel answers as a change
	applied string    // appliedMikanConn when since was last taken from it
	started time.Time // when the last request began
	fails   int       // failures in a row
}

// runMikanChanges asks about the changes of p's subscription until ctx is done
// or the panel shows it has no such endpoint (404).
func (a *App) runMikanChanges(ctx context.Context, p Profile, dir string) {
	since, versioned := mikanChangesSince(p)
	if !versioned {
		// The panel named no version: nothing to ask about. The supervisor
		// looks again once a fetch brings one.
		return
	}
	w := &a.mikanWatch
	api, err := newMikanAPI(p.URL)
	if err != nil {
		code, _, _ := mikanFailure(err)
		a.appendRuntimeDiag(mikanDiagChanges, code)
		w.setOff(mikanFeatureChanges, mikanKey(p), w.clockNow())
		return
	}
	c := &mikanChanges{a: a, p: p, key: mikanKey(p), dir: dir, api: api, clock: w.clockOf(), format: mikanLinkFormat(p.URL), since: since, applied: since}
	for c.step(ctx) {
	}
}

// mikanChangesSince is the version GET app/changes starts from: the running
// config's (config.conn). versioned reports that the panel names versions at
// all: of the running config, the cached body or the last fetch. With versioned
// and since "" the running config's version is not known (it was built from a
// body that came without one, or while a refresh rewrote the cache): the
// cached body may be newer than what runs, so the question goes without a
// version, the panel answers it as a change, and the apply that follows builds
// the config again with one.
func mikanChangesSince(p Profile) (since string, versioned bool) {
	if applied := appliedMikanConn(p); applied != "" {
		return applied, true
	}
	if cachedMikanConn(p) != "" {
		return "", true
	}
	m := profilePanel(p)
	return "", m != nil && m.MikanConn != ""
}

// mikanLinkFormat is the ?format= of a subscription link, "" without one.
func mikanLinkFormat(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	return u.Query().Get("format")
}

// step asks the panel once and waits as its answer says; false once the run is
// over.
func (c *mikanChanges) step(ctx context.Context) bool {
	c.adoptApplied()
	if !c.pace(ctx) {
		return false
	}
	ans, err := c.api.Changes(ctx, mikanapi.ChangesQuery{Since: c.since, Wait: mikanapi.MaxWait, Format: c.format})
	if ctx.Err() != nil {
		return false
	}
	if err != nil {
		return c.failed(ctx, err)
	}
	if ans.Changed {
		if err := c.applyChange(ctx); err != nil {
			return c.applyFailed(ctx, err)
		}
	} else if ans.Version != "" {
		c.since = ans.Version
	}
	c.fails = 0
	return c.clock.Sleep(ctx, mikanNextWait(ans.Next, mikanChangesMaxNext), nil)
}

// adoptApplied takes the running config's version as since once it moved: the
// config was built again (a manual refresh, an update, a reconnect), and that
// is what the app runs now.
func (c *mikanChanges) adoptApplied() {
	if cur := appliedMikanConn(c.p); cur != "" && cur != c.applied {
		c.since, c.applied = cur, cur
	}
}

// pace keeps mikanChangesGap between the starts of two requests.
func (c *mikanChanges) pace(ctx context.Context) bool {
	if !c.started.IsZero() {
		if wait := c.started.Add(mikanChangesGap).Sub(c.clock.Now()); wait > 0 && !c.clock.Sleep(ctx, wait, nil) {
			return false
		}
	}
	c.started = c.clock.Now()
	return true
}

// applyChange applies the changed subscription, at least mikanApplyGap after
// the last apply. since becomes the version of the body that came: what the
// reconnect runs, never the answer's (the panel's, which the app may not get).
func (c *mikanChanges) applyChange(ctx context.Context) error {
	w := &c.a.mikanWatch
	if wait := w.applyWait(c.clock.Now()); wait > 0 && !c.clock.Sleep(ctx, wait, nil) {
		return ctx.Err()
	}
	before := mikanBodyStampOf(c.dir)
	w.markApply(c.clock.Now())
	err := c.a.mikanApply(c.p.ID)
	w.markApply(c.clock.Now())
	if err != nil {
		return err
	}
	cached := cachedMikanConn(c.p)
	if cached == "" || cached == c.since || mikanBodyStampOf(c.dir) == before {
		return errMikanNotApplied
	}
	c.since = cached
	c.a.appendRuntimeDiag(mikanDiagChanges, "applied")
	return nil
}

// applyFailed backs off after an apply that brought nothing; since stays, so the
// next answer asks for the change again. Only a code is logged: the refresh's
// error may hold the subscription link.
func (c *mikanChanges) applyFailed(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	code := "apply_failed"
	if errors.Is(err, errMikanNotApplied) {
		code = "not_applied"
	}
	c.a.appendRuntimeDiag(mikanDiagChanges, code)
	return c.backOff(ctx)
}

// failed waits after a refused or unanswered request; false once the run is
// over (404: the panel has no GET app/changes for this subscription).
func (c *mikanChanges) failed(ctx context.Context, err error) bool {
	code, _, _ := mikanFailure(err)
	c.a.appendRuntimeDiag(mikanDiagChanges, code)
	if mikanapi.IsNotFound(err) {
		c.a.mikanWatch.setOff(mikanFeatureChanges, c.key, c.clock.Now())
		return false
	}
	if retryAfter, ok := mikanAskedToWait(err); ok {
		return c.clock.Sleep(ctx, mikanRetryWait(retryAfter, mikanChangesRetryFloor), nil)
	}
	return c.backOff(ctx)
}

func (c *mikanChanges) backOff(ctx context.Context) bool {
	c.fails++
	return c.clock.Sleep(ctx, mikanBackoff(c.fails, mikanChangesBackoff, mikanChangesBackoffMax, rand.Float64()), nil)
}
