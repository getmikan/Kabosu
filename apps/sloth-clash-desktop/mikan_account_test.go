package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

// mikanAccountLink is the subscription link of the Account screen's tests.
const mikanAccountLink = "https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx"

// mikanAccountFake is a panel's app endpoints for the Account screen's tests.
type mikanAccountFake struct {
	mu      sync.Mutex
	made    int // clients made: every panel call makes one
	states  int
	state   func() (*mikanapi.State, error) // nil: an active account
	unbound []int64
	unbind  error
	reports []mikanapi.Report
	report  error
}

func (f *mikanAccountFake) State(context.Context) (*mikanapi.State, error) {
	f.mu.Lock()
	f.states++
	next := f.state
	f.mu.Unlock()
	if next == nil {
		return &mikanapi.State{Name: "Ivan", State: mikanapi.StateActive, Reports: true}, nil
	}
	return next()
}

func (f *mikanAccountFake) Changes(context.Context, mikanapi.ChangesQuery) (*mikanapi.Changes, error) {
	return nil, errors.New("the Account screen never asks for changes")
}

func (f *mikanAccountFake) Unbind(_ context.Context, device int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unbound = append(f.unbound, device)
	return f.unbind
}

func (f *mikanAccountFake) Report(_ context.Context, r mikanapi.Report) (*mikanapi.ReportReceipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = append(f.reports, r)
	if f.report != nil {
		return nil, f.report
	}
	return &mikanapi.ReportReceipt{ID: int64(len(f.reports))}, nil
}

func (f *mikanAccountFake) Reach(context.Context, mikanapi.ReachReport) (*mikanapi.ReachAnswer, error) {
	return nil, errors.New("the Account screen never sends reach reports")
}

// counts returns the clients made and the state reads so far.
func (f *mikanAccountFake) counts() (made, states int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.made, f.states
}

// mikanAccountUse puts f in place of the panel client for the test.
func mikanAccountUse(t *testing.T, f *mikanAccountFake) {
	t.Helper()
	prev := newMikanAPI
	newMikanAPI = func(string) (mikanapi.API, error) {
		f.mu.Lock()
		f.made++
		f.mu.Unlock()
		return f, nil
	}
	t.Cleanup(func() { newMikanAPI = prev })
}

// mikanAccountApp is an app whose active profile is a mikan panel's
// subscription, with a clock the test moves.
func mikanAccountApp(id string) (*App, *time.Time) {
	a := mikanAccountAppOf(Profile{ID: "mikan-account-" + id, Type: "subscription", URL: mikanAccountLink, Panel: &SubscriptionPanel{Mikan: true}})
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	a.mikanAccounts.now = func() time.Time { return now }
	return a, &now
}

// mikanAccountAppOf is an app whose active profile is p.
func mikanAccountAppOf(p Profile) *App {
	a := &App{profiles: []Profile{p}}
	a.state.Profile.ActiveProfileID = p.ID
	return a
}

// mikanAccountPlain is a subscription of a provider other than mikan.
var mikanAccountPlain = Profile{ID: "mikan-account-plain", Type: "subscription", URL: mikanAccountLink, Panel: &SubscriptionPanel{}}

// mikanAccountSetHwid sets the x-hwid switch for the test.
func mikanAccountSetHwid(t *testing.T, on bool) {
	t.Helper()
	prefsMu.Lock()
	prev := prefsCurrent.Privacy
	prefsCurrent.Privacy.HwidEnabled = &on
	prefsMu.Unlock()
	t.Cleanup(func() {
		prefsMu.Lock()
		prefsCurrent.Privacy = prev
		prefsMu.Unlock()
	})
}

// mikanAccountHasDiag reports a diagnostics event of category with message.
func mikanAccountHasDiag(a *App, category, message string) bool {
	for _, ev := range a.GetRuntimeDiagEvents() {
		if ev.Category == category && ev.Message == message {
			return true
		}
	}
	return false
}

func TestMikanAccountNotMikanAsksNothing(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	for _, p := range []Profile{
		mikanAccountPlain,
		{ID: "mikan-account-local", Type: "local", Panel: &SubscriptionPanel{Mikan: true}},
	} {
		if got := mikanAccountAppOf(p).GetMikanAccount(true); got != (MikanAccount{}) {
			t.Fatalf("%s: %+v", p.ID, got)
		}
	}
	if made, _ := f.counts(); made != 0 {
		t.Fatalf("asked a panel %d times for a subscription that is not mikan's", made)
	}
}

func TestMikanAccountReusesAFreshRead(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, now := mikanAccountApp("fresh")

	first := a.GetMikanAccount(false)
	if !first.Mikan || !first.Available || first.State == nil || first.State.Name != "Ivan" || first.FetchedAt != now.Unix() || first.Error != "" {
		t.Fatalf("first read: %+v", first)
	}
	*now = now.Add(59 * time.Second)
	if got := a.GetMikanAccount(false); got.State != first.State {
		t.Fatalf("a fresh read was not reused: %+v", got)
	}
	if _, states := f.counts(); states != 1 {
		t.Fatalf("asked %d times within a minute", states)
	}
	a.GetMikanAccount(true)
	if _, states := f.counts(); states != 2 {
		t.Fatal("refresh did not ask the panel")
	}
	*now = now.Add(61 * time.Second)
	a.GetMikanAccount(false)
	if _, states := f.counts(); states != 3 {
		t.Fatal("a read older than a minute was reused")
	}
}

