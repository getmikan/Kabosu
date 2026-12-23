package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Update hand-off: an in-app update must not open a gap in the kill switch.
//
// ApplyUpdate launches the installer first (silent, /UPDATE=<pid>) while the
// tunnel is still up, so a declined consent prompt changes nothing. Only once
// the installer runs does the app take the core down and exit, and the
// session's protections stay in the service: the kill switch keeps blocking
// with no app attached. The installer waits for this process to exit,
// replaces the files, hands the service the new core pin without restarting
// it (a restart would end the kill switch's WFP session) and starts Kabosu
// again. The new process finds the hand-off note below, takes the service's
// kill switch over and connects again; the service lets the new core through
// the moment it starts it. Nothing on that way lifts the block: only
// Disconnect, quitting the app or turning the kill switch off do.

// updateResumeMaxAge bounds how late a start still takes a hand-off note: an
// update that never came back must not reconnect some later start.
const updateResumeMaxAge = 30 * time.Minute

const updateResumeFile = "update-resume.json"

// updateResume is the note the updating app leaves for the next start.
type updateResume struct {
	// From is the version that handed off.
	From string `json:"from"`
	// At is when the installer was launched (unix seconds).
	At int64 `json:"at"`
	// Reconnect: a session was up when the update started, so the next start
	// connects again by itself.
	Reconnect bool `json:"reconnect"`
	// KillSwitch: the service was blocking non-VPN traffic and keeps doing so
	// through the update.
	KillSwitch bool `json:"killSwitch"`
}

func updateResumePath() (string, error) {
	root, err := slothDataRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, updateResumeFile), nil
}

func writeUpdateResume(r updateResume) error {
	path, err := updateResumePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return atomicWriteFile(path, data, 0o644)
}

func clearUpdateResume() {
	if path, err := updateResumePath(); err == nil {
		_ = os.Remove(path)
	}
}

// takeUpdateResume reads and removes the hand-off note. ok is false when
// there is none, it cannot be read or it is not from the last
// updateResumeMaxAge.
func takeUpdateResume(now time.Time) (updateResume, bool) {
	path, err := updateResumePath()
	if err != nil {
		return updateResume{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return updateResume{}, false
	}
	_ = os.Remove(path)
	var r updateResume
	if json.Unmarshal(data, &r) != nil {
		return updateResume{}, false
	}
	return r, updateResumeFresh(r, now)
}

func updateResumeFresh(r updateResume, now time.Time) bool {
	age := now.Sub(time.Unix(r.At, 0))
	// A clock set back during the update gives a small negative age.
	return age < updateResumeMaxAge && age > -updateResumeMaxAge
}

// updateHandoffFor decides what an update hands over to the next start: the
// session (Connect done, or held by the kill switch after a failure) and,
// with the kill switch on, the block that protects it.
func updateHandoffFor(sessionUp, killSwitchEnabled bool) updateResume {
	return updateResume{Reconnect: sessionUp, KillSwitch: sessionUp && killSwitchEnabled}
}

// updateInstallerArgs are the NSIS switches of an in-app update: silent, wait
// for this process (pid) to exit, then start Kabosu again; /D= must be last
// and unquoted.
func updateInstallerArgs(pid int, instDir string) string {
	args := "/S /UPDATE=" + strconv.Itoa(pid)
	if instDir != "" {
		args += " /D=" + instDir
	}
	return args
}

// prepareUpdateHandoff writes the hand-off note before the installer starts.
// Without a session there is nothing to hand over and no note.
func (a *App) prepareUpdateHandoff() updateResume {
	a.mu.RLock()
	sessionUp := a.killSwitchArmed
	a.mu.RUnlock()
	r := updateHandoffFor(sessionUp, currentDesktopPrefs().Privacy.KillSwitch)
	r.From = AppVersion
	r.At = time.Now().Unix()
	if !r.Reconnect {
		clearUpdateResume()
		return r
	}
	if err := writeUpdateResume(r); err != nil {
		// The update goes on: the kill switch still holds, and the next start
		// takes it over and reconnects from that alone.
		a.traceEvent("update.handoff.note", "fail", 0, map[string]any{"error": err.Error()})
	}
	return r
}

// ensureTakenOver takes over, once per process, what the previous run left
// in the service. Everything that syncs the kill switch calls it first, so
// nothing can lift an inherited block before the app knows about it.
func (a *App) ensureTakenOver() {
	a.takeOverOnce.Do(a.takeOverPreviousSession)
}

// takeOverPreviousSession reads the hand-off note of an update and adopts a
// kill switch the service still holds: an update handed it over, or the
// previous run ended without Disconnect (crash, logoff). Either way that
// session was never ended by the user, so the frontend connects again.
func (a *App) takeOverPreviousSession() {
	if r, ok := takeUpdateResume(time.Now()); ok {
		a.traceEvent("update.handoff.resume", "ok", 0, map[string]any{
			"from":       r.From,
			"to":         AppVersion,
			"reconnect":  r.Reconnect,
			"killSwitch": r.KillSwitch,
		})
		if r.Reconnect {
			a.resumeSession.Store(true)
		}
	}
	if a.adoptServiceKillSwitch() {
		a.resumeSession.Store(true)
	}
}

// serviceKillSwitchStatus asks the service what it blocks now (a variable so
// tests can stand in for the service).
var serviceKillSwitchStatus = ipcSlothKillSwitchStatus

// adoptServiceKillSwitch marks the session armed when the service is
// blocking: without that, the next sync (a settings change, say) would lift
// the block before Connect.
func (a *App) adoptServiceKillSwitch() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := serviceKillSwitchStatus(ctx)
	if err != nil {
		if !errors.Is(err, errKillSwitchUnsupported) {
			a.traceEvent("killswitch.adopt", "skip", 0, map[string]any{"error": err.Error()})
		}
		return false
	}
	if !st.Active {
		return false
	}
	a.mu.Lock()
	a.killSwitchArmed = true
	a.state.KillSwitch = KillSwitchState{Active: true, TunBound: st.TunBound}
	a.state.UpdatedAt = time.Now().Unix()
	a.mu.Unlock()
	a.traceEvent("killswitch.adopt", "ok", 0, map[string]any{"tunBound": st.TunBound})
	a.emitAppStateChanged()
	return true
}

// ShouldResumeSession reports, once, that this start continues a session an
// update (or a crash) interrupted: the frontend then connects by itself, as
// with "Auto-connect on startup".
func (a *App) ShouldResumeSession() bool {
	a.ensureTakenOver()
	return a.resumeSession.Swap(false)
}
