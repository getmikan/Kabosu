package mikanapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testToken = "AbCdEfGhIjKlMnOpQrStUvWx"

// panel is a test panel: it records the last request and answers with handle.
type panel struct {
	srv    *httptest.Server
	last   *http.Request
	body   []byte
	handle func(w http.ResponseWriter, r *http.Request)
}

func newPanel(t *testing.T, handle func(w http.ResponseWriter, r *http.Request)) *panel {
	t.Helper()
	p := &panel{handle: handle}
	p.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.last = r
		p.body, _ = io.ReadAll(r.Body)
		p.handle(w, r)
	}))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *panel) client(t *testing.T, link string) *Client {
	t.Helper()
	c, err := New(link, p.srv.Client(), func(r *http.Request) {
		r.Header.Set("User-Agent", "kabosu://")
		r.Header.Set(AppHeader, AppValue("0.2.0"))
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (p *panel) link() string { return p.srv.URL + "/sub/" + testToken }

func answer(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func TestNewDerivesTheEndpointsFromTheLink(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		answer(w, 200, `{"changed":false,"version":"1.0123456789abcdef","next":30}`)
	})
	// "/app/<name>" goes after the link's path, without its query, whatever the
	// path: the old link of a client imported from another panel too, with
	// the client's type after the token.
	for link, path := range map[string]string{
		"/sub/" + testToken + "/?format=clash#frag": "/sub/" + testToken + "/app/changes",
		"/" + testToken: "/" + testToken + "/app/changes",
		"/sub/" + testToken + "/clash?format=clash":          "/sub/" + testToken + "/clash/app/changes",
		"/api/sub/" + testToken + "/mihomo/":                 "/api/sub/" + testToken + "/mihomo/app/changes",
		"/s3cr3t/" + testToken + "?type=clash&flag=meta#top": "/s3cr3t/" + testToken + "/app/changes",
	} {
		withUser := strings.Replace(p.srv.URL, "https://", "https://user:pass@", 1) + link
		if _, err := p.client(t, withUser).Changes(context.Background(), ChangesQuery{}); err != nil {
			t.Fatal(err)
		}
		if got := p.last.URL.Path; got != path {
			t.Fatalf("%s: path %q, want %q", link, got, path)
		}
		if q := p.last.URL.Query(); q.Has("type") || q.Has("flag") || p.last.Header.Get("Authorization") != "" {
			t.Fatalf("%s: the link's query or user went along: %v %v", link, p.last.URL, p.last.Header)
		}
	}
	if p.last.Header.Get(AppHeader) != "kabosu/0.2.0" || p.last.Header.Get("User-Agent") != "kabosu://" {
		t.Fatalf("identity headers missing: %v", p.last.Header)
	}
	for _, bad := range []string{"http://example.com/sub/" + testToken, "https:///sub", "https://example.com/", "::"} {
		if _, err := New(bad, nil, nil); err == nil {
			t.Fatalf("New(%q) took a link the app endpoints cannot use", bad)
		}
	}
	if _, err := New("http://example.com/sub/"+testToken, nil, nil); !errors.Is(err, ErrNotHTTPS) {
		t.Fatalf("plain http: %v, want ErrNotHTTPS", err)
	}
}

func TestStateReadsThePanelJSONAndIgnoresUnknownFields(t *testing.T) {
	const body = `{"name":"Ivan","brand":"Mikan VPN","support_url":"https://t.me/mikan_support","state":"active",
	 "expires_at":"2026-12-31T21:00:00Z","resets_at":"2026-12-15T00:00:00Z",
	 "traffic":{"up":104857600,"down":2147483648,"limit":53687091200,"left":51434766336},
	 "plan":{"id":2,"name":"Month"},"speed_limit":50,
	 "devices":{"binding":true,"limit":3,"mode":"bound",
	   "list":[{"id":41,"name":"","os":"Windows","os_version":"11","model":"ThinkPad","app":"kabosu://","shared":false,
	            "created_at":"2026-11-01T10:00:00Z","last_seen":"2026-12-03T09:00:00Z","used":2252341248,"this":true}],
	   "unbind":{"limit":1,"days":1,"left":0,"after":"2026-12-04T09:00:00Z","return_hours":24}},
	 "balance":{"amount":15000,"currency":"RUB"},
	 "renew":{"via":"web","url":"https://vpn.example.com/s/AbCdEfGhIjKlMnOpQrStUvWx#shop"},
	 "payment_access":{"until":"2026-12-06T21:00:00Z","left":104857600},
	 "reports":true,"something_new":{"x":1}}`
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) { answer(w, 200, body) })
	st, err := p.client(t, p.link()).State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.last.Method != http.MethodGet || !strings.HasSuffix(p.last.URL.Path, "/app/state") {
		t.Fatalf("asked %s %s", p.last.Method, p.last.URL.Path)
	}
	d := st.Devices
	switch {
	case st.Name != "Ivan" || st.State != StateActive || st.ExpiresAt == nil || st.ExpiresAt.Year() != 2026:
		t.Fatalf("head: %+v", st)
	case st.Traffic.Limit == nil || *st.Traffic.Limit != 53687091200 || st.Traffic.Left != 51434766336:
		t.Fatalf("traffic: %+v", st.Traffic)
	case st.Plan == nil || st.Plan.Name != "Month" || st.SpeedLimit != 50:
		t.Fatalf("plan: %+v %d", st.Plan, st.SpeedLimit)
	case !d.Binding || len(d.List) != 1 || !d.List[0].This || d.List[0].Used != 2252341248 || d.Unbind.After == nil || d.Unbind.ReturnHours != 24:
		t.Fatalf("devices: %+v", d)
	case st.Balance == nil || st.Balance.Amount != 15000 || st.Renew == nil || st.Renew.Via != RenewWeb:
		t.Fatalf("balance/renew: %+v %+v", st.Balance, st.Renew)
	case st.PaymentAccess == nil || st.PaymentAccess.Left != 104857600 || !st.Reports:
		t.Fatalf("payment access/reports: %+v %v", st.PaymentAccess, st.Reports)
	}
}