func TestMikanAccountRemembersA404(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, now := mikanAccountApp("missing")
	if got := a.GetMikanAccount(false); !got.Available {
		t.Fatalf("first read: %+v", got)
	}
	f.state = func() (*mikanapi.State, error) { return nil, &mikanapi.Error{Status: 404} }

	got := a.GetMikanAccount(true)
	if !got.Mikan || got.Available || got.State != nil || got.Error != "" {
		t.Fatalf("a 404 kept the account: %+v", got)
	}
	if !mikanAccountHasDiag(a, "mikan.account", mikanCodeNotSupported) {
		t.Fatal("the 404 left no diagnostics code")
	}
	*now = now.Add(29 * time.Minute)
	if got := a.GetMikanAccount(false); got.Available || !got.Mikan {
		t.Fatalf("within the memory of the 404: %+v", got)
	}
	if _, states := f.counts(); states != 2 {
		t.Fatalf("asked again %d times within 30 minutes of a 404", states-2)
	}
	*now = now.Add(2 * time.Minute)
	a.GetMikanAccount(false)
	if _, states := f.counts(); states != 3 {
		t.Fatal("not asked again after 30 minutes")
	}
	a.GetMikanAccount(true)
	if _, states := f.counts(); states != 4 {
		t.Fatal("refresh did not ask a panel that answered 404")
	}
}

func TestMikanAccountWaitsOutA429(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  *mikanapi.Error
		wait int
	}{
		{"named wait", &mikanapi.Error{Status: 429, Code: mikanapi.CodeTooManyRequests, RetryAfter: 90 * time.Second}, 90},
		{"no wait named", &mikanapi.Error{Status: 429}, 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &mikanAccountFake{}
			mikanAccountUse(t, f)
			a, now := mikanAccountApp("429")
			good := a.GetMikanAccount(false)
			f.state = func() (*mikanapi.State, error) { return nil, tc.err }

			got := a.GetMikanAccount(true)
			if got.Error != mikanapi.CodeTooManyRequests || got.RetryAfter != tc.wait || got.State != good.State || !got.Available {
				t.Fatalf("429: %+v", got)
			}
			*now = now.Add(30 * time.Second)
			got = a.GetMikanAccount(true)
			if got.Error != mikanapi.CodeTooManyRequests || got.RetryAfter != tc.wait-30 || got.State != good.State {
				t.Fatalf("inside the wait: %+v", got)
			}
			if _, states := f.counts(); states != 2 {
				t.Fatalf("asked %d times inside the wait", states-2)
			}
			*now = now.Add(time.Duration(tc.wait-29) * time.Second)
			f.state = nil
			if got := a.GetMikanAccount(true); got.Error != "" || got.RetryAfter != 0 {
				t.Fatalf("after the wait: %+v", got)
			}
			if _, states := f.counts(); states != 3 {
				t.Fatal("not asked again after the wait")
			}
		})
	}
}

func TestMikanAccountOfflineKeepsTheLastState(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, _ := mikanAccountApp("offline")
	offline := func() (*mikanapi.State, error) {
		return nil, fmt.Errorf("mikan panel: state: %w: %w", mikanapi.ErrUnreachable, errors.New("dial tcp: i/o timeout"))
	}
	f.state = offline
	if got := a.GetMikanAccount(false); got.Available || got.Error != mikanCodeOffline {
		t.Fatalf("offline before any answer: %+v", got)
	}
	f.state = nil
	good := a.GetMikanAccount(true)
	f.state = offline
	got := a.GetMikanAccount(true)
	if !got.Available || got.State != good.State || got.Error != mikanCodeOffline || got.FetchedAt != good.FetchedAt {
		t.Fatalf("offline after an answer: %+v", got)
	}
	if !mikanAccountHasDiag(a, "mikan.account", mikanCodeOffline) {
		t.Fatal("the failure left no diagnostics code")
	}
}

func TestMikanAccountConcurrentCallsShareOneRead(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f := &mikanAccountFake{state: func() (*mikanapi.State, error) {
		once.Do(func() { close(entered) })
		<-release
		return &mikanapi.State{Name: "Ivan"}, nil
	}}
	mikanAccountUse(t, f)
	a, _ := mikanAccountApp("shared")

	const callers = 8
	results := make([]MikanAccount, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() { results[i] = a.GetMikanAccount(false) })
	}
	<-entered
	time.Sleep(50 * time.Millisecond) // let the others find the read in progress
	close(release)
	wg.Wait()
	if _, states := f.counts(); states != 1 {
		t.Fatalf("%d callers made %d reads", callers, states)
	}
	for i, got := range results {
		if !got.Available || got.State == nil || got.State.Name != "Ivan" {
			t.Fatalf("caller %d: %+v", i, got)
		}
	}
}

