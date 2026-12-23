package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestUpdateInstallerArgs(t *testing.T) {
	got := updateInstallerArgs(4321, `C:\Program Files\getmikan\Kabosu`)
	// /D= must come last and stay unquoted, even with spaces in the path.
	want := `/S /UPDATE=4321 /D=C:\Program Files\getmikan\Kabosu`
	if got != want {
		t.Fatalf("args = %q, want %q", got, want)
	}
	if got := updateInstallerArgs(7, ""); got != "/S /UPDATE=7" {
		t.Fatalf("args without a directory = %q", got)
	}
}

// Only a live session is handed over, and the kill switch only with it: an
// update must never start blocking for a user who was not connected.
func TestUpdateHandoffFor(t *testing.T) {
	cases := []struct {
		sessionUp, killSwitch bool
		reconnect, keep       bool
	}{
		{false, false, false, false},
		{false, true, false, false},
		{true, false, true, false},
		{true, true, true, true},
	}
	for _, c := range cases {
		r := updateHandoffFor(c.sessionUp, c.killSwitch)
		if r.Reconnect != c.reconnect || r.KillSwitch != c.keep {
			t.Errorf("updateHandoffFor(%v, %v) = %+v", c.sessionUp, c.killSwitch, r)
		}
	}
}

func TestUpdateResumeFresh(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	at := func(d time.Duration) updateResume { return updateResume{At: now.Add(d).Unix()} }
	if !updateResumeFresh(at(-2*time.Minute), now) {
		t.Error("a note from two minutes ago must be taken")
	}
	if updateResumeFresh(at(-updateResumeMaxAge-time.Second), now) {
		t.Error("a note older than the window must not reconnect a later start")
	}
	if !updateResumeFresh(at(30*time.Second), now) {
		t.Error("a clock set back a little must not lose the note")
	}
	if updateResumeFresh(at(2*updateResumeMaxAge), now) {
		t.Error("a note far in the future is not from this update")
	}
}

func TestUpdateResumeIsTakenOnce(t *testing.T) {
	t.Cleanup(clearUpdateResume)
	now := time.Now()
	if err := writeUpdateResume(updateResume{From: "0.3.0", At: now.Unix(), Reconnect: true, KillSwitch: true}); err != nil {
		t.Fatal(err)
	}
	r, ok := takeUpdateResume(now)
	if !ok || !r.Reconnect || !r.KillSwitch || r.From != "0.3.0" {
		t.Fatalf("takeUpdateResume = %+v, %v", r, ok)
	}
	if _, ok := takeUpdateResume(now); ok {
		t.Fatal("the note must be gone once taken")
	}

	// A stale note is dropped too, not left for a later start.
	if err := writeUpdateResume(updateResume{At: now.Add(-time.Hour).Unix(), Reconnect: true}); err != nil {
		t.Fatal(err)
	}
	if _, ok := takeUpdateResume(now); ok {
		t.Fatal("a stale note must not be taken")
	}
	path, err := updateResumePath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale note left behind: %v", err)
	}
}

func stubServiceKillSwitch(t *testing.T, st killSwitchStatus, err error) *int {
	t.Helper()
	calls := 0
	prev := serviceKillSwitchStatus
	serviceKillSwitchStatus = func(context.Context) (killSwitchStatus, error) {
		calls++
		return st, err
	}
	t.Cleanup(func() { serviceKillSwitchStatus = prev })
	return &calls
}

// The block an update handed over is the new process's from the start, and
// the frontend is told once to reconnect.
func TestTakeOverAdoptsServiceKillSwitch(t *testing.T) {
	calls := stubServiceKillSwitch(t, killSwitchStatus{Supported: true, Active: true, TunBound: true}, nil)
	a := &App{}
	a.ensureTakenOver()
	a.ensureTakenOver()
	if *calls != 1 {
		t.Fatalf("service asked %d times, want once", *calls)
	}
	if !a.killSwitchArmed || !a.state.KillSwitch.Active || !a.state.KillSwitch.TunBound {
		t.Fatalf("kill switch not adopted: armed=%v state=%+v", a.killSwitchArmed, a.state.KillSwitch)
	}
	if !a.ShouldResumeSession() {
		t.Fatal("an adopted block must reconnect")
	}
	if a.ShouldResumeSession() {
		t.Fatal("ShouldResumeSession must answer true only once")
	}
}

func TestTakeOverWithoutBlockOrNote(t *testing.T) {
	stubServiceKillSwitch(t, killSwitchStatus{Supported: true}, nil)
	clearUpdateResume()
	a := &App{}
	if a.ShouldResumeSession() {
		t.Fatal("nothing to resume")
	}
	if a.killSwitchArmed {
		t.Fatal("no session to arm")
	}
}

// With the kill switch off an update still hands the session over by its note.
func TestTakeOverResumesFromNote(t *testing.T) {
	stubServiceKillSwitch(t, killSwitchStatus{}, errKillSwitchUnsupported)
	t.Cleanup(clearUpdateResume)
	if err := writeUpdateResume(updateResume{At: time.Now().Unix(), Reconnect: true}); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	if !a.ShouldResumeSession() {
		t.Fatal("the hand-off note must reconnect")
	}
	if a.killSwitchArmed {
		t.Fatal("no block to adopt")
	}
}

// Disconnect as the first kill switch call still lifts an inherited block:
// the take-over runs before it, never after.
func TestDisarmAfterTakeOverStaysDisarmed(t *testing.T) {
	stubServiceKillSwitch(t, killSwitchStatus{Supported: true, Active: true}, nil)
	a := &App{}
	a.disarmKillSwitch()
	if a.killSwitchArmed {
		t.Fatal("the take-over re-armed a session Disconnect ended")
	}
}