func TestChangesSendsTheQuestion(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		answer(w, 200, `{"changed":true,"version":"7.0123456789abcdef","next":-5}`)
	})
	ch, err := p.client(t, p.link()).Changes(context.Background(), ChangesQuery{Since: "6.0123456789abcdef", Wait: 45 * time.Second, Format: "clash"})
	if err != nil {
		t.Fatal(err)
	}
	q := p.last.URL.Query()
	if q.Get("since") != "6.0123456789abcdef" || q.Get("wait") != "20" || q.Get("format") != "clash" {
		t.Fatalf("query %v: since, wait capped at 20, format", q)
	}
	if !ch.Changed || ch.Version != "7.0123456789abcdef" || ch.Next != 0 {
		t.Fatalf("answer %+v (a negative next reads as at once)", ch)
	}
	if _, err := p.client(t, p.link()).Changes(context.Background(), ChangesQuery{}); err != nil {
		t.Fatal(err)
	}
	if q := p.last.URL.Query(); q.Has("since") || q.Get("wait") != "0" || q.Has("format") {
		t.Fatalf("empty question asked %v", q)
	}
}

// The version is a millisecond clock, 13 digits today and up to 19, and a
// fingerprint: kept whole as a string and sent back byte for byte.
func TestChangesKeepsTheVersionWhole(t *testing.T) {
	for _, version := range []string{"1796256000123.0f9e8d7c6b5a4932", "9223372036854775807.0123456789abcdef"} {
		p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
			answer(w, 200, `{"changed":false,"version":"`+version+`","next":30}`)
		})
		c := p.client(t, p.link())
		ch, err := c.Changes(context.Background(), ChangesQuery{Since: "0.0123456789abcdef"})
		if err != nil || ch.Version != version || ch.Next != 30 {
			t.Fatalf("answer %+v %v", ch, err)
		}
		if _, err := c.Changes(context.Background(), ChangesQuery{Since: ch.Version}); err != nil {
			t.Fatal(err)
		}
		if raw := p.last.URL.RawQuery; !strings.Contains("&"+raw+"&", "&since="+version+"&") {
			t.Fatalf("since went as %q, want %q byte for byte", raw, version)
		}
	}
}

func TestUnbindReport(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/app/devices/41/unbind"):
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/app/report"):
			answer(w, http.StatusCreated, `{"id":9}`)
		default:
			http.NotFound(w, r)
		}
	})
	c := p.client(t, p.link())
	if err := c.Unbind(context.Background(), 41); err != nil {
		t.Fatal(err)
	}
	if p.last.Method != http.MethodPost || len(p.body) != 0 {
		t.Fatalf("unbind: %s with %d bytes", p.last.Method, len(p.body))
	}
	if err := c.Unbind(context.Background(), 0); err == nil {
		t.Fatal("device 0 was asked for")
	}
	rc, err := c.Report(context.Background(), Report{Text: "no <internet>", Logs: "a\nb"})
	if err != nil || rc.ID != 9 {
		t.Fatalf("report: %+v %v", rc, err)
	}
	if p.last.Header.Get("Content-Type") != "application/json" || string(p.body) != `{"text":"no <internet>","logs":"a\nb"}` {
		t.Fatalf("report body %q (%s)", p.body, p.last.Header.Get("Content-Type"))
	}
	if _, err := c.Report(context.Background(), Report{Logs: strings.Repeat("x", MaxReportBody)}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized report: %v", err)
	}
	if got, want := (Report{Text: "a<b", Logs: `"q"`}).Size(), len(`{"text":"a<b","logs":"\"q\""}`); got != want {
		t.Fatalf("Size = %d, want %d (no HTML escaping, quotes escaped)", got, want)
	}
}

