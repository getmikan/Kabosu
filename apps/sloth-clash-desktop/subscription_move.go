package main

import (
	"bytes"
	"net/url"
	"strings"

	wailsrt "github.com/wailsapp/wails/v2/pkg/runtime"
)

// An operator can move a subscription to another address, so a domain change
// does not need a new link sent to every user (the same headers Mikan for
// Android and ClashFest read):
//
//   - X-Subscription-Url: the subscription lives here now. A refresh that gets
//     it fetches the new address once, headers and body, and only then changes
//     the profile's URL. If that fails, the refresh goes on with the current
//     address and the next one tries again.
//   - X-Subscription-Fallback-Url: a spare address, remembered from the last
//     good answer. When the main address gives no answer (network, TLS, a
//     server error) or a web page (a parked domain), a refresh tries the spare
//     one; if that works, it becomes the profile's URL.
//
// Both only from an https subscription (parseSubscriptionPanel reads no panel
// headers over plain http) and only to an https address. The new address gets
// the same request headers as the old one, the device ones included.
const (
	subscriptionMoveHeader     = "X-Subscription-Url"
	subscriptionFallbackHeader = "X-Subscription-Fallback-Url"
)

// subscriptionAddress returns a usable https address from a header value, or "".
func subscriptionAddress(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 2048 || strings.ContainsAny(v, " \t\r\n") {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return v
}

func sameSubscriptionURL(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

// subscriptionFallbackWorthy reports whether a failed answer of the main
// address should send the refresh to the spare one: no answer at all, or an
// error page. An answer about the account (refused, payment, gone, too many
// requests) would be the same from any address.
func subscriptionFallbackWorthy(peek SubscriptionPeek) bool {
	switch peek.HTTPStatus {
	case 401, 402, 403, 410, 429:
		return false
	}
	return true
}

// subscriptionDown reports whether the main address's answer sends a refresh
// to the spare one: a failure worth it (subscriptionFallbackWorthy), or a web
// page in place of the subscription, which is what a parked domain answers.
func subscriptionDown(peek SubscriptionPeek, err error) bool {
	if err != nil {
		return subscriptionFallbackWorthy(peek)
	}
	return peek.WebPage
}

// looksLikeWebPage reports whether a body starts as HTML does. No subscription
// format opens with "<": YAML, JSON, base64 and share links never do.
func looksLikeWebPage(head []byte) bool {
	head = bytes.TrimLeft(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")), " \t\r\n")
	return len(head) > 0 && head[0] == '<'
}

// subscriptionFallbackOf is the spare address the profile's last good answer
// named, unless it is the profile's own.
func subscriptionFallbackOf(p Profile) string {
	panel := profilePanel(p)
	if panel == nil || panel.FallbackURL == "" || sameSubscriptionURL(panel.FallbackURL, p.URL) {
		return ""
	}
	return panel.FallbackURL
}

// subscriptionMoveOf is the new address a successful answer from subURL names,
// or "" when it names none or the same one.
func subscriptionMoveOf(peek SubscriptionPeek, subURL string) string {
	if peek.Panel == nil || peek.Panel.MoveTo == "" || sameSubscriptionURL(peek.Panel.MoveTo, subURL) {
		return ""
	}
	return peek.Panel.MoveTo
}

// Auto-connect values of X-Auto-Connect, as parseAutoConnect keeps them.
const (
	autoConnectNone   = "none"
	autoConnectBoot   = "boot"
	autoConnectOpen   = "open"
	autoConnectAlways = "boot,open"
)

// parseAutoConnect reads X-Auto-Connect: a list of boot (the device starts)
// and open (the app opens), or always / none, as Mikan for Android reads it.
// "" when absent or unknown. Kabosu has one switch for both, "Auto-connect on
// startup", so any of them turns its default on until the user flips it.
func parseAutoConnect(raw string) string {
	var boot, open, all bool
	for _, token := range strings.FieldsFunc(strings.ToLower(brandRawValue(raw)), func(r rune) bool {
		return r == ',' || r == ';' || r == ' '
	}) {
		switch token {
		case "none", "off", "false", "0", "no":
			return autoConnectNone
		case "always", "both", "true", "1", "yes", "on":
			all = true
		case "boot":
			boot = true
		case "open":
			open = true
		}
	}
	switch {
	case all || boot && open:
		return autoConnectAlways
	case boot:
		return autoConnectBoot
	case open:
		return autoConnectOpen
	}
	return ""
}

// subscriptionMovedEvent tells the UI that a refresh moved a profile to the
// address its operator named; only the host is shown, never the link.
type subscriptionMovedEvent struct {
	Name string `json:"name"`
	Host string `json:"host"`
}

func (a *App) emitSubscriptionMoved(e subscriptionMovedEvent) {
	if a.ctx == nil {
		return
	}
	wailsrt.EventsEmit(a.ctx, "subscription:moved", e)
}