func TestMikanAccountRefreshSkipsAReadUnderWay(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	reads := 0
	f := &mikanAccountFake{state: func() (*mikanapi.State, error) {
		mu.Lock()
		reads++
		n := reads
		mu.Unlock()
		if n == 1 {
			close(entered)
			<-release // the read under way: it started before the unbind
		}
		return &mikanapi.State{Name: fmt.Sprintf("read %d", n)}, nil
	}}
	mikanAccountUse(t, f)
	a, _ := mikanAccountApp("refresh-under-way")

	var wg sync.WaitGroup
	var first, refreshed MikanAccount
	wg.Go(func() { first = a.GetMikanAccount(false) })
	<-entered
	wg.Go(func() { refreshed = a.GetMikanAccount(true) })
	time.Sleep(50 * time.Millisecond) // let the refresh find the read under way
	close(release)
	wg.Wait()
	if first.State == nil || first.State.Name != "read 1" {
		t.Fatalf("the first caller: %+v", first.State)
	}
	if refreshed.State == nil || refreshed.State.Name != "read 2" {
		t.Fatalf("the refresh took the read under way: %+v", refreshed.State)
	}
}

func TestMikanAccountRenewLinks(t *testing.T) {
	for _, tc := range []struct {
		renew   *mikanapi.Renew
		support string
		want    *mikanapi.Renew
		wantSup string
	}{
		{&mikanapi.Renew{Via: mikanapi.RenewWeb, URL: "https://vpn.example.test/s/AbCd#shop"}, "https://t.me/mikan_support",
			&mikanapi.Renew{Via: mikanapi.RenewWeb, URL: "https://vpn.example.test/s/AbCd#shop"}, "https://t.me/mikan_support"},
		{&mikanapi.Renew{Via: mikanapi.RenewTelegram, URL: "tg://resolve?domain=mikan_bot&start=x"}, "",
			&mikanapi.Renew{Via: mikanapi.RenewTelegram, URL: "tg://resolve?domain=mikan_bot&start=x"}, ""},
		{&mikanapi.Renew{Via: mikanapi.RenewTelegram, URL: "t.me/mikan_bot?start=x"}, "t.me/mikan_support",
			&mikanapi.Renew{Via: mikanapi.RenewTelegram, URL: "https://t.me/mikan_bot?start=x"}, "https://t.me/mikan_support"},
		{&mikanapi.Renew{Via: "barter", URL: "https://vpn.example.test/barter"}, "",
			&mikanapi.Renew{Via: "barter", URL: "https://vpn.example.test/barter"}, ""},
		{&mikanapi.Renew{Via: mikanapi.RenewWeb, URL: "javascript:alert(1)"}, "javascript:alert(1)", nil, ""},
		{&mikanapi.Renew{Via: mikanapi.RenewWeb, URL: "http://vpn.example.test/s/AbCd#shop"}, "http://vpn.example.test/support", nil, ""},
		{&mikanapi.Renew{Via: mikanapi.RenewSupport, URL: "https://user:pw@vpn.example.test/"}, "file:///etc/passwd", nil, ""},
	} {
		f := &mikanAccountFake{state: func() (*mikanapi.State, error) {
			renew := *tc.renew
			return &mikanapi.State{Renew: &renew, SupportURL: tc.support}, nil
		}}
		mikanAccountUse(t, f)
		a, _ := mikanAccountApp("renew")
		st := a.GetMikanAccount(true).State
		if st == nil {
			t.Fatal("no state")
		}
		if (st.Renew == nil) != (tc.want == nil) || (st.Renew != nil && *st.Renew != *tc.want) || st.SupportURL != tc.wantSup {
			t.Fatalf("renew %+v support %q: got %+v %q", tc.renew, tc.support, st.Renew, st.SupportURL)
		}
	}
}

func TestMikanAccountHwidOffFollowsTheSwitch(t *testing.T) {
	mikanAccountUse(t, &mikanAccountFake{})
	a, _ := mikanAccountApp("hwid")
	mikanAccountSetHwid(t, false)
	if got := a.GetMikanAccount(false); !got.HwidOff || !got.Available {
		t.Fatalf("x-hwid off: %+v", got)
	}
	mikanAccountSetHwid(t, true)
	if got := a.GetMikanAccount(false); got.HwidOff {
		t.Fatalf("x-hwid on: %+v", got)
	}
}

func TestMikanAccountForgetsAnotherSubscription(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, _ := mikanAccountApp("link")
	a.GetMikanAccount(false)
	a.profiles[0].URL = "https://panel.example.test/sub/ZyXwVuTsRqPoNmLkJiHgFeDc"
	a.GetMikanAccount(false)
	if _, states := f.counts(); states != 2 {
		t.Fatal("a changed link reused the old subscription's account")
	}
	a.mikanAccounts.mu.Lock()
	kept := len(a.mikanAccounts.entries)
	a.mikanAccounts.mu.Unlock()
	if kept != 1 {
		t.Fatalf("%d subscriptions kept, want only the active one", kept)
	}
}
