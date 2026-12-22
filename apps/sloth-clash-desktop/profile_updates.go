package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultProfileAutoUpdateMinutes = 360
	profileAutoUpdateTick           = time.Minute
)

// RefreshProfileSubscription force-refreshes one subscription profile: provider
// metadata (Subscription-Userinfo and friends) and the cached body. Every call
// is recorded as an attempt (LastUpdateAttempt / LastUpdateError); LastUpdated
// moves only when the body was actually refreshed. If this is the active
// connected profile it reconnects so the runtime config is re-applied.
func (a *App) RefreshProfileSubscription(profileID string) (AppState, error) {
	return a.refreshProfileSubscription(profileID, true)
}

func (a *App) refreshProfileSubscription(profileID string, reconnectActive bool) (AppState, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return a.GetAppState(), errors.New("profile id is required")
	}

	var target Profile
	a.mu.RLock()
	found := false
	for _, p := range a.profiles {
		if p.ID == profileID {
			target = p
			found = true
			break
		}
	}
	a.mu.RUnlock()
	if !found {
		return a.GetAppState(), errors.New("profile not found")
	}
	if strings.TrimSpace(target.URL) == "" {
		return a.GetAppState(), errors.New("profile has no subscription url")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	subURL := target.URL
	peek, peekErr := peekSubscription(ctx, subURL)
	// movedTo is the address the profile moves to once this refresh has
	// fetched from it, headers and body (subscription_move.go).
	movedTo := ""
	if subscriptionDown(peek, peekErr) {
		if spare := subscriptionFallbackOf(target); spare != "" {
			spareCtx, spareCancel := context.WithTimeout(context.Background(), 35*time.Second)
			sparePeek, spareErr := peekSubscription(spareCtx, spare)
			spareCancel()
			fields := map[string]any{"profile": profileID, "host": hostFromSubscriptionURL(spare)}
			if spareErr != nil || sparePeek.WebPage {
				traceEvent("subscription.fallback", "fail", 0, fields)
			} else {
				traceEvent("subscription.fallback", "ok", 0, fields)
				peek, peekErr, subURL, movedTo = sparePeek, nil, spare, spare
			}
		}
	}

	// Also refresh the on-disk subscription body cache. Connect reads from
	// this cache synchronously (cache-first policy in
	// tryWriteMergedFullProfile), so if we don't update it here the
	// reconnect triggered below would come up on the OLD body even though
	// the user just clicked "Refresh subscription". A failed fetch leaves the
	// existing cache in place; it is recorded on the profile (the UI badges
	// it) and retried by the auto-update schedule.
	//
	// Routes through runSubscriptionFetchOnce so an in-flight background
	// refresh isn't trampled by this explicit click: both callers attach
	// to the same singleflight slot per dataDir and share the outcome.
	var bodyErr error
	if peekErr != nil {
		bodyErr = peekErr
	} else if root, derr := slothDataRoot(); derr != nil {
		bodyErr = derr
	} else {
		dataDir := filepath.Join(root, "runtime", profileID)
		bodyDone := false
		// The operator moved the subscription: switch only once the new
		// address gave both answers, else keep the current one this time.
		if moveTo := subscriptionMoveOf(peek, subURL); moveTo != "" {
			moveCtx, moveCancel := context.WithTimeout(context.Background(), 75*time.Second)
			movePeek, moveErr := peekSubscription(moveCtx, moveTo)
			if moveErr == nil && movePeek.WebPage {
				moveErr = errWebPageSubscriptionBody
			}
			if moveErr == nil {
				moveErr = runSubscriptionFetchOnce(moveCtx, dataDir, moveTo, target.AgeSecretKey)
			}
			moveCancel()
			fields := map[string]any{"profile": profileID, "host": hostFromSubscriptionURL(moveTo)}
			if moveErr != nil {
				traceEvent("subscription.move", "fail", 0, fields)
			} else {
				traceEvent("subscription.move", "ok", 0, fields)
				peek, subURL, movedTo, bodyDone = movePeek, moveTo, moveTo, true
			}
		}
		if !bodyDone {
			bodyCtx, bodyCancel := context.WithTimeout(context.Background(), 40*time.Second)
			bodyErr = runSubscriptionFetchOnce(bodyCtx, dataDir, subURL, target.AgeSecretKey)
			bodyCancel()
		}
	}
	if bodyErr != nil {
		// A spare address whose body failed is not where the profile goes.
		movedTo = ""
	}

	now := time.Now().Unix()
	var moved *subscriptionMovedEvent
	defer func() {
		if moved != nil {
			a.emitSubscriptionMoved(*moved)
		}
	}()
	a.mu.Lock()
	defer a.mu.Unlock()
	found = false
	activeAndConnected := false
	for i := range a.profiles {
		if a.profiles[i].ID != profileID {
			continue
		}
		found = true
		// A web page is no answer of the subscription: the profile keeps what
		// its last one said, the spare address among it.
		if peekErr == nil && !peek.WebPage {
			oldPanel := a.profiles[i].Panel
			a.profiles[i].Panel = peek.Panel
			if peek.Panel != nil && peek.Panel.UpdateIntervalMinutes > 0 && (a.profiles[i].AutoUpdateIntervalMinutes <= 0 || (oldPanel != nil && oldPanel.UpdateIntervalMinutes == a.profiles[i].AutoUpdateIntervalMinutes)) {
				if a.profiles[i].AutoUpdateIntervalMinutes <= 0 {
					// See the legacy note below.
					a.profiles[i].AutoUpdateEnabled = true
				}
				a.profiles[i].AutoUpdateIntervalMinutes = peek.Panel.UpdateIntervalMinutes
			}
			a.profiles[i].SubscriptionInfo = strings.TrimSpace(peek.SubscriptionInfo)
			a.profiles[i].SubscriptionSupportURL = strings.TrimSpace(peek.SubscriptionSupportURL)
			// The peek trimmed it already; TrimSpace would take its first line's indent too.
			a.profiles[i].SubscriptionAnnouncement = peek.SubscriptionAnnouncement
			if a.profiles[i].AutoUpdateIntervalMinutes <= 0 {
				// A legacy profile (saved before the auto-update fields
				// existed) is treated as enabled by dueProfileIDs only while
				// its interval is 0; persist that before giving it an
				// interval, or the first refresh would silently turn its
				// auto-update off for good.
				a.profiles[i].AutoUpdateEnabled = true
				a.profiles[i].AutoUpdateIntervalMinutes = defaultProfileAutoUpdateMinutes
			}
		}
		// The user may have edited the link meanwhile: their edit wins.
		if movedTo != "" && a.profiles[i].URL == target.URL {
			a.profiles[i].URL = movedTo
			moved = &subscriptionMovedEvent{Name: a.profiles[i].Name, Host: hostFromSubscriptionURL(movedTo)}
		}
		applyProfileUpdateOutcomeLocked(&a.profiles[i], now, bodyErr)
		activeAndConnected =
			a.state.Connection.Status == "connected" &&
				a.state.Profile.ActiveProfileID == profileID
		break
	}
	if !found {
		return a.state, errors.New("profile not found")
	}
	a.state.Profile.Profiles = a.profiles
	a.state.UpdatedAt = now
	if err := a.persistProfilesLocked(); err != nil {
		return a.state, err
	}
	if peekErr != nil || isReadLimitError(bodyErr) {
		// Returned to the caller as before: the provider is unreachable or
		// refused the request, or the body is deterministically too large.
		// The cache is unchanged, so a reconnect would only reload the old
		// body. Every other body failure is tolerated here and reaches the UI
		// through LastUpdateError only.
		a.emitAppStateChanged()
		return a.state, bodyErr
	}

	// Reconnect without blocking the bridge thread.
	if reconnectActive && activeAndConnected && bodyErr == nil {
		go a.reconnectActiveProfile()
	}
	a.emitAppStateChanged()
	return a.state, nil
}

