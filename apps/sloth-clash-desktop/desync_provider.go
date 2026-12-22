package main

import (
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------------------
// Operator control of Desync on a subscription profile.
//
// Mixing Desync into a subscription changes how its services leave the
// machine and can break the provider's setup, so the operator of an HTTPS
// subscription can steer it with a response header, the same one MikanApp
// reads:
//
//	X-Desync: allow   the user decides (the same as no header)
//	X-Desync: on      Desync is on, with the default services, until the user
//	                  changes the profile's Desync settings
//	X-Desync: deny    Desync stays off and enabling it is refused
//
// Without X-Desync, Sloth Clash's desktop header is honoured too, so a panel
// set up for it keeps working:
//
//	X-Desync-Desktop-Mode: off    switch Desync off once (when the value
//	                              changes); the user may switch it on again
//	X-Desync-Desktop-Mode: deny   as X-Desync: deny
//
// Any other value is ignored. The profile stores the last mode it applied, so
// a refresh with the same value changes nothing; a response without either
// header clears the stored mode, which lifts a deny. Like branding, the
// headers are honoured only when the subscription URL is HTTPS.
// ---------------------------------------------------------------------------

const (
	desyncProviderHeader       = "X-Desync"
	desyncProviderLegacyHeader = "X-Desync-Desktop-Mode"
	desyncProviderAllow        = "allow"
	desyncProviderOn           = "on"
	desyncProviderOff          = "off"
	desyncProviderDeny         = "deny"
)

// errDesyncProviderDenied: the active profile's operator forbids Desync.
var errDesyncProviderDenied = desyncErr("provider_denied")

// parseDesyncProviderMode reads the operator mode of a subscription response:
// "allow", "on", "off", "deny", or "" (absent, unknown, or not an HTTPS
// subscription).
func parseDesyncProviderMode(subURL string, get func(string) string) string {
	u, err := url.Parse(strings.TrimSpace(subURL))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || get == nil {
		return ""
	}
	switch v := strings.ToLower(strings.TrimSpace(get(desyncProviderHeader))); v {
	case desyncProviderAllow, desyncProviderOn, desyncProviderDeny:
		return v
	}
	switch v := strings.ToLower(strings.TrimSpace(get(desyncProviderLegacyHeader))); v {
	case desyncProviderOff, desyncProviderDeny:
		return v
	}
	return ""
}

// applyDesyncProviderMode is the transition from the stored mode to next. It
// reports whether the stored mode changes; a change to off or deny switches
// stored settings that are on off and keeps the selection. nil settings
// (never changed: the defaults, which follow the mode) stay nil.
func applyDesyncProviderMode(settings *DesyncSettings, stored, next string) (*DesyncSettings, bool) {
	if stored == next {
		return settings, false
	}
	if (next == desyncProviderOff || next == desyncProviderDeny) && settings != nil && settings.Enabled {
		off := *settings
		off.Enabled = false
		return &off, true
	}
	return settings, true
}

// profileTakesDesyncProvider: only subscription profiles have an operator.
func profileTakesDesyncProvider(p Profile) bool {
	return strings.TrimSpace(p.URL) != "" && !profileIsDesyncOnly(p)
}

// desyncProviderRecorder is the App that receives the operator mode of every
// successful subscription fetch. Set in startup; nil (tests, before startup)
// drops them.
var desyncProviderRecorder atomic.Pointer[App]

// recordDesyncProviderHeaders applies the operator mode of a subscription
// response fetched into dataDir to the profile it belongs to.
func recordDesyncProviderHeaders(dataDir, subURL string, hdr http.Header) {
	if a := desyncProviderRecorder.Load(); a != nil && hdr != nil {
		a.recordDesyncProviderMode(dataDir, parseDesyncProviderMode(subURL, hdr.Get))
	}
}

// recordDesyncProviderMode applies a refresh's operator mode to the profile
// whose runtime directory is dataDir. When that changes whether Desync runs
// on the active profile, the running configuration is regenerated.
func (a *App) recordDesyncProviderMode(dataDir, mode string) {
	root, err := slothDataRoot()
	if err != nil || strings.TrimSpace(dataDir) == "" {
		return
	}
	dataDir = filepath.Clean(dataDir)
	a.mu.Lock()
	idx := -1
	for i, p := range a.profiles {
		if filepath.Join(root, "runtime", p.ID) == dataDir {
			idx = i
			break
		}
	}
	if idx < 0 || !profileTakesDesyncProvider(a.profiles[idx]) {
		a.mu.Unlock()
		return
	}
	prev := a.profiles[idx]
	settings, changed := applyDesyncProviderMode(prev.Desync, prev.DesyncProviderMode, mode)
	if !changed {
		a.mu.Unlock()
		return
	}
	a.profiles[idx].Desync = settings
	a.profiles[idx].DesyncProviderMode = mode
	a.state.Profile.Profiles = a.profiles
	if err := a.persistProfilesLocked(); err != nil {
		a.profiles[idx] = prev
		a.state.Profile.Profiles = a.profiles
		a.mu.Unlock()
		debugLog("desync", "DP-1", "desync_provider.go:recordDesyncProviderMode",
			"failed to persist the provider mode", map[string]any{"error": err.Error()})
		return
	}
	active := idx == a.activeProfileIndexLocked()
	toggled := profileDesyncSettings(prev).Enabled != profileDesyncSettings(a.profiles[idx]).Enabled
	if active {
		a.syncActiveDesyncLocked()
	}
	a.state.UpdatedAt = time.Now().Unix()
	a.mu.Unlock()
	a.appendRuntimeDiag("desync.provider", "mode="+desyncProviderModeLabel(mode))
	if active && toggled {
		a.desyncCtl.invalidate()
		a.triggerRuntimeReloadForPrefs()
	}
	a.emitAppStateChanged()
}

func desyncProviderModeLabel(mode string) string {
	if mode == "" {
		return "none"
	}
	return mode
}

// activeDesyncProviderModeLocked is the active profile's stored operator
// mode.
func (a *App) activeDesyncProviderModeLocked() string {
	if idx := a.activeProfileIndexLocked(); idx >= 0 {
		return a.profiles[idx].DesyncProviderMode
	}
	return ""
}

// desyncImportSelectionLocked is the Desync a subscription added with
// "Connect Desync" starts with: the user's Desync-only selection when they
// have one with something selected (they already chose what Desync covers),
// otherwise the defaults; switched on. Callers hold a.mu.
func (a *App) desyncImportSelectionLocked() DesyncSettings {
	for _, p := range a.profiles {
		if !profileIsDesyncOnly(p) {
			continue
		}
		s := profileDesyncSettings(p)
		if desyncHasSelection(s) {
			s.Custom = append([]DesyncCustomEntry(nil), s.Custom...)
			s.Enabled = true
			return s
		}
	}
	s := defaultDesyncSettings()
	s.Enabled = true
	return s
}

// desyncImportRunnable checks a "Connect Desync" selection the way
// SetDesyncSettings checks a switch-on; false leaves the new profile's Desync
// as its operator mode makes it.
func desyncImportRunnable(s DesyncSettings) (DesyncSettings, bool) {
	if !desyncHasSelection(s) {
		return s, false
	}
	if _, err := validateDesyncSettings(s, runtime.GOOS, desyncCoreSupported()); err != nil {
		return s, false
	}
	if s.DiscordUDP && !desyncUDPCoreSupported() {
		return s, false
	}
	return s, true
}