func TestReach(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {
		answer(w, 200, `{"accepted":1,"stale":1,"ignored":0,"counted":true,"next":912}`)
	})
	c := p.client(t, p.link())
	results := []ReachResult{
		{Proxy: "NL", Server: "nl.example.com", Port: 443, SNI: "www.example.com", Result: OK, Ms: 143},
		{Proxy: "NL2", Server: "nl.example.com", Port: 8443, Result: Timeout},
	}
	ans, err := c.Reach(context.Background(), ReachReport{ProfileAt: 1796290812, Results: results})
	if err != nil || ans.Stale != 1 || ans.Next != 912 || !ans.Counted {
		t.Fatalf("reach: %+v %v", ans, err)
	}
	want := `{"profile_at":1796290812,"results":[{"proxy":"NL","server":"nl.example.com","port":443,"sni":"www.example.com","result":"ok","ms":143},` +
		`{"proxy":"NL2","server":"nl.example.com","port":8443,"result":"timeout"}]}`
	if string(p.body) != want {
		t.Fatalf("body\n got %s\nwant %s (no network the device does not know, no sni or ms a result has not)", p.body, want)
	}
	// The types the panel wants: profile_at, port, asn and ms numbers, the
	// codes and names strings.
	_, err = c.Reach(context.Background(), ReachReport{Network: &Network{MCC: "250", MNC: "01", ASN: 8359, Operator: "MTS RUS", Country: "RU", Region: "RU-MOW"},
		ProfileAt: 1796290812, Results: results[:1]})
	if err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Network   map[string]any   `json:"network"`
		ProfileAt any              `json:"profile_at"`
		Results   []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(p.body, &sent); err != nil {
		t.Fatal(err)
	}
	for key, v := range map[string]any{"profile_at": sent.ProfileAt, "port": sent.Results[0]["port"], "ms": sent.Results[0]["ms"], "asn": sent.Network["asn"]} {
		if _, number := v.(float64); !number {
			t.Fatalf("%s is %T, not a number: %s", key, v, p.body)
		}
	}
	for _, key := range []string{"mcc", "mnc", "operator", "country", "region"} {
		if _, text := sent.Network[key].(string); !text {
			t.Fatalf("network %s is not a string: %s", key, p.body)
		}
	}
	for _, bad := range []ReachReport{{ProfileAt: 1796290812}, {ProfileAt: 1796290812, Results: make([]ReachResult, MaxReachResults+1)}, {Results: results}} {
		if _, err := c.Reach(context.Background(), bad); err == nil {
			t.Fatalf("a report the panel refuses was sent: %d results, profile_at %d", len(bad.Results), bad.ProfileAt)
		}
	}
}