// SetProfileAutoUpdate updates periodic subscription refresh settings for one profile.
func (a *App) SetProfileAutoUpdate(profileID string, enabled bool, intervalMinutes int) (AppState, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return a.GetAppState(), errors.New("profile id is required")
	}
	if intervalMinutes <= 0 {
		intervalMinutes = defaultProfileAutoUpdateMinutes
	}
	// Keep guardrails practical; too-frequent background updates create noisy traffic.
	if intervalMinutes < 5 {
		intervalMinutes = 5
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	found := false
	for i := range a.profiles {
		if a.profiles[i].ID != profileID {
			continue
		}
		found = true
		if profileIsDesyncOnly(a.profiles[i]) {
			// Nothing to refresh: "off" is already the state, "on" is an error.
			if enabled {
				return a.state, errDesyncOnlyProfileField
			}
			return a.state, nil
		}
		a.profiles[i].AutoUpdateEnabled = enabled
		a.profiles[i].AutoUpdateIntervalMinutes = intervalMinutes
		a.profiles[i].LastUpdated = time.Now().Unix()
		break
	}
	if !found {
		return a.state, errors.New("profile not found")
	}
	a.state.Profile.Profiles = a.profiles
	a.state.UpdatedAt = time.Now().Unix()
	if err := a.persistProfilesLocked(); err != nil {
		return a.state, err
	}
	return a.state, nil
}

func (a *App) startProfileAutoUpdateLoop(ctx context.Context) {
	ticker := time.NewTicker(profileAutoUpdateTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.refreshDueProfiles()
		}
	}
}

func (a *App) refreshDueProfiles() {
	for _, id := range a.dueProfileIDs(time.Now().Unix()) {
		_, _ = a.refreshProfileSubscription(id, false)
	}
}

// dueProfileIDs lists the subscription profiles whose auto-update interval has
// elapsed at now, counted from profileRefreshAnchor; a transient failure
// shortens it (profileRefreshDelaySeconds).
func (a *App) dueProfileIDs(now int64) []string {
	dueIDs := make([]string, 0, 4)
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, p := range a.profiles {
		if strings.TrimSpace(p.URL) == "" {
			continue
		}
		enabled := p.AutoUpdateEnabled
		// Backward compatibility: old profiles (without the new field) default to enabled.
		if !p.AutoUpdateEnabled && p.AutoUpdateIntervalMinutes == 0 {
			enabled = true
		}
		if !enabled {
			continue
		}
		interval := p.AutoUpdateIntervalMinutes
		if interval <= 0 {
			interval = defaultProfileAutoUpdateMinutes
		}
		anchor := profileRefreshAnchor(p)
		if anchor <= 0 || (now-anchor) >= profileRefreshDelaySeconds(p, interval) {
			dueIDs = append(dueIDs, p.ID)
		}
	}
	return dueIDs
}
