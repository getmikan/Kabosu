package main

import (
	"context"
	"sync"
	"time"

	"SlothClashDesktop/mikanapi"
)

// The Account screen (mikan #303): the active subscription's account as its
// mikan panel tells it (GET app/state), the devices and the problem reports.

// MikanAccount is what the Account screen shows of the active profile's mikan
// panel. The screen and its navigation item are hidden unless Mikan and
// Available are both true.
type MikanAccount struct {
	ProfileID string `json:"profileId,omitempty"`
	// Mikan: the active profile's subscription comes from a mikan panel (its
	// fetch carried X-Mikan-* headers). Without it nothing else is set.
	Mikan bool `json:"mikan"`
	// Available: the panel answered GET app/state. False with Mikan when the
	// panel is older than the app endpoints (404) or has not answered yet.
	Available bool `json:"available"`
	// State is the panel's answer, its renew link checked (brandCleanURL); the
	// last good one while a newer read fails.
	State *mikanapi.State `json:"state,omitempty"`
	// FetchedAt is when State was read, unix seconds.
	FetchedAt int64 `json:"fetchedAt,omitempty"`
	// HwidOff: the user does not send X-Hwid, so the panel cannot tell this
	// device: no "this device" mark, reports without a device.
	HwidOff bool `json:"hwidOff,omitempty"`
	// Error is why the last read failed, a code as MikanActionResult.Code.
	Error string `json:"error,omitempty"`
	// RetryAfter is how many seconds the panel asked to wait (too_many_requests).
	RetryAfter int `json:"retryAfter,omitempty"`
}

// MikanActionResult is the outcome of an action on the panel: unbinding a
// device, sending a problem report.
type MikanActionResult struct {
	OK bool `json:"ok"`
	// Code says why not: the panel's (mikanapi.Code*: unbind_cooldown,
	// unbind_off, reports_off, report_empty, report_later, too_large,
	// too_many_requests) or the app's own (mikanCode*: not_mikan,
	// not_supported, offline, failed).
	Code string `json:"code,omitempty"`
	// RetryAfter is how many seconds to wait (too_many_requests, report_later).
	RetryAfter int `json:"retryAfter,omitempty"`
	// After is when unbinding is allowed again, unix seconds (unbind_cooldown).
	After int64 `json:"after,omitempty"`
	// ReportID is the panel's id of a stored problem report.
	ReportID int64 `json:"reportId,omitempty"`
	// Account is the account read again after the action (an unbind changes the
	// list); nil when it was not read.
	Account *MikanAccount `json:"account,omitempty"`
}

const (
	// mikanAccountFresh is how long a read answers again without asking the
	// panel: the navigation, the screen and the report button ask at once,
	// and the panel lets a subscription ask 20 times a minute.
	mikanAccountFresh = 60 * time.Second
	// mikanAccountMissingFor is how long a panel that answered 404 (older than
	// the app endpoints) is not asked again unless the user refreshes.
	mikanAccountMissingFor = 30 * time.Minute
	// mikanAccountDefaultWait is the wait after a 429 that named none.
	mikanAccountDefaultWait = 60 * time.Second
)

// mikanAccountCache is what the Account screen keeps of the active
// subscription's panel (keyed by mikanKey), in memory only: the account is
// personal data and never goes to disk. mu guards the map, never a panel call.
type mikanAccountCache struct {
	mu      sync.Mutex
	entries map[string]*mikanAccountEntry
	// now is the clock; nil means time.Now (tests move it).
	now func() time.Time
	// shown is the logs the last problem report preview showed.
	shown mikanReportShown
	// reportWait is when the next problem report may go.
	reportWait mikanReportWait
}

// mikanAccountEntry is what is known of one subscription's panel.
type mikanAccountEntry struct {
	state     *mikanapi.State // the last good read; nil: none, or forgotten on a 404
	fetchedAt time.Time
	missingAt time.Time // when the panel answered 404
	waitUntil time.Time // a 429 asked not to ask before then
	code      string    // why the last read failed; "" after a good one
	flight    *mikanAccountFlight
}

// mikanAccountFlight is a read in progress: the callers of its key wait for it
// instead of asking the panel again.
type mikanAccountFlight struct {
	done chan struct{}
	acc  MikanAccount
}

// GetMikanAccount is the Account screen's view of the active profile's mikan
// panel. refresh asks the panel now; otherwise a fresh enough answer is reused.
func (a *App) GetMikanAccount(refresh bool) MikanAccount {
	p, ok := a.activeMikanProfile()
	if !ok {
		return MikanAccount{}
	}
	acc := a.mikanAccountRead(p, refresh)
	acc.HwidOff = !currentDesktopPrefs().Privacy.IsHwidEnabled()
	return acc
}

// mikanAccountRead answers from what is kept when the rules allow it, else asks
// the panel once for every caller of p's key. A refresh does not take the read
// that was under way when it came: that read may have started before an
// unbind, so it waits for it and takes the next one.
func (a *App) mikanAccountRead(p Profile, refresh bool) MikanAccount {
	c := &a.mikanAccounts
	key := mikanKey(p)
	takeUnderWay := !refresh
	for {
		c.mu.Lock()
		e := c.entryLocked(key)
		if acc, ok := e.keptLocked(p.ID, refresh, c.clock()); ok {
			c.mu.Unlock()
			return acc
		}
		f := e.flight
		if f == nil {
			f = &mikanAccountFlight{done: make(chan struct{})}
			e.flight = f
			c.mu.Unlock()
			return a.mikanAccountFly(p, e, f)
		}
		c.mu.Unlock()
		<-f.done
		if takeUnderWay {
			return f.acc
		}
		takeUnderWay = true
	}
}

