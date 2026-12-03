package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"SlothClashDesktop/mikanapi"
)

// mikanReportUseDebugLog points the report's debug log at path for the test.
func mikanReportUseDebugLog(t *testing.T, path string) {
	t.Helper()
	prev := mikanReportDebugLog
	mikanReportDebugLog = func() string { return path }
	t.Cleanup(func() { mikanReportDebugLog = prev })
}

func TestMikanReportRefusesWhatItCannotSend(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	plain := mikanAccountAppOf(mikanAccountPlain)
	if res := plain.SendMikanReport("it broke", true); res.Code != mikanCodeNotMikan {
		t.Fatalf("not a mikan subscription: %+v", res)
	}
	if got := plain.PreviewMikanReport(); got != (MikanReportPreview{}) {
		t.Fatalf("preview without a mikan subscription: %+v", got)
	}
	a, _ := mikanAccountApp("report-empty")
	if res := a.SendMikanReport(" \n\t ", false); res.OK || res.Code != mikanapi.CodeReportEmpty {
		t.Fatalf("empty report: %+v", res)
	}
	if made, _ := f.counts(); made != 0 {
		t.Fatalf("asked the panel %d times", made)
	}
}

func TestMikanReportTextCutAtTheLimit(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, _ := mikanAccountApp("report-text")
	res := a.SendMikanReport("  "+strings.Repeat("я", mikanapi.MaxReportText+500)+"  ", false)
	if !res.OK || res.ReportID != 1 {
		t.Fatalf("send: %+v", res)
	}
	got := f.reports[0]
	if n := utf8.RuneCountInString(got.Text); n != mikanapi.MaxReportText || got.Logs != "" {
		t.Fatalf("sent %d letters and %d bytes of logs", n, len(got.Logs))
	}
	if !mikanAccountHasDiag(a, "mikan.report", "sent") {
		t.Fatal("the report left no diagnostics code")
	}
}

func TestMikanReportCodes(t *testing.T) {
	for _, tc := range []struct {
		err        error
		code       string
		retryAfter int
	}{
		{&mikanapi.Error{Status: 403, Code: mikanapi.CodeReportsOff}, mikanapi.CodeReportsOff, 0},
		{&mikanapi.Error{Status: 413, Code: mikanapi.CodeTooLarge}, mikanapi.CodeTooLarge, 0},
		{mikanapi.ErrTooLarge, mikanapi.CodeTooLarge, 0},
		{&mikanapi.Error{Status: 422, Code: mikanapi.CodeReportEmpty}, mikanapi.CodeReportEmpty, 0},
		{&mikanapi.Error{Status: 429, Code: mikanapi.CodeReportLater, RetryAfter: time.Hour}, mikanapi.CodeReportLater, 3600},
		{&mikanapi.Error{Status: 429, RetryAfter: 30 * time.Second}, mikanapi.CodeTooManyRequests, 30},
		{&mikanapi.Error{Status: 404}, mikanCodeNotSupported, 0},
		{fmt.Errorf("mikan panel: report: %w: %w", mikanapi.ErrUnreachable, errors.New("EOF")), mikanCodeOffline, 0},
		{&mikanapi.Error{Status: 502}, mikanCodeFailed, 0},
		{errors.New("mikan panel: report: bad answer"), mikanCodeFailed, 0},
	} {
		f := &mikanAccountFake{report: tc.err}
		mikanAccountUse(t, f)
		a, _ := mikanAccountApp("report-codes")
		res := a.SendMikanReport("it broke", false)
		if res.OK || res.Code != tc.code || res.RetryAfter != tc.retryAfter || res.ReportID != 0 {
			t.Fatalf("%v: %+v", tc.err, res)
		}
		if !mikanAccountHasDiag(a, "mikan.report", tc.code) {
			t.Fatalf("%v left no diagnostics code", tc.err)
		}
	}
}

