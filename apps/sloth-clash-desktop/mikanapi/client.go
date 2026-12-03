package mikanapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// API is what the app asks of the panel of one subscription. *Client speaks HTTP to it; tests
// put a fake in its place.
type API interface {
	// State is the subscription as the panel shows it to its app.
	State(ctx context.Context) (*State, error)
	// Changes says whether the servers of the app's profile changed since q.Since, the request
	// held up to q.Wait for a change.
	Changes(ctx context.Context, q ChangesQuery) (*Changes, error)
	// Unbind unbinds a bound device of the subscription by the subscriber's rules.
	Unbind(ctx context.Context, device int64) error
	// Report sends a problem report.
	Report(ctx context.Context, r Report) (*ReportReceipt, error)
	// Reach sends checks of the profile's servers.
	Reach(ctx context.Context, r ReachReport) (*ReachAnswer, error)
}

// How long one call may take: the panel answers at once but for a held changes request, which
// takes up to its wait more.
const (
	callTimeout = 20 * time.Second
	holdSlack   = 15 * time.Second
)

// The most of an answer's body the client reads: an account with a long device list stays far
// below stateMaxBytes; every other answer is a few fields.
const (
	stateMaxBytes = 1 << 20
	smallMaxBytes = 16 << 10
)

// ErrNotHTTPS refuses a subscription link that is not https: its token is the bearer of the app
// endpoints and does not travel in the clear.
var ErrNotHTTPS = errors.New("mikan panel: the subscription link is not https")

// Client is the HTTP client of one subscription's app endpoints.
type Client struct {
	base     string // "https://host/<sub_path>/<token>": the link without query, fragment and user
	hc       *http.Client
	identity func(*http.Request)
}

var _ API = (*Client)(nil)

// New makes the client of the panel a subscription link belongs to: its endpoints are the link's
// path and "/app/<name>". identity puts on each request the headers of the subscription fetch
// (User-Agent, X-Hwid, the device's, AppHeader and FeaturesHeader): the panel recognizes the
// device by them and rebuilds that very profile, and answers nothing without AppHeader. hc nil
// uses http.DefaultTransport. Redirects are never followed: the token travels in the path and
// must not reach another host.
func New(subscriptionURL string, hc *http.Client, identity func(*http.Request)) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(subscriptionURL))
	if err != nil || u.Host == "" {
		return nil, errors.New("mikan panel: bad subscription link")
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, ErrNotHTTPS
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	if path == "" {
		return nil, errors.New("mikan panel: the subscription link has no token")
	}
	c := &http.Client{}
	if hc != nil {
		*c = *hc
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{base: "https://" + u.Host + path, hc: c, identity: identity}, nil
}

// State asks GET state.
func (c *Client) State(ctx context.Context) (*State, error) {
	var out State
	if err := c.call(ctx, http.MethodGet, "state", nil, nil, callTimeout, http.StatusOK, stateMaxBytes, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Changes asks GET changes?since=&wait=&format=.
func (c *Client) Changes(ctx context.Context, q ChangesQuery) (*Changes, error) {
	wait := min(max(q.Wait, 0), MaxWait).Truncate(time.Second)
	v := url.Values{}
	if q.Since != "" {
		v.Set("since", q.Since)
	}
	v.Set("wait", strconv.Itoa(int(wait/time.Second)))
	if q.Format != "" {
		v.Set("format", q.Format)
	}
	var out Changes
	if err := c.call(ctx, http.MethodGet, "changes", v, nil, callTimeout+wait+holdSlack, http.StatusOK, smallMaxBytes, &out); err != nil {
		return nil, err
	}
	out.Next = max(out.Next, 0)
	return &out, nil
}

// Unbind asks POST devices/<id>/unbind; nil on the panel's 204.
func (c *Client) Unbind(ctx context.Context, device int64) error {
	if device <= 0 {
		return fmt.Errorf("mikan panel: bad device id %d", device)
	}
	return c.call(ctx, http.MethodPost, "devices/"+strconv.FormatInt(device, 10)+"/unbind", nil, nil, callTimeout, http.StatusNoContent, 0, nil)
}

// Report asks POST report; ErrTooLarge without asking when the JSON is over MaxReportBody.
func (c *Client) Report(ctx context.Context, r Report) (*ReportReceipt, error) {
	body, err := encodeJSON(r)
	if err != nil {
		return nil, err
	}
	if len(body) > MaxReportBody {
		return nil, ErrTooLarge
	}
	var out ReportReceipt
	if err := c.call(ctx, http.MethodPost, "report", nil, body, callTimeout, http.StatusCreated, smallMaxBytes, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Reach asks POST reach with 1..MaxReachResults results and the time of their profile: the
// panel refuses a report without either (400).
func (c *Client) Reach(ctx context.Context, r ReachReport) (*ReachAnswer, error) {
	if len(r.Results) == 0 || len(r.Results) > MaxReachResults {
		return nil, fmt.Errorf("mikan panel: a reach report holds 1..%d results, not %d", MaxReachResults, len(r.Results))
	}
	if r.ProfileAt < 1 {
		return nil, errors.New("mikan panel: a reach report names no time of its profile")
	}
	body, err := encodeJSON(r)
	if err != nil {
		return nil, err
	}
	var out ReachAnswer
	if err := c.call(ctx, http.MethodPost, "reach", nil, body, callTimeout, http.StatusOK, smallMaxBytes, &out); err != nil {
		return nil, err
	}
	out.Next = max(out.Next, 0)
	return &out, nil
}

// call makes one request of the app endpoint name and reads its answer into out (nil: none is
// read) when the status is want; any other status is an *Error.
func (c *Client) call(ctx context.Context, method, name string, query url.Values, body []byte, timeout time.Duration, want int, limit int64, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	target := c.base + "/app/" + name
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		return fmt.Errorf("mikan panel: %s: %w", name, err)
	}
	if c.identity != nil {
		c.identity(req)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("mikan panel: %s: %w: %w", name, ErrUnreachable, withoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		e := errorOf(resp)
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, smallMaxBytes))
		return e
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, smallMaxBytes))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(out); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || ctx.Err() != nil {
			// The answer was cut on the way: the panel was not heard, it said nothing wrong.
			return fmt.Errorf("mikan panel: %s: %w: %w", name, ErrUnreachable, err)
		}
		return fmt.Errorf("mikan panel: %s: bad answer: %w", name, err)
	}
	return nil
}

// withoutURL drops the request URL net/http puts into its errors: it holds the subscription's
// token, and these errors reach logs and the screen.
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// encodeJSON is v as the panel reads it, without HTML escaping: "<" in logs stays one byte
// instead of six, which keeps a report within MaxReportBody.
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
