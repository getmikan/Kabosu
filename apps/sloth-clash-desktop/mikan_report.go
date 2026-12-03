package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"SlothClashDesktop/mikanapi"
)

// MikanReportPreview is what a problem report would send as its logs, cleaned
// exactly as it would leave the device, so the user can read it first.
type MikanReportPreview struct {
	Logs  string `json:"logs"`
	Bytes int    `json:"bytes"`
	// Cut: older lines were left out to keep the newest within the panel's limit.
	Cut bool `json:"cut,omitempty"`
}

// PreviewMikanReport returns the logs a report sent next attaches: collected
// now and kept for that send.
func (a *App) PreviewMikanReport() MikanReportPreview {
	p, ok := a.activeMikanProfile()
	if !ok {
		return MikanReportPreview{}
	}
	logs, cut := a.mikanReportLogs(mikanReportSecrets(a))
	a.mikanAccounts.shown.keep(mikanKey(p), logs)
	return MikanReportPreview{Logs: logs, Bytes: len(logs), Cut: cut}
}

// SendMikanReport sends a problem report to the active subscription's mikan
// panel (POST app/report): the user's text and, with withLogs, the app's and
// the core's recent logs, both cleaned of secrets on this device first. The
// logs are those the last preview showed, never lines logged since; collected
// now only when no preview was asked. While the wait the last refusal named
// lasts (mikanAskedToWait), it answers report_later itself and asks the panel
// nothing.
func (a *App) SendMikanReport(text string, withLogs bool) MikanActionResult {
	p, ok := a.activeMikanProfile()
	if !ok {
		return MikanActionResult{Code: mikanCodeNotMikan}
	}
	key := mikanKey(p)
	accounts := &a.mikanAccounts
	if wait := accounts.reportWait.left(key, accounts.clock()); wait > 0 {
		return MikanActionResult{Code: mikanapi.CodeReportLater, RetryAfter: mikanAccountSeconds(wait)}
	}
	text = strings.TrimSpace(text)
	if text == "" && !withLogs {
		return MikanActionResult{Code: mikanapi.CodeReportEmpty}
	}
	secrets := mikanReportSecrets(a)
	r := mikanapi.Report{Text: mikanReportText(text, secrets)}
	if withLogs {
		r.Logs = a.mikanReportLogsToSend(key, secrets)
	}
	if r.Text == "" && r.Logs == "" {
		return MikanActionResult{Code: mikanapi.CodeReportEmpty}
	}
	receipt, err := mikanReportSend(p.URL, r)
	if err != nil {
		code, retryAfter, _ := mikanFailure(err)
		if wait, ok := mikanAskedToWait(err); ok {
			wait = mikanRetryWait(wait, 0)
			accounts.reportWait.hold(key, accounts.clock().Add(wait))
			retryAfter = mikanAccountSeconds(wait)
		}
		a.appendRuntimeDiag("mikan.report", code)
		return MikanActionResult{Code: code, RetryAfter: retryAfter}
	}
	accounts.shown.forget(key)
	a.appendRuntimeDiag("mikan.report", "sent")
	return MikanActionResult{OK: true, ReportID: receipt.ID}
}

// mikanReportWait is when the subscription may send its next problem report:
// the panel answered 429 (report_later: the reports of the hour or the day are
// used up, or the tries of the hour, or the panel is busy) and named the wait,
// retry_after or Retry-After, or mikan-sub had no slot (503 with Retry-After).
// Until then a report is refused on this device:
// a try the panel refuses counts against the tries of the hour too, and the
// user cannot shorten the wait by pressing Send again. Memory only: after an
// app start the panel says it again.
type mikanReportWait struct {
	mu    sync.Mutex
	key   string // mikanKey of the subscription; "" none
	until time.Time
}

// hold refuses the reports of the subscription key until until.
func (w *mikanReportWait) hold(key string, until time.Time) {
	w.mu.Lock()
	w.key, w.until = key, until
	w.mu.Unlock()
}

// left is how long the subscription key still waits at now; 0 for none.
func (w *mikanReportWait) left(key string, now time.Time) time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.key != key || !now.Before(w.until) {
		return 0
	}
	return w.until.Sub(now)
}

// mikanReportLogsToSend is the logs a report of the subscription key attaches:
// those its last preview showed, else collected now (nothing was shown).
func (a *App) mikanReportLogsToSend(key string, secrets []string) string {
	if logs, ok := a.mikanAccounts.shown.logsOf(key); ok {
		return logs
	}
	logs, _ := a.mikanReportLogs(secrets)
	return logs
}

// mikanReportShown is the logs the last preview showed, kept for the report
// that follows it: "What will be sent" promises the very logs, and lines the
// core logs meanwhile (dials with the sites' names) must not go unseen. The
// dialog collects through the preview before any send with logs, so what is
// kept is the open dialog's; a sent report forgets it. Memory only.
type mikanReportShown struct {
	mu   sync.Mutex
	key  string // mikanKey of the subscription the logs were cleaned for; "" none
	logs string
}

func (s *mikanReportShown) keep(key, logs string) {
	s.mu.Lock()
	s.key, s.logs = key, logs
	s.mu.Unlock()
}

// logsOf returns the logs shown for the subscription key; false when none
// were, or they were for another one (cleaned of its secrets, not this one's).
func (s *mikanReportShown) logsOf(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key == "" || s.key != key {
		return "", false
	}
	return s.logs, true
}

func (s *mikanReportShown) forget(key string) {
	s.mu.Lock()
	if s.key == key {
		s.key, s.logs = "", ""
	}
	s.mu.Unlock()
}

// mikanReportText is the user's text as a report carries it: cleaned like the
// logs (a pasted link or key is the same leak), then cut to the panel's
// letters.
func mikanReportText(text string, secrets []string) string {
	text = strings.TrimSpace(redactReport(text, secrets))
	if r := []rune(text); len(r) > mikanapi.MaxReportText {
		text = strings.TrimSpace(string(r[:mikanapi.MaxReportText]))
	}
	return text
}

// mikanReportSend sends a report to the panel of a subscription link.
func mikanReportSend(link string, r mikanapi.Report) (*mikanapi.ReportReceipt, error) {
	api, err := newMikanAPI(link)
	if err != nil {
		return nil, err
	}
	return api.Report(context.Background(), r)
}