// After a 429 the panel is not asked again before its wait is over, however
// often the user presses Send: every try it refuses counts against the tries of
// the hour, kept or not.
func TestMikanReportWaitsAsThePanelSaid(t *testing.T) {
	f := &mikanAccountFake{report: &mikanapi.Error{Status: 429, Code: mikanapi.CodeReportLater, RetryAfter: time.Hour}}
	mikanAccountUse(t, f)
	a, now := mikanAccountApp("report-wait")
	asked := func() int {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.reports)
	}
	if res := a.SendMikanReport("it broke", false); res.Code != mikanapi.CodeReportLater || res.RetryAfter != 3600 || asked() != 1 {
		t.Fatalf("report_later: %+v, asked %d", res, asked())
	}
	*now = now.Add(10 * time.Minute)
	for range 3 {
		if res := a.SendMikanReport("it broke", true); res.Code != mikanapi.CodeReportLater || res.RetryAfter != 3000 {
			t.Fatalf("within the wait: %+v", res)
		}
	}
	if asked() != 1 {
		t.Fatalf("the panel was asked %d times within its wait", asked())
	}

	// Another subscription does not wait for this one's.
	other, _ := mikanAccountApp("report-wait-other")
	other.mikanAccounts.reportWait.hold("another subscription", now.Add(time.Hour))
	if res := other.SendMikanReport("it broke", false); res.RetryAfter != 3600 || asked() != 2 {
		t.Fatalf("another subscription: %+v, asked %d", res, asked())
	}

	// The wait over, the panel is asked; a 429 that names no wait holds the
	// reports for a minute.
	*now = now.Add(50 * time.Minute)
	f.mu.Lock()
	f.report = &mikanapi.Error{Status: 429, Code: mikanapi.CodeReportLater}
	f.mu.Unlock()
	if res := a.SendMikanReport("it broke", false); res.Code != mikanapi.CodeReportLater || res.RetryAfter != 60 || asked() != 3 {
		t.Fatalf("a 429 without a wait: %+v, asked %d", res, asked())
	}
	*now = now.Add(time.Minute)
	f.mu.Lock()
	f.report = nil
	f.mu.Unlock()
	if res := a.SendMikanReport("it broke", false); !res.OK || asked() != 4 {
		t.Fatalf("after the wait: %+v, asked %d", res, asked())
	}
}

func TestMikanReportSendsNoSecrets(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, _ := mikanAccountApp("report-secrets")
	a.coreSecret = "core-api-secret-0123"
	hwid := subscriptionDeviceIdentityCurrent().HWID
	root, err := slothDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "runtime", a.profiles[0].ID)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	writeSubscriptionBodyCache(dir, []byte("proxies:\n  - {name: nl, type: trojan, server: nl.example.test, port: 443, password: trojan-pass-123}\n"))
	core := strings.Join([]string{
		`time="1" level=debug msg="[DNS] resolve example.com"`,
		`time="2" level=info msg="[TCP] 198.18.0.1:5000 --> example.com:443 match Match using nl"`,
		`time="3" level=warning msg="[TCP] dial nl 198.18.0.1:5001 --> example.com:443 error: trojan-pass-123 refused"`,
		`time="4" level=error msg="fetch https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx failed"`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "core.log"), []byte(core), 0o600); err != nil {
		t.Fatal(err)
	}
	debug := filepath.Join(t.TempDir(), "debug.log")
	line := `{"message":"sub","data":{"uuid":"0f9e8d7c-6b5a-4932-8f1e-2d3c4b5a6978","hwid":"` + hwid + `","secret":"core-api-secret-0123"}}` + "\n"
	if err := os.WriteFile(debug, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	mikanReportUseDebugLog(t, debug)
	a.appendRuntimeDiag("profile.refresh", "token AbCdEfGhIjKlMnOpQrStUvWx failed")

	preview := a.PreviewMikanReport()
	res := a.SendMikanReport("my link "+mikanAccountLink+" broke, password: hunter22", true)
	if !res.OK || len(f.reports) != 1 {
		t.Fatalf("send: %+v", res)
	}
	sent := f.reports[0]
	for _, secret := range []string{"AbCdEfGhIjKlMnOpQrStUvWx", "0f9e8d7c-6b5a-4932-8f1e-2d3c4b5a6978", "trojan-pass-123", "hunter22", hwid, "core-api-secret-0123"} {
		if strings.Contains(sent.Text+sent.Logs, secret) {
			t.Errorf("the report carries %q:\n%s\n%s", secret, sent.Text, sent.Logs)
		}
	}
	if sent.Text != "my link https://panel.example.test/… broke, password: •••" {
		t.Errorf("text %q", sent.Text)
	}
	switch {
	case !strings.HasPrefix(sent.Logs, "Kabosu "+AppVersion+" "):
		t.Errorf("no head line: %q", sent.Logs)
	case !strings.Contains(sent.Logs, "level=warning") || !strings.Contains(sent.Logs, "level=error") || !strings.Contains(sent.Logs, "profile.refresh"):
		t.Errorf("lost what failed: %q", sent.Logs)
	case strings.Contains(sent.Logs, "level=debug") || strings.Contains(sent.Logs, "match Match using"):
		t.Errorf("kept the core's debug or connection lines: %q", sent.Logs)
	}
	if preview.Logs != sent.Logs || preview.Bytes != len(preview.Logs) || preview.Cut {
		t.Errorf("the preview differs from what was sent:\n%q\n%q", preview.Logs, sent.Logs)
	}
}

