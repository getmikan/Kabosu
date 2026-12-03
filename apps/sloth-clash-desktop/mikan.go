package main

import (
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"SlothClashDesktop/mikanapi"
)

// ---------------------------------------------------------------------------
// The mikan panel's own app features (mikan #303, #304), shared by:
//
//   mikan_account.go, mikan_devices.go, mikan_report*.go, mikan_redact.go
//       the Account screen: the account, the devices, problem reports;
//   mikan_watch.go, mikan_changes.go, mikan_reach*.go
//       the background work: connection changes and reach reports.
//
// A subscription is a mikan panel's when its fetch carried X-Mikan-* headers
// (SubscriptionPanel.Mikan). Only such a subscription's panel is ever asked,
// only through mikanapi, and only over https (the link's token is the bearer).
// ---------------------------------------------------------------------------

// mikanHTTP is the one client of the panels' app endpoints. Its connections are
// kept between calls: the changes long-poll comes back every few seconds, and a
// new TLS handshake each time would cost more than the question.
var mikanHTTP = &http.Client{Transport: newMikanTransport()}

func newMikanTransport() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 2
	t.IdleConnTimeout = 90 * time.Second
	return t
}

// newMikanAPI makes the client of a subscription link's panel. Tests put a fake
// in its place (and put the real one back with t.Cleanup).
var newMikanAPI = func(subscriptionURL string) (mikanapi.API, error) {
	return mikanapi.New(subscriptionURL, mikanHTTP, applyMikanAppHeaders)
}

// applyMikanAppHeaders gives an app endpoint request the headers of the
// subscription fetch: the panel recognizes the device by them (X-Hwid, when the
// user lets it be sent) and rebuilds that very profile (User-Agent, features).
func applyMikanAppHeaders(req *http.Request) {
	req.Header.Set("User-Agent", subscriptionUserAgentCurrent())
	applySubscriptionIdentityHeaders(req)
}

// profileIsMikan reports whether p's subscription comes from a mikan panel: its
// last fetch carried X-Mikan-* headers, or, saved before Kabosu looked for them,
// the panel's server groups.
func profileIsMikan(p Profile) bool {
	if p.Type != "subscription" || strings.TrimSpace(p.URL) == "" {
		return false
	}
	m := profilePanel(p)
	return m != nil && (m.Mikan || m.Groups != nil)
}

// activeMikanProfile returns the active profile when its subscription is a
// mikan panel's.
func (a *App) activeMikanProfile() (Profile, bool) {
	a.mu.RLock()
	id := strings.TrimSpace(a.state.Profile.ActiveProfileID)
	var p Profile
	found := false
	for _, x := range a.profiles {
		if x.ID == id {
			p, found = x, true
			break
		}
	}
	a.mu.RUnlock()
	if !found || !profileIsMikan(p) {
		return Profile{}, false
	}
	return p, true
}

// mikanKey keys what the app keeps of a subscription's panel: a profile whose
// link changed is another subscription, so nothing learnt of the old one
// carries over.
func mikanKey(p Profile) string { return p.ID + "\n" + p.URL }

// appliedMikanConn is the connections' version of the body p's runtime config
// was last built from (config.conn); "" when unknown. GET app/changes asks
// about this one: Connect builds from the cached body and fetches the next one
// meanwhile, so the cached body's version may already be newer.
func appliedMikanConn(p Profile) string {
	root, err := slothDataRoot()
	if err != nil {
		return ""
	}
	return readMikanConnFile(appliedConnPath(filepath.Join(root, "runtime", p.ID)))
}

// cachedMikanConn is the connections' version of p's cached subscription body
// (subscription.cache.conn): the one a reload now applies.
func cachedMikanConn(p Profile) string {
	root, err := slothDataRoot()
	if err != nil {
		return ""
	}
	return readMikanConnFile(subscriptionConnCachePath(filepath.Join(root, "runtime", p.ID)))
}

// sameURLHost reports whether two links name the same host and port: a request
// to the subscription's host carries X-Mikan-App, one anywhere else does not.
func sameURLHost(a, b string) bool {
	ua, err := url.Parse(strings.TrimSpace(a))
	if err != nil || ua.Host == "" {
		return false
	}
	ub, err := url.Parse(strings.TrimSpace(b))
	if err != nil || ub.Host == "" {
		return false
	}
	return strings.EqualFold(ua.Host, ub.Host)
}

// The app's own codes of a failed panel call (MikanActionResult.Code,
// MikanAccount.Error), next to the panel's (mikanapi.Code*).
const (
	mikanCodeNotMikan     = "not_mikan"     // no active subscription of a mikan panel
	mikanCodeNotSupported = "not_supported" // 404: the panel, or this device on it, has no such thing
	mikanCodeOffline      = "offline"       // the panel did not answer
	mikanCodeFailed       = "failed"        // anything else
)

// mikanFailure reads a panel call's error for the screen: a code, the seconds to
// wait before trying again and when an unbind is allowed again (unix seconds).
func mikanFailure(err error) (code string, retryAfter int, after int64) {
	if err == nil {
		return "", 0, 0
	}
	if e := mikanapi.AsError(err); e != nil {
		retryAfter = int((e.RetryAfter + time.Second - 1) / time.Second)
		if !e.UnbindAfter.IsZero() {
			after = e.UnbindAfter.Unix()
		}
		switch {
		case e.Status == http.StatusNotFound:
			return mikanCodeNotSupported, 0, 0
		case e.Code != "":
			return e.Code, retryAfter, after
		case e.Status == http.StatusTooManyRequests:
			return mikanapi.CodeTooManyRequests, retryAfter, after
		}
		return mikanCodeFailed, retryAfter, after
	}
	switch {
	case errors.Is(err, mikanapi.ErrTooLarge):
		return mikanapi.CodeTooLarge, 0, 0
	case errors.Is(err, mikanapi.ErrNotHTTPS):
		return mikanCodeNotSupported, 0, 0
	case errors.Is(err, mikanapi.ErrUnreachable):
		return mikanCodeOffline, 0, 0
	}
	return mikanCodeFailed, 0, 0
}
