package mikanapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"
)

// The codes of the panel's refusals the app reads (mikan #303 §2, #304 §2): the JSON body
// {"code": ...} of an answer other than the endpoint's success.
const (
	CodeBadRequest      = "bad_request"       // 400: the request is not what the endpoint takes
	CodeTooLarge        = "too_large"         // 413: the body is over the endpoint's limit
	CodeTooManyRequests = "too_many_requests" // 429: the subscription's rate; Retry-After says when
	CodeInternal        = "internal"          // 500: the panel failed on its side
	CodeUnbindCooldown  = "unbind_cooldown"   // 429: the unbind window is used up; unbind_after says when
	CodeUnbindOff       = "unbind_off"        // 403: only the admin unbinds devices
	CodeReportsOff      = "reports_off"       // 403: the panel takes no problem reports
	CodeReportEmpty     = "report_empty"      // 422: neither text nor logs
	// 429: the subscription's reports of the hour or the day, or its tries of the hour, are
	// used up, or the panel is busy with other reports; retry_after (and Retry-After) says when.
	CodeReportLater = "report_later"
)

// maxRetryAfter bounds a wait the panel asks for: the longest it ever asks is a day (a report
// over the day's limit); anything longer is a broken answer, not a reason to stop for good.
const maxRetryAfter = 48 * time.Hour

// Error is an answer of the panel other than the endpoint's success.
type Error struct {
	Status int    // the HTTP status
	Code   string // the panel's {"code"}; "" without one (the ordinary 404 is a page, not JSON)
	// RetryAfter is how long to wait before asking again: the Retry-After of the answer or the
	// retry_after of report_later; 0 when the panel did not say.
	RetryAfter time.Duration
	// UnbindAfter is when unbinding is allowed again (unbind_cooldown); zero when not said.
	UnbindAfter time.Time
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("mikan panel: HTTP %d %s", e.Status, e.Code)
	}
	return fmt.Sprintf("mikan panel: HTTP %d", e.Status)
}

var (
	// ErrTooLarge is a report the client refused to send: its JSON is over MaxReportBody (the
	// panel would answer 413 too_large).
	ErrTooLarge = errors.New("mikan panel: report over the size limit")
	// ErrUnreachable wraps every failure to get an answer at all: no network, DNS, TLS, a
	// timeout, a cut connection. The app retries later; the panel refused nothing.
	ErrUnreachable = errors.New("panel unreachable")
)

// AsError returns the panel's refusal inside err; nil when err is something else (the panel was
// not reached, its answer did not read).
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}

// IsNotFound reports a 404: the panel has no such endpoint (older than #303 or #304, a mikan-sub
// edge without it, device reports turned off) or no such subscription or device. The app hides
// the feature instead of retrying.
func IsNotFound(err error) bool {
	e := AsError(err)
	return e != nil && e.Status == http.StatusNotFound
}

// errorOf reads a refusal: the status, the JSON code and the waits the panel names.
func errorOf(resp *http.Response) *Error {
	e := &Error{Status: resp.StatusCode, RetryAfter: retryAfterHeader(resp.Header.Get("Retry-After"))}
	var body struct {
		Code        string     `json:"code"`
		RetryAfter  int64      `json:"retry_after"`
		UnbindAfter *time.Time `json:"unbind_after"`
	}
	typ, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if typ == "application/json" && json.NewDecoder(io.LimitReader(resp.Body, smallMaxBytes)).Decode(&body) == nil {
		e.Code = body.Code
		if e.RetryAfter == 0 {
			e.RetryAfter = seconds(body.RetryAfter)
		}
		if body.UnbindAfter != nil {
			e.UnbindAfter = *body.UnbindAfter
		}
	}
	return e
}

// retryAfterHeader reads Retry-After: whole seconds as the panel sends them, or an HTTP date a
// proxy in front of it may put there; 0 when absent or unreadable.
func retryAfterHeader(v string) time.Duration {
	if v == "" {
		return 0
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		return seconds(n)
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return min(d.Round(time.Second), maxRetryAfter)
		}
	}
	return 0
}

// seconds is n seconds as a wait: 0 for none, at most maxRetryAfter.
func seconds(n int64) time.Duration {
	switch {
	case n <= 0:
		return 0
	case n >= int64(maxRetryAfter/time.Second):
		return maxRetryAfter
	}
	return time.Duration(n) * time.Second
}