func TestRefusalsAreReadAsErrors(t *testing.T) {
	cases := []struct {
		name    string
		handle  func(w http.ResponseWriter, r *http.Request)
		call    func(c *Client) error
		status  int
		code    string
		wait    time.Duration
		after   bool
		notFind bool
	}{
		{name: "older panel", handle: http.NotFound, call: func(c *Client) error { _, err := c.State(context.Background()); return err }, status: 404, notFind: true},
		{name: "rate", handle: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "17")
			answer(w, 429, `{"code":"too_many_requests"}`)
		}, call: func(c *Client) error { _, err := c.State(context.Background()); return err }, status: 429, code: CodeTooManyRequests, wait: 17 * time.Second},
		{name: "cooldown", handle: func(w http.ResponseWriter, r *http.Request) {
			answer(w, 429, `{"code":"unbind_cooldown","unbind_after":"2026-12-04T09:00:00Z"}`)
		}, call: func(c *Client) error { return c.Unbind(context.Background(), 5) }, status: 429, code: CodeUnbindCooldown, after: true},
		{name: "report later", handle: func(w http.ResponseWriter, r *http.Request) {
			answer(w, 429, `{"code":"report_later","retry_after":3600}`)
		}, call: func(c *Client) error { _, err := c.Report(context.Background(), Report{Text: "x"}); return err }, status: 429, code: CodeReportLater, wait: time.Hour},
		{name: "reports off", handle: func(w http.ResponseWriter, r *http.Request) { answer(w, 403, `{"code":"reports_off"}`) },
			call: func(c *Client) error { _, err := c.Report(context.Background(), Report{Text: "x"}); return err }, status: 403, code: CodeReportsOff},
		{name: "absurd wait", handle: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "99999999999999")
			answer(w, 429, `{"code":"too_many_requests"}`)
		}, call: func(c *Client) error { _, err := c.State(context.Background()); return err }, status: 429, code: CodeTooManyRequests, wait: maxRetryAfter},
		{name: "mikan-sub busy", handle: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "subscription service busy", http.StatusServiceUnavailable)
		}, call: func(c *Client) error {
			_, err := c.Reach(context.Background(), ReachReport{ProfileAt: 1, Results: []ReachResult{{Proxy: "x", Server: "s", Port: 1, Result: OK}}})
			return err
		}, status: 503, wait: time.Minute},
		{name: "report later, the panel busy", handle: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "60")
			answer(w, 429, `{"code":"report_later","retry_after":60}`)
		}, call: func(c *Client) error { _, err := c.Report(context.Background(), Report{Text: "x"}); return err }, status: 429, code: CodeReportLater, wait: time.Minute},
		{name: "redirect", handle: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://elsewhere.example.com/steal", http.StatusFound)
		}, call: func(c *Client) error { _, err := c.State(context.Background()); return err }, status: 302},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPanel(t, tc.handle)
			err := tc.call(p.client(t, p.link()))
			e := AsError(err)
			if e == nil {
				t.Fatalf("err %v is no *Error", err)
			}
			if e.Status != tc.status || e.Code != tc.code || e.RetryAfter != tc.wait || e.UnbindAfter.IsZero() == tc.after || IsNotFound(err) != tc.notFind {
				t.Fatalf("got %+v", e)
			}
		})
	}
}

func TestTransportErrorsDoNotCarryTheToken(t *testing.T) {
	p := newPanel(t, func(w http.ResponseWriter, r *http.Request) {})
	c := p.client(t, p.link())
	p.srv.Close()
	_, err := c.State(context.Background())
	if err == nil || AsError(err) != nil || !errors.Is(err, ErrUnreachable) {
		t.Fatalf("closed panel: %v", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Fatalf("error leaks the token: %v", err)
	}
}

func TestHeaders(t *testing.T) {
	for in, want := range map[string]string{"0.2.0": "kabosu/0.2.0", " V0.2.1-Beta.1 ": "kabosu/0.2.1-beta.1", "dev": "kabosu/0.0.0", "": "kabosu/0.0.0"} {
		if got := AppValue(in); got != want {
			t.Fatalf("AppValue(%q) = %q, want %q", in, got, want)
		}
	}
	h := http.Header{}
	if IsPanel(h) || ConnOf(h) != "" {
		t.Fatal("an empty answer is a panel's")
	}
	h.Set("X-Mikan-Groups", "base64:e30=")
	if !IsPanel(h) {
		t.Fatal("X-Mikan-Groups is a panel's header")
	}
	for v, want := range map[string]string{
		"1043.0f9e8d7c6b5a4932":                 "1043.0f9e8d7c6b5a4932",
		"0.0f9e8d7c6b5a4932":                    "0.0f9e8d7c6b5a4932",
		"1796256000123.0f9e8d7c6b5a4932":        "1796256000123.0f9e8d7c6b5a4932",       // a millisecond clock today: 13 digits
		"9223372036854775807.0f9e8d7c6b5a4932":  "9223372036854775807.0f9e8d7c6b5a4932", // the panel's largest: 19
		"9223372036854775808.0f9e8d7c6b5a4932":  "",                                     // past the panel's int64
		"10000000000000000000.0f9e8d7c6b5a4932": "",                                     // 20 digits
		"01796256000123.0f9e8d7c6b5a4932":       "",                                     // a leading zero the panel never writes
		"1043.0F9E8D7C6B5A4932":                 "",
		"x.0f9e8d7c6b5a4932":                    "",
		"1043":                                  "",
	} {
		h.Set(ConnHeader, v)
		if got := ConnOf(h); got != want {
			t.Fatalf("ConnOf(%q) = %q, want %q", v, got, want)
		}
	}
}
