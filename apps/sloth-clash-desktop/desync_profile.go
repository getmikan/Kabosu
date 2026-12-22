package main

import "runtime"

// Desync settings belong to a profile (Profile.Desync): turning Desync off,
// or choosing what it covers, on one profile leaves the others alone. The
// active profile's settings drive the runtime config and the calibration.
//
// prefsCurrent.Desync is their in-memory copy for the readers that work
// without an App (the calibration controller, the cache pruning):
// syncActiveDesyncLocked refreshes it whenever the active profile or its
// settings change. It is never written to prefs.json.

// defaultDesyncSettings is what a profile that never had its Desync settings
// changed uses: YouTube, plus Discord where its method works. Desync itself
// is off (a Desync-only profile is always on, see profileDesyncSettings).
func defaultDesyncSettings() DesyncSettings {
	return DesyncSettings{YouTube: true, Discord: runtime.GOOS == "windows"}
}

// profileDesyncSettings is p's effective Desync settings: the stored ones
// (the defaults when none were stored) with a sanitized custom list. A
// Desync-only profile has nothing but Desync routes, so for it Desync is
// always on, whatever was stored. On a subscription profile the operator's
// policy applies (desync_provider.go): "deny" keeps Desync off, "on" turns it
// on with the defaults until the user changes the settings.
func profileDesyncSettings(p Profile) DesyncSettings {
	s := defaultDesyncSettings()
	if p.Desync != nil {
		s = *p.Desync
	} else if p.DesyncProviderMode == desyncProviderOn && !profileIsDesyncOnly(p) {
		s.Enabled = true
	}
	s = effectiveDesyncSettings(s)
	if profileIsDesyncOnly(p) {
		s.Enabled = true
		s.Custom = withoutVPNRules(s.Custom)
	} else if p.DesyncProviderMode == desyncProviderDeny {
		s.Enabled = false // the operator forbids it
	}
	return s
}

// desyncOtherProfileKeys is the cache keys (DesyncCustomEntry.key) of the
// calibrated entries of every profile but the active one. The cache keeps their
// winners, so switching back to a profile does not search again. Guarded by
// prefsMu, refreshed with prefsCurrent.Desync.
var desyncOtherProfileKeys map[string]bool

// syncActiveDesyncLocked copies the active profile's effective Desync
// settings into prefsCurrent.Desync (the defaults, off, without an active
// profile). Caller holds a.mu (read or write); takes prefsMu.
func (a *App) syncActiveDesyncLocked() {
	active := defaultDesyncSettings()
	others := map[string]bool{}
	idx := a.activeProfileIndexLocked()
	for i, p := range a.profiles {
		if i == idx {
			active = profileDesyncSettings(p)
			continue
		}
		if p.Desync != nil {
			for _, e := range sanitizeDesyncCustom(p.Desync.Custom) {
				if e.calibrated() {
					others[e.key()] = true
				}
			}
		}
	}
	prefsMu.Lock()
	prefsCurrent.Desync = active
	desyncOtherProfileKeys = others
	prefsMu.Unlock()
}