func TestMikanReportSendsTheLogsShown(t *testing.T) {
	f := &mikanAccountFake{}
	mikanAccountUse(t, f)
	a, now := mikanAccountApp("report-shown")
	debug := filepath.Join(t.TempDir(), "debug.log")
	mikanReportUseDebugLog(t, debug)
	logLine := func(text string) {
		t.Helper()
		file, err := os.OpenFile(debug, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = file.WriteString(text + "\n")
		if cerr := file.Close(); err != nil || cerr != nil {
			t.Fatal(err, cerr)
		}
	}
	logLine("seen in the preview")
	preview := a.PreviewMikanReport()
	logLine("logged while the user wrote")

	// Refused, then sent once the wait is over: both times with the very logs
	// the preview showed.
	f.report = &mikanapi.Error{Status: 429, Code: mikanapi.CodeReportLater, RetryAfter: time.Minute}
	if res := a.SendMikanReport("it broke", true); res.Code != mikanapi.CodeReportLater {
		t.Fatalf("refused: %+v", res)
	}
	f.report = nil
	*now = now.Add(time.Minute)
	if res := a.SendMikanReport("it broke", true); !res.OK {
		t.Fatalf("send: %+v", res)
	}
	for i, r := range f.reports {
		if r.Logs != preview.Logs || !strings.Contains(r.Logs, "seen in the preview") {
			t.Fatalf("report %d did not carry the logs shown:\n%q\n%q", i+1, r.Logs, preview.Logs)
		}
	}

	// Sent: the next report collects its own logs.
	if res := a.SendMikanReport("again", true); !res.OK || !strings.Contains(f.reports[2].Logs, "logged while the user wrote") {
		t.Fatalf("the next report: %+v\n%q", res, f.reports[2].Logs)
	}

	// A preview of the old link is not sent for the new one.
	a.PreviewMikanReport()
	a.profiles[0].URL = "https://panel.example.test/sub/ZyXwVuTsRqPoNmLkJiHgFeDc"
	logLine("logged after the link changed")
	if res := a.SendMikanReport("new link", true); !res.OK || !strings.Contains(f.reports[3].Logs, "logged after the link changed") {
		t.Fatalf("another subscription's preview went: %+v", res)
	}
}

func TestMikanReportKeepsTheNewestLines(t *testing.T) {
	var core strings.Builder
	for i := range 6000 {
		fmt.Fprintf(&core, "time=\"t\" level=warning msg=\"line %06d %s\"\n", i, strings.Repeat("x", 40))
	}
	logs, cut := mikanReportLogsOf(mikanReportSources{head: "Kabosu test", core: core.String()}, nil)
	if !cut || len(logs) > mikanapi.MaxReportLogs {
		t.Fatalf("cut %v, %d bytes", cut, len(logs))
	}
	if !strings.HasPrefix(logs, "Kabosu test\n"+mikanReportAppMark+"\n"+mikanReportCoreMark+"\n") {
		t.Fatalf("head: %q", logs[:80])
	}
	if !strings.Contains(logs, "line 005999") || strings.Contains(logs, "line 000000") {
		t.Fatal("the oldest lines stayed or the newest went")
	}
	_, body, _ := strings.Cut(logs, mikanReportCoreMark+"\n")
	for line := range strings.Lines(body) {
		if !strings.HasPrefix(line, `time="t" level=warning msg="line `) || !strings.HasSuffix(line, "x\"\n") {
			t.Fatalf("a line was cut: %q", line)
		}
	}
}

func TestMikanReportFitsTheBody(t *testing.T) {
	// Quotes and backslashes take two bytes each in JSON: logs within their
	// own limit would make a body over the panel's.
	line := `level=error msg="` + strings.Repeat(`\"`, 200) + `"`
	logs, cut := mikanReportLogsOf(mikanReportSources{head: "Kabosu test", core: strings.Repeat(line+"\n", 3000)}, nil)
	if !cut || !strings.HasSuffix(logs, line+"\n") {
		t.Fatal("the newest line went or nothing was cut")
	}
	r := mikanapi.Report{Text: strings.Repeat("\u2028", mikanapi.MaxReportText), Logs: logs}
	if r.Size() > mikanapi.MaxReportBody {
		t.Fatalf("the report takes %d bytes, over %d", r.Size(), mikanapi.MaxReportBody)
	}
	// About 600 such lines fit the body: dropping a quarter at a time keeps most.
	if n := strings.Count(logs, "\n"); n < 300 {
		t.Fatalf("kept %d lines", n)
	}
}

func TestMikanReportCoreFilter(t *testing.T) {
	for _, tc := range []struct {
		line string
		keep bool
	}{
		{`time="1" level=debug msg="[DNS] resolve example.com"`, false},
		{`time="1" level=info msg="[TCP] 198.18.0.1:5000 --> example.com:443 match Match using nl"`, false},
		{`time="1" level=info msg="[UDP] 198.18.0.1:5000 --> 8.8.8.8:53 match Match using nl"`, false},
		{`[INFO] [TCP] 198.18.0.1:5000 --> example.com:443`, false},
		{`[DEBUG] something`, false},
		{`time="1" level="trace" msg="x"`, false},
		{`time="1" level=warning msg="[TCP] dial nl 198.18.0.1:5001 --> example.com:443 error: i/o timeout"`, true},
		{`time="1" level=error msg="[UDP] 198.18.0.1:5000 --> 8.8.8.8:53 error"`, true},
		{`time="1" level=info msg="[TUN] Tun adapter listening at: Meta"`, true},
		{`panic: runtime error: index out of range`, true},
		{`goroutine 1 [running]:`, true},
	} {
		if got := mikanReportCoreKeeps(tc.line); got != tc.keep {
			t.Errorf("%q: keep %v, want %v", tc.line, got, tc.keep)
		}
	}
}

func TestMikanReportDebugTextStartsAtALine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "debug.log")
	mikanReportUseDebugLog(t, path)
	if got := mikanReportDebugText(); got != "" {
		t.Fatalf("no debug log read as %q", got)
	}
	line := `{"message":"` + strings.Repeat("x", 90) + `"}` + "\n"
	if err := os.WriteFile(path, []byte(strings.Repeat(line, 2*mikanReportDebugTail/len(line))), 0o600); err != nil {
		t.Fatal(err)
	}
	got := mikanReportDebugText()
	if len(got) == 0 || len(got) > mikanReportDebugTail || !strings.HasPrefix(got, line) || !strings.HasSuffix(got, line) {
		t.Fatalf("%d bytes, starting %q", len(got), got[:min(len(got), 40)])
	}
}

func TestMikanReportFromLineStart(t *testing.T) {
	for _, tc := range []struct {
		text       string
		fromMiddle bool
		want       string
	}{
		{"half line\nwhole\n", true, "whole\n"},
		{"whole\nwhole\n", false, "whole\nwhole\n"},
		{"no line end", true, ""},
	} {
		if got := mikanReportFromLineStart(tc.text, tc.fromMiddle); got != tc.want {
			t.Errorf("%q %v: %q", tc.text, tc.fromMiddle, got)
		}
	}
}
