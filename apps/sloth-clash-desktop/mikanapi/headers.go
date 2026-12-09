// Package mikanapi is the client of the endpoints a mikan panel keeps for its own apps under a
// subscription's link, /<sub_path>/<token>/app/<name> (mikan #303 and #304): the account and
// the devices (GET state), whether the servers changed (GET changes), unbinding a device,
// problem reports and reports of the servers' reach. It is the only code of the app that knows
// their paths, their JSON and their codes; the app (package main) decides when to call them.
//
// It also names the headers that mark Kabosu to the panel on every request to the
// subscription's host, the subscription fetch included.
package mikanapi

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const (
	// AppHeader names the app and its version to the panel: "kabosu/0.2.0". Kabosu sends it with
	// every request to the subscription's host, the subscription fetch included: the panel then
	// serves the profile as for Citrus (mihomo 1.19.32 or newer) whatever the User-Agent says,
	// and only a request that carries it reaches the app endpoints (a browser cannot send it from
	// another site without asking the panel first, and the panel never lets it).
	AppHeader = "X-Mikan-App"
	// FeaturesHeader lists, comma-separated, the extensions of the subscription fetch the app
	// shows.
	FeaturesHeader = "X-Mikan-Features"
	// Features is what Kabosu asks for: the server groups (X-Mikan-Groups), the connections'
	// version (ConnHeader) and the server sections (SectionsHeader).
	Features = "groups, conn, sections"
	// ConnHeader is the version of the servers a subscription fetch carries, "<n>.<16 hex>": the
	// since of GET changes.
	ConnHeader = "X-Mikan-Conn"
	// SectionsHeader is the sections the panel gathers the servers into (mikan #347), JSON v1
	// in base64: the profile has a select group for each, and its main group lists those groups
	// in place of the sections' servers. Only a fetch of the profile carries it, and only when
	// the client has servers in sections.
	SectionsHeader = "X-Mikan-Sections"
	// AppID is Kabosu in the panel's catalog of apps.
	AppID = "kabosu"
	// fallbackVersion stands in for a version the panel would refuse, so the request still
	// names the app.
	fallbackVersion = "0.0.0"
	// panelHeaderPrefix begins every header of the panel's own: an answer that carries one comes
	// from a mikan panel.
	panelHeaderPrefix = "x-mikan-"
)

// appVersion is a version as the panel takes it: a digit first, then at most 31 lowercase
// letters, digits, ".", "+" and "-" (mikan internal/sub/apps.ParseOwn).
var appVersion = regexp.MustCompile(`^[0-9][0-9a-z.+-]{0,31}$`)

// AppValue is AppHeader's value for the app's version: "kabosu/0.2.0", "kabosu/0.2.1-beta.1".
func AppValue(version string) string {
	v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(version)), "v")
	if !appVersion.MatchString(v) {
		v = fallbackVersion
	}
	return AppID + "/" + v
}

// IsPanel reports whether a subscription's answer comes from a mikan panel: it carries a header
// of the panel's own (X-Mikan-Groups, X-Mikan-Conn, ...).
func IsPanel(h http.Header) bool {
	for k := range h {
		if strings.HasPrefix(strings.ToLower(k), panelHeaderPrefix) {
			return true
		}
	}
	return false
}

// connVersion is a connections' version as the panel makes it (mikan
// internal/sub/serve.ParseConnVersion): its counter of connection changes, a clock in
// milliseconds of 13 digits today and up to 19, with no sign or leading zero; a dot; the 16
// lowercase hex of the servers' fingerprint. The app keeps the whole of it as a string and
// passes it back byte for byte.
var connVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,18})\.[0-9a-f]{16}$`)

// ConnOf returns the connections' version a subscription's answer carries; "" without one (a
// panel older than #303, an app that did not ask for "conn") or with one the panel could not
// have made, which it would take for no version at all.
func ConnOf(h http.Header) string {
	v := strings.TrimSpace(h.Get(ConnHeader))
	m := connVersion.FindStringSubmatch(v)
	if m == nil {
		return ""
	}
	// The counter is the panel's int64: 19 digits past its largest are none it made.
	if _, err := strconv.ParseInt(m[1], 10, 64); err != nil {
		return ""
	}
	return v
}
