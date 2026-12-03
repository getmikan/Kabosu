package main

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

func TestMikanUnbindReReadsTheAccount(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, _ := mikanAccountApp("unbind-ok")

	res := a.UnbindMikanDevice(41)
	if !res.OK || res.Code != "" || res.Account == nil || !res.Account.Available || res.Account.State == nil {
		t.Fatalf("unbind: %+v", res)
	}
	if _, states := f.counts(); states != 1 || len(f.unbound) != 1 || f.unbound[0] != 41 {
		t.Fatalf("unbound %v, account read %d times", f.unbound, states)
	}
	if !mikanAccountHasDiag(a, "mikan.unbind", "unbound") {
		t.Fatal("the unbind left no diagnostics code")
	}
}

func TestMikanUnbindCodes(t *testing.T) {
	after := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		err        error
		code       string
		retryAfter int
		after      int64
		reread     bool
	}{
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeUnbindCooldown, UnbindAfter: after}, mikanapi.CodeUnbindCooldown, 0, after.Unix(), false},
		{&mikanapi.Error{Status: 403, Code: mikanapi.CodeUnbindOff}, mikanapi.CodeUnbindOff, 0, 0, false},
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeTooManyRequests, RetryAfter: 30 * time.Second}, mikanapi.CodeTooManyRequests, 30, 0, false},
		{fmt.Errorf("mikan panel: unbind: %w: %w", mikanapi.ErrUnreachable, errors.New("reset")), mikanCodeOffline, 0, 0, false},
		{&mikanapi.Error{Status: 502}, mikanCodeFailed, 0, 0, false},
		{&mikanapi.Error{Status: 404}, mikanCodeNotSupported, 0, 0, true},
	} {
		f := &mikanAccountFake{unbind: tc.err}
		mikanAccountUse(t, f)
		a, _ := mikanAccountApp("unbind-codes")
		res := a.UnbindMikanDevice(41)
		if res.OK || res.Code != tc.code || res.RetryAfter != tc.retryAfter || res.After != tc.after {
			t.Fatalf("%v: %+v", tc.err, res)
		}
		if _, states := f.counts(); (res.Account != nil) != tc.reread || (states == 1) != tc.reread {
			t.Fatalf("%v: account read %d times, returned %v", tc.err, states, res.Account != nil)
		}
		if !mikanAccountHasDiag(a, "mikan.unbind", tc.code) {
			t.Fatalf("%v left no diagnostics code", tc.err)
		}
	}
}

func TestMikanUnbindRefusesWhatItCannotAsk(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	if res := mikanAccountAppOf(mikanAccountPlain).UnbindMikanDevice(41); res.Code != mikanCodeNotMikan {
		t.Fatalf("not a mikan subscription: %+v", res)
	}
	a, _ := mikanAccountApp("unbind-bad")
	for _, id := range []int64{0, -3} {
		if res := a.UnbindMikanDevice(id); res.OK || res.Code != mikanCodeFailed {
			t.Fatalf("device %d: %+v", id, res)
		}
	}
	if made, _ := f.counts(); made != 0 {
		t.Fatalf("asked the panel %d times", made)
	}
}