// mikanAccountFly makes the read f stands for and hands its answer to every
// caller waiting on it.
func (a *App) mikanAccountFly(p Profile, e *mikanAccountEntry, f *mikanAccountFlight) MikanAccount {
	st, err := mikanAccountAsk(p.URL)
	c := &a.mikanAccounts
	c.mu.Lock()
	acc, code := e.settleLocked(p.ID, st, err, c.clock())
	f.acc = acc
	e.flight = nil
	c.mu.Unlock()
	close(f.done)
	if code != "" {
		a.appendRuntimeDiag("mikan.account", code)
	}
	return acc
}

func (c *mikanAccountCache) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// entryLocked returns key's entry, made when missing. Every other entry without
// a read in progress goes: it belongs to another profile or to this profile's
// old link, and nothing of another subscription is kept.
func (c *mikanAccountCache) entryLocked(key string) *mikanAccountEntry {
	for k, e := range c.entries {
		if k != key && e.flight == nil {
			delete(c.entries, k)
		}
	}
	if c.entries == nil {
		c.entries = map[string]*mikanAccountEntry{}
	}
	e := c.entries[key]
	if e == nil {
		e = &mikanAccountEntry{}
		c.entries[key] = e
	}
	return e
}

// keptLocked answers without the panel when it may: inside a 429's wait
// (refresh or not), with a fresh read, or within the memory of a 404.
func (e *mikanAccountEntry) keptLocked(profileID string, refresh bool, now time.Time) (MikanAccount, bool) {
	switch {
	case now.Before(e.waitUntil):
		acc := e.accountLocked(profileID)
		acc.Error = mikanapi.CodeTooManyRequests
		acc.RetryAfter = mikanAccountSeconds(e.waitUntil.Sub(now))
		return acc, true
	case refresh:
		return MikanAccount{}, false
	case e.state != nil && now.Sub(e.fetchedAt) < mikanAccountFresh:
		return e.accountLocked(profileID), true
	case !e.missingAt.IsZero() && now.Sub(e.missingAt) < mikanAccountMissingFor:
		return MikanAccount{ProfileID: profileID, Mikan: true}, true
	}
	return MikanAccount{}, false
}

// settleLocked keeps what a read brought and returns the account to show and,
// for a failed read, its code.
func (e *mikanAccountEntry) settleLocked(profileID string, st *mikanapi.State, err error, now time.Time) (MikanAccount, string) {
	if err == nil {
		*e = mikanAccountEntry{state: st, fetchedAt: now, flight: e.flight}
		return e.accountLocked(profileID), ""
	}
	code, retryAfter, _ := mikanFailure(err)
	switch code {
	case mikanCodeNotSupported:
		// The panel has no app endpoints (or the link is not https): the
		// screen hides, and the old account goes with it.
		*e = mikanAccountEntry{missingAt: now, flight: e.flight}
		return MikanAccount{ProfileID: profileID, Mikan: true}, code
	case mikanapi.CodeTooManyRequests:
		wait := time.Duration(retryAfter) * time.Second
		if wait <= 0 {
			wait = mikanAccountDefaultWait
		}
		e.waitUntil, e.missingAt = now.Add(wait), time.Time{}
	}
	e.code = code
	acc := e.accountLocked(profileID)
	if now.Before(e.waitUntil) {
		acc.RetryAfter = mikanAccountSeconds(e.waitUntil.Sub(now))
	}
	return acc, code
}

// accountLocked is the account as kept: the last good state, if any, and why
// the last read failed.
func (e *mikanAccountEntry) accountLocked(profileID string) MikanAccount {
	acc := MikanAccount{ProfileID: profileID, Mikan: true, Available: e.state != nil, State: e.state, Error: e.code}
	if e.state != nil {
		acc.FetchedAt = e.fetchedAt.Unix()
	}
	return acc
}

// mikanAccountAsk reads the account of a subscription link's panel and keeps
// only the links the app may open outside itself.
func mikanAccountAsk(link string) (*mikanapi.State, error) {
	api, err := newMikanAPI(link)
	if err != nil {
		return nil, err
	}
	st, err := api.State(context.Background())
	if err != nil {
		return nil, err
	}
	mikanAccountCleanLinks(st)
	return st, nil
}

// mikanAccountCleanLinks drops a renew or support link the screen must not
// open: only https (no credentials), tg:// and mailto: pass, as for the
// brand's links. The renew link's via stays whatever the panel said.
func mikanAccountCleanLinks(st *mikanapi.State) {
	if st.Renew != nil {
		if u := brandCleanURL(st.Renew.URL); u != "" {
			st.Renew.URL = u
		} else {
			st.Renew = nil
		}
	}
	st.SupportURL = brandCleanURL(st.SupportURL)
}

// mikanAccountSeconds is d in whole seconds, rounded up.
func mikanAccountSeconds(d time.Duration) int {
	return int((d + time.Second - 1) / time.Second)
}
