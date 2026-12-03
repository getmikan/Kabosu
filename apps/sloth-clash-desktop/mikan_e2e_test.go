package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

// End to end against the final panel: mikan's /app/ router (internal/panel/
// subsrc/app*.go and legacy.go) and its edge, mikan-sub (internal/subrelay).
// The app's own code and the real client with its identity headers talk TLS
// to a server that answers as they do: JSON with a code for a refusal of an
// app endpoint; the ordinary HTML 404 for an unknown path, a request without
// X-Mikan-App and a panel older than the endpoints; mikan-sub's plain-text 503
// with Retry-After when it has no slot for a report.

// mikanE2EToken is the subscription token of these tests.
const mikanE2EToken = "AbCdEfGhIjKlMnOpQrStUvWx"

// mikanE2EOwnApp is X-Mikan-App as the panel takes it (mikan apps.ParseOwn).
var mikanE2EOwnApp = regexp.MustCompile(`^(mikan|kabosu)/[0-9][0-9a-z.+-]{0,31}$`)

// mikanE2ELink is where the panel serves a subscription's app endpoints: after
// its own link, "/sub/<token>", or after the old link of a client imported from
// another panel, which has the client's type after the token
// ("/sub/<token>/clash", "/api/sub/<token>/mihomo"), "/app/<name>".
var mikanE2ELink = regexp.MustCompile(`^/(?:api/)?sub/` + mikanE2EToken + `(?:/[A-Za-z0-9_-]+)?/app/(.+)$`)

// mikanE2ERequest is what the app sent to an endpoint.
type mikanE2ERequest struct {
	ctx      context.Context // done once the app gave up on the request
	method   string
	path     string // the whole path asked
	name     string // the endpoint: the path after /app/
	query    url.Values
	rawQuery string // the query as it was sent, byte for byte
	header   http.Header
	body     []byte
}

// mikanE2EAnswer is the panel's answer: a JSON body, none (204) or, for a 404
// without a body, the panel's HTML page; for a 503 without one, mikan-sub's
// text.
type mikanE2EAnswer struct {
	status     int
	body       string
	retryAfter string
}

// mikanE2ENotFound is the panel's ordinary 404, a page and not JSON.
var mikanE2ENotFound = mikanE2EAnswer{status: http.StatusNotFound}

// mikanE2EBusy is mikan-sub's answer to a report while its slots for reports
// are full (subrelay reportRetry).
var mikanE2EBusy = mikanE2EAnswer{status: http.StatusServiceUnavailable, retryAfter: "60"}

// mikanE2EPanel serves the app endpoints of mikanE2EToken over TLS: answer
// decides each request that passed the panel's gate.
func mikanE2EPanel(t *testing.T, answer func(mikanE2ERequest) mikanE2EAnswer) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := mikanE2ELink.FindStringSubmatch(r.URL.Path)
		own := strings.ToLower(strings.TrimSpace(r.Header.Get(mikanapi.AppHeader)))
		if m == nil || !mikanE2EOwnApp.MatchString(own) {
			mikanE2EWrite(w, mikanE2ENotFound)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, mikanapi.MaxReportBody+1))
		w.Header().Set("Cache-Control", "no-store")
		mikanE2EWrite(w, answer(mikanE2ERequest{ctx: r.Context(), method: r.Method, path: r.URL.Path, name: m[1], query: r.URL.Query(),
			rawQuery: r.URL.RawQuery, header: r.Header.Clone(), body: body}))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func mikanE2EWrite(w http.ResponseWriter, a mikanE2EAnswer) {
	if a.retryAfter != "" {
		w.Header().Set("Retry-After", a.retryAfter)
	}
	switch {
	case a.body != "":
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.body)
	case a.status == http.StatusNotFound:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "<!doctype html><title>404</title>")
	case a.status == http.StatusServiceUnavailable:
		http.Error(w, "subscription service busy", a.status)
	default:
		w.WriteHeader(a.status)
	}
}

// mikanE2ECall is a request the test answers itself.
type mikanE2ECall struct {
	r     mikanE2ERequest
	reply chan mikanE2EAnswer
}

// mikanE2EHeld is a panel whose every answer the test gives (mikanE2ENext).
func mikanE2EHeld(t *testing.T) (*httptest.Server, chan mikanE2ECall) {
	calls := make(chan mikanE2ECall)
	srv := mikanE2EPanel(t, func(r mikanE2ERequest) mikanE2EAnswer {
		c := mikanE2ECall{r: r, reply: make(chan mikanE2EAnswer, 1)}
		select {
		case calls <- c:
		case <-r.ctx.Done():
			return mikanE2ENotFound
		}
		select {
		case a := <-c.reply:
			return a
		case <-r.ctx.Done():
			return mikanE2ENotFound
		}
	})
	return srv, calls
}

func mikanE2ENext(t *testing.T, calls chan mikanE2ECall) mikanE2ECall {
	t.Helper()
	select {
	case c := <-calls:
		return c
	case <-time.After(mikanWatchWait):
		t.Fatal("the panel was not asked")
		return mikanE2ECall{}
	}
}

// mikanE2EApp is an app whose active profile is a subscription of srv's
// panel, the panel client the real one (it trusts srv's certificate).
func mikanE2EApp(t *testing.T, id string, srv *httptest.Server) (*App, Profile, string) {
	t.Helper()
	prev := newMikanAPI
	newMikanAPI = func(link string) (mikanapi.API, error) {
		return mikanapi.New(link, srv.Client(), applyMikanAppHeaders)
	}
	t.Cleanup(func() { newMikanAPI = prev })
	p, dir := mikanWatchProfile(t, id)
	p.URL = srv.URL + "/sub/" + mikanE2EToken + "?format=clash"
	return mikanWatchApp(p), p, dir
}

// mikanE2EIdentity checks that an app call carries the subscription fetch's
// headers: the app, the features, the User-Agent, the device and, while the
// switch lets it, the HWID.
func mikanE2EIdentity(t *testing.T, r mikanE2ERequest, hwid bool) {
	t.Helper()
	h := r.header
	if h.Get(mikanapi.AppHeader) != mikanapi.AppValue(AppVersion) || h.Get(mikanapi.FeaturesHeader) != mikanapi.Features ||
		h.Get("User-Agent") != subscriptionUserAgentCurrent() || h.Get("X-Device-Os") == "" || h.Get("Accept") != "application/json" {
		t.Fatalf("%s %s: headers %v", r.method, r.name, h)
	}
	want := ""
	if hwid {
		want = subscriptionDeviceIdentityCurrent().HWID
	}
	if got := h.Get("X-Hwid"); got != want {
		t.Fatalf("%s %s: X-Hwid %q, want %q", r.method, r.name, got, want)
	}
}

// mikanE2EJSON checks that a request sent JSON, and returns its fields.
func mikanE2EJSON(t *testing.T, r mikanE2ERequest) map[string]any {
	t.Helper()
	if r.header.Get("Content-Type") != "application/json" {
		t.Fatalf("%s %s: Content-Type %q", r.method, r.name, r.header.Get("Content-Type"))
	}
	var out map[string]any
	if err := json.Unmarshal(r.body, &out); err != nil {
		t.Fatalf("%s %s: body %q: %v", r.method, r.name, r.body, err)
	}
	return out
}

// mikanE2EState is GET state as the panel shows it, with a field this app
// does not know; the device is marked this one when this.
func mikanE2EState(this bool) string {
	return fmt.Sprintf(`{"name":"Ivan","brand":"Mikan VPN","support_url":"https://t.me/mikan_support","state":"active",
		"expires_at":"2026-12-31T21:00:00Z","resets_at":"2026-12-15T00:00:00Z",
		"traffic":{"up":104857600,"down":2147483648,"limit":53687091200,"left":51434766336},
		"plan":{"id":2,"name":"Month"},
		"devices":{"binding":true,"limit":3,"mode":"bound",
			"list":[{"id":41,"name":"","os":"windows","os_version":"11","model":"PC","app":"kabosu://","shared":false,
				"created_at":"2026-11-01T10:00:00Z","last_seen":"2026-12-03T09:00:00Z","used":2252341248,"this":%t}],
			"unbind":{"limit":1,"days":1,"left":1,"return_hours":24}},
		"balance":{"amount":15000,"currency":"RUB"},
		"renew":{"via":"web","url":"https://vpn.example.com/s3cr3t/AbCdEfGhIjKlMnOpQrStUvWx#shop"},
		"reports":true,"groups_soon":{"x":1}}`, this)
}

// mikanE2EBody is a profile as the panel serves it to Kabosu (mikan
// internal/sub/mihomo/proxy.go): the TLS name under servername for VLESS and
// under sni for the rest; TrustTunnel's without tls: true, as it is TLS by
// itself.
const mikanE2EBody = `proxies:
  - {name: "NL Reality", type: vless, server: nl.example.test, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, servername: www.example.com, network: tcp, client-fingerprint: chrome, reality-opts: {public-key: k, short-id: ab}}
  - {name: "NL Trojan", type: trojan, server: nl.example.test, port: 8443, password: secret, tls: true, sni: trojan.example.com, network: tcp}
  - {name: "DE SS", type: ss, server: de.example.test, port: 8388, cipher: aes-128-gcm, password: secret}
  - {name: "HY2", type: hysteria2, server: hy.example.test, port: 443, password: secret, sni: hy.example.com}
  - {name: "TT", type: trusttunnel, server: tt.example.test, port: 443, username: u, password: secret, sni: tt.example.com}
proxy-groups:
  - {name: Main, type: select, proxies: ["NL Reality", "NL Trojan", "DE SS", "HY2", "TT", DIRECT]}
rules:
  - MATCH,Main
`

// mikanE2EServer is a server of mikanE2EBody as the panel holds it.
type mikanE2EServer struct {
	server string
	port   int
	sni    string // the TLS name the profile gives it; "" none
	// changedAt is when the admin last changed it (its inbound's updated_at),
	// unix seconds.
	changedAt int64
}

// mikanE2EServers are the panel's servers of mikanE2EBody, last changed at
// changedAt.
func mikanE2EServers(changedAt int64) map[string]mikanE2EServer {
	return map[string]mikanE2EServer{
		"NL Reality": {server: "nl.example.test", port: 443, sni: "www.example.com", changedAt: changedAt},
		"NL Trojan":  {server: "nl.example.test", port: 8443, sni: "trojan.example.com", changedAt: changedAt},
		"DE SS":      {server: "de.example.test", port: 8388, changedAt: changedAt},
		"HY2":        {server: "hy.example.test", port: 443, sni: "hy.example.com", changedAt: changedAt},
		"TT":         {server: "tt.example.test", port: 443, sni: "tt.example.com", changedAt: changedAt},
	}
}

// mikanE2EReachPanel answers POST app/reach as the final panel does (mikan
// internal/panel/subsrc/app_reach.go): JSON whose fields have the panel's
// types, 1 to 256 results and profile_at, from 1 to 10 minutes past the
// panel's clock, or 400. An entry of no server of the profile, repeated,
// without its proxy, server, port or result, or without the TLS name the
// profile gives its server, is ignored; one dialed another way than the
// profile gives it, or of a server changed after profile_at, is stale.
type mikanE2EReachPanel struct {
	now     func() time.Time // the panel's clock
	servers map[string]mikanE2EServer
}

// mikanE2EReachBody is a report as the panel reads it: a field of another type
// fails it.
type mikanE2EReachBody struct {
	Network *struct {
		MCC      string `json:"mcc"`
		MNC      string `json:"mnc"`
		ASN      int64  `json:"asn"`
		Operator string `json:"operator"`
		Country  string `json:"country"`
		Region   string `json:"region"`
	} `json:"network"`
	ProfileAt float64 `json:"profile_at"`
	Results   []struct {
		Proxy  string  `json:"proxy"`
		Server string  `json:"server"`
		Port   int     `json:"port"`
		SNI    string  `json:"sni"`
		Result string  `json:"result"`
		Ms     float64 `json:"ms"`
	} `json:"results"`
}

func (p *mikanE2EReachPanel) answer(r mikanE2ERequest) mikanE2EAnswer {
	bad := mikanE2EAnswer{status: http.StatusBadRequest, body: `{"code":"bad_request"}`}
	if typ, _, _ := mime.ParseMediaType(r.header.Get("Content-Type")); typ != "application/json" {
		return bad
	}
	var body mikanE2EReachBody
	if json.Unmarshal(r.body, &body) != nil || len(body.Results) == 0 || len(body.Results) > mikanapi.MaxReachResults ||
		body.ProfileAt < 1 || body.ProfileAt > float64(p.now().Add(10*time.Minute).Unix()) {
		return bad
	}
	var a mikanapi.ReachAnswer
	seen := map[string]bool{}
	for _, res := range body.Results {
		s, known := p.servers[res.Proxy]
		repeated := seen[res.Proxy]
		seen[res.Proxy] = true
		switch {
		case res.Proxy == "" || len(res.Proxy) > 256 || res.Server == "" || res.Port == 0 || res.Result == "" || repeated || !known:
			a.Ignored++
		case res.SNI == "" && s.sni != "":
			a.Ignored++
		case s.changedAt > int64(body.ProfileAt) || !strings.EqualFold(res.Server, s.server) || res.Port != s.port ||
			s.sni != "" && !strings.EqualFold(res.SNI, s.sni):
			a.Stale++
		default:
			a.Accepted++
		}
	}
	a.Counted, a.Next = a.Accepted > 0, 912
	out, err := json.Marshal(a)
	if err != nil {
		return mikanE2EAnswer{status: http.StatusInternalServerError, body: `{"code":"internal"}`}
	}
	return mikanE2EAnswer{status: http.StatusOK, body: string(out)}
}

// The emulator refuses and counts as the panel does (mikan app_reach_test.go):
// else the tests of the app against it would prove nothing.
func TestMikanE2EReachPanelIsThePanels(t *testing.T) {
	panel := &mikanE2EReachPanel{now: func() time.Time { return time.Unix(1_800_000_000, 0) },
		servers: map[string]mikanE2EServer{"x": {server: "vpn.example.com", port: 443, sni: "x.example.com", changedAt: 1_799_999_000}}}
	post := func(typ, body string) mikanE2EAnswer {
		h := http.Header{}
		h.Set("Content-Type", typ)
		return panel.answer(mikanE2ERequest{header: h, body: []byte(body)})
	}
	one := `{"proxy":"x","server":"vpn.example.com","port":443,"sni":"x.example.com","result":"ok","ms":12.6}`
	at := `"profile_at":1800000000,`
	for what, body := range map[string]string{
		"no time of the profile":        `{"results":[` + one + `]}`,
		"the time as text":              `{"profile_at":"1800000000","results":[` + one + `]}`,
		"the time in milliseconds":      `{"profile_at":1800000000000,"results":[` + one + `]}`,
		"a time past the panel's clock": `{"profile_at":1800000601,"results":[` + one + `]}`,
		"a port as text":                `{` + at + `"results":[{"proxy":"x","server":"s","port":"443","result":"ok"}]}`,
		"an MCC as a number":            `{` + at + `"network":{"mcc":250},"results":[` + one + `]}`,
		"an ASN as text":                `{` + at + `"network":{"asn":"8359"},"results":[` + one + `]}`,
		"no results":                    `{` + at + `"results":[]}`,
	} {
		if a := post("application/json", body); a.status != http.StatusBadRequest {
			t.Errorf("%s: %d %s", what, a.status, a.body)
		}
	}
	if a := post("text/plain", `{`+at+`"results":[`+one+`]}`); a.status != http.StatusBadRequest {
		t.Errorf("text: %d %s", a.status, a.body)
	}
	answer := func(a mikanapi.ReachAnswer) string {
		a.Counted, a.Next = a.Accepted > 0, 912
		b, _ := json.Marshal(a)
		return string(b)
	}
	for what, c := range map[string]struct{ body, want string }{
		"a time a little ahead":      {`{"profile_at":1800000600,"results":[` + one + `]}`, answer(mikanapi.ReachAnswer{Accepted: 1})},
		"a fraction of a second":     {`{"profile_at":1799999999.75,"results":[` + one + `]}`, answer(mikanapi.ReachAnswer{Accepted: 1})},
		"a server changed since":     {`{"profile_at":1799998999,"results":[` + one + `]}`, answer(mikanapi.ReachAnswer{Stale: 1})},
		"another TLS name":           {`{` + at + `"results":[` + strings.Replace(one, "x.example.com", "y.example.com", 1) + `]}`, answer(mikanapi.ReachAnswer{Stale: 1})},
		"no TLS name":                {`{` + at + `"results":[` + strings.Replace(one, `"sni":"x.example.com",`, "", 1) + `]}`, answer(mikanapi.ReachAnswer{Ignored: 1})},
		"no server of the profile":   {`{` + at + `"results":[` + strings.Replace(one, `"proxy":"x"`, `"proxy":"z"`, 1) + `]}`, answer(mikanapi.ReachAnswer{Ignored: 1})},
		"a name twice, a word anew":  {`{` + at + `"results":[` + one + `,` + strings.Replace(one, `"ok"`, `"blocked"`, 1) + `]}`, answer(mikanapi.ReachAnswer{Accepted: 1, Ignored: 1})},
		"an address in another case": {`{` + at + `"results":[` + strings.Replace(one, "vpn.example.com", "VPN.Example.com", 1) + `]}`, answer(mikanapi.ReachAnswer{Accepted: 1})},
	} {
		if a := post("application/json; charset=utf-8", c.body); a.status != http.StatusOK || a.body != c.want {
			t.Errorf("%s: %d %s, want %s", what, a.status, a.body, c.want)
		}
	}
}

// mikanE2EFetchBuild fetches the subscription from a panel whose answer
// carries conn and is dated date, its clock (none when date is zero), and
// builds dir's running config of it, as a connect without a cached body does.
// It may run in a task's goroutine: it fails by its error.
func mikanE2EFetchBuild(dir, body, conn string, date time.Time) error {
	sub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if date.IsZero() {
			w.Header()["Date"] = nil
		} else {
			w.Header().Set("Date", date.UTC().Format(http.TimeFormat))
		}
		w.Header().Set(mikanapi.ConnHeader, conn)
		_, _ = io.WriteString(w, body)
	}))
	defer sub.Close()
	if err := os.Remove(subscriptionBodyCachePath(dir)); err != nil && !os.IsNotExist(err) {
		return err
	}
	outcome, err := tryWriteMergedFullProfile(dir, sub.URL+"/sub/"+mikanE2EToken, "", "", "", "", 9090, 7890, "s", "proxy", true, false)
	if err == nil && outcome != pipelineOK {
		err = fmt.Errorf("build: %s", outcome)
	}
	return err
}

// mikanE2EReach runs the reach task of p and its collector c against the e2e
// panel; it is stopped and waited for when the test ends. done is closed once
// it ended by itself.
func mikanE2EReach(t *testing.T, a *App, p Profile, c *reachCollector) (done chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() {
		defer close(done)
		a.runReachSender(ctx, mikanKey(p), p, c)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return done
}

// mikanE2EReport is the next POST app/reach, checked for what every report
// carries: the fetch's headers and JSON.
func mikanE2EReport(t *testing.T, calls chan mikanE2ECall) mikanE2ECall {
	t.Helper()
	x := mikanE2ENext(t, calls)
	if x.r.method != http.MethodPost || x.r.name != "reach" || len(x.r.query) != 0 {
		t.Fatalf("POST reach: %s %s ?%v", x.r.method, x.r.name, x.r.query)
	}
	mikanE2EIdentity(t, x.r, true)
	mikanE2EJSON(t, x.r)
	return x
}

func TestMikanEndToEndAccountDevicesAndReports(t *testing.T) {
	mikanAccountSetHwid(t, true)
	mikanReportUseDebugLog(t, filepath.Join(t.TempDir(), "debug.log"))
	hwid := subscriptionDeviceIdentityCurrent().HWID
	var mu sync.Mutex
	var got []mikanE2ERequest
	report := mikanE2EAnswer{status: http.StatusCreated, body: `{"id":7}`}
	srv := mikanE2EPanel(t, func(r mikanE2ERequest) mikanE2EAnswer {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r)
		switch {
		case r.method == http.MethodGet && r.name == "state":
			return mikanE2EAnswer{status: http.StatusOK, body: mikanE2EState(r.header.Get("X-Hwid") == hwid)}
		case r.method == http.MethodPost && r.name == "report":
			return report
		case r.method == http.MethodPost && r.name == "devices/41/unbind":
			return mikanE2EAnswer{status: http.StatusNoContent}
		case r.method == http.MethodPost && r.name == "devices/42/unbind":
			return mikanE2EAnswer{status: http.StatusTooManyRequests, body: `{"code":"unbind_cooldown","unbind_after":"2026-12-04T09:00:00Z"}`}
		case r.method == http.MethodPost && r.name == "devices/43/unbind":
			return mikanE2EAnswer{status: http.StatusForbidden, body: `{"code":"unbind_off"}`}
		}
		return mikanE2ENotFound
	})
	a, p, _ := mikanE2EApp(t, "mikan-e2e-account", srv)
	last := func(name string) mikanE2ERequest {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		for i := len(got) - 1; i >= 0; i-- {
			if got[i].name == name {
				return got[i]
			}
		}
		t.Fatalf("no request of %s", name)
		return mikanE2ERequest{}
	}

	// The account as the panel tells it, this device marked.
	acc := a.GetMikanAccount(false)
	st := acc.State
	if !acc.Mikan || !acc.Available || acc.Error != "" || acc.HwidOff || st == nil {
		t.Fatalf("account: %+v", acc)
	}
	if st.Balance == nil || st.Balance.Amount != 15000 || st.Plan == nil || st.Plan.Name != "Month" || st.ExpiresAt == nil ||
		st.Traffic.Limit == nil || st.Renew == nil || st.Renew.Via != mikanapi.RenewWeb || !strings.HasSuffix(st.Renew.URL, "#shop") ||
		st.SupportURL == "" || !st.Reports || len(st.Devices.List) != 1 || !st.Devices.List[0].This {
		t.Fatalf("state: %+v", st)
	}
	r := last("state")
	if r.method != http.MethodGet || r.path != "/sub/"+mikanE2EToken+"/app/state" || len(r.query) != 0 || len(r.body) != 0 {
		t.Fatalf("GET state: %s %s ?%v %q", r.method, r.path, r.query, r.body)
	}
	mikanE2EIdentity(t, r, true)

	// Without the HWID the panel cannot tell this device: nothing breaks.
	mikanAccountSetHwid(t, false)
	acc = a.GetMikanAccount(true)
	if !acc.Available || !acc.HwidOff || acc.State.Devices.List[0].This {
		t.Fatalf("account without the HWID: %+v", acc)
	}
	mikanE2EIdentity(t, last("state"), false)
	mikanAccountSetHwid(t, true)

	// Unbinding by the panel's rules.
	res := a.UnbindMikanDevice(41)
	if !res.OK || res.Account == nil || !res.Account.Available {
		t.Fatalf("unbind: %+v", res)
	}
	if r := last("devices/41/unbind"); len(r.body) != 0 {
		t.Fatalf("an unbind sent a body: %q", r.body)
	} else {
		mikanE2EIdentity(t, r, true)
	}
	cooldown := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC).Unix()
	if res := a.UnbindMikanDevice(42); res.OK || res.Code != mikanapi.CodeUnbindCooldown || res.After != cooldown {
		t.Fatalf("unbind cooldown: %+v", res)
	}
	if res := a.UnbindMikanDevice(43); res.Code != mikanapi.CodeUnbindOff {
		t.Fatalf("unbind off: %+v", res)
	}
	if res := a.UnbindMikanDevice(44); res.Code != mikanCodeNotSupported || res.Account == nil {
		t.Fatalf("a device gone: %+v", res)
	}

	// The report as JSON {text, logs}, cleaned before it leaves.
	res = a.SendMikanReport("It stopped at 9:00. My link: "+p.URL, true)
	if !res.OK || res.ReportID != 7 {
		t.Fatalf("report: %+v", res)
	}
	r = last("report")
	mikanE2EIdentity(t, r, true)
	fields := mikanE2EJSON(t, r)
	text, _ := fields["text"].(string)
	logs, _ := fields["logs"].(string)
	if len(fields) != 2 || !strings.HasPrefix(text, "It stopped at 9:00.") || !strings.Contains(logs, mikanReportCoreMark) {
		t.Fatalf("report body: %s", r.body)
	}
	if strings.Contains(string(r.body), mikanE2EToken) {
		t.Fatalf("the token left the device: %s", r.body)
	}
	for _, c := range []struct {
		answer mikanE2EAnswer
		code   string
	}{
		{mikanE2EAnswer{status: http.StatusForbidden, body: `{"code":"reports_off"}`}, mikanapi.CodeReportsOff},
		{mikanE2EAnswer{status: http.StatusRequestEntityTooLarge, body: `{"code":"too_large"}`}, mikanapi.CodeTooLarge},
		{mikanE2EAnswer{status: http.StatusBadRequest, body: `{"code":"bad_request"}`}, mikanapi.CodeBadRequest},
		{mikanE2EAnswer{status: http.StatusUnprocessableEntity, body: `{"code":"report_empty"}`}, mikanapi.CodeReportEmpty},
		{mikanE2EAnswer{status: http.StatusInternalServerError, body: `{"code":"internal"}`}, mikanapi.CodeInternal},
		{mikanE2ENotFound, mikanCodeNotSupported},
	} {
		mu.Lock()
		report = c.answer
		mu.Unlock()
		if res := a.SendMikanReport("Again", false); res.OK || res.Code != c.code || res.RetryAfter != 0 {
			t.Fatalf("report answered %d %s: %+v", c.answer.status, c.answer.body, res)
		}
	}
}

// Every 429 report_later of the panel is waited out: 3 reports kept in an hour
// (retry_after 3600), 10 in a day (86400), 10 tries in an hour, kept or not
// (the seconds until the next try), the panel busy with other reports (60).
// Send within the wait asks the panel nothing, as a try it refused would count
// too; once the wait is over it is asked again.
func TestMikanEndToEndReportWaits(t *testing.T) {
	mikanAccountSetHwid(t, true)
	mikanReportUseDebugLog(t, filepath.Join(t.TempDir(), "debug.log"))
	var mu sync.Mutex
	var asked int
	var answer mikanE2EAnswer
	srv := mikanE2EPanel(t, func(r mikanE2ERequest) mikanE2EAnswer {
		mu.Lock()
		defer mu.Unlock()
		if r.method != http.MethodPost || r.name != "report" {
			return mikanE2ENotFound
		}
		asked++
		return answer
	})
	a, _, _ := mikanE2EApp(t, "mikan-e2e-report-wait", srv)
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	a.mikanAccounts.now = func() time.Time { return now }
	answers := func(next mikanE2EAnswer) int {
		mu.Lock()
		defer mu.Unlock()
		answer = next
		return asked
	}

	for _, wait := range []int{3600, 86400, 1234, 60} {
		before := answers(mikanE2EAnswer{status: http.StatusTooManyRequests, body: fmt.Sprintf(`{"code":"report_later","retry_after":%d}`, wait), retryAfter: strconv.Itoa(wait)})
		if res := a.SendMikanReport("Again", false); res.Code != mikanapi.CodeReportLater || res.RetryAfter != wait {
			t.Fatalf("report_later %d: %+v", wait, res)
		}
		now = now.Add(time.Duration(wait-1) * time.Second)
		if res := a.SendMikanReport("Again", false); res.Code != mikanapi.CodeReportLater || res.RetryAfter != 1 {
			t.Fatalf("a second before the wait of %d is over: %+v", wait, res)
		}
		if n := answers(answer); n != before+1 {
			t.Fatalf("report_later %d: the panel was asked %d times", wait, n-before)
		}
		now = now.Add(time.Second)
	}
	before := answers(mikanE2EAnswer{status: http.StatusCreated, body: `{"id":8}`})
	if res := a.SendMikanReport("Again", false); !res.OK || res.ReportID != 8 || answers(answer) != before+1 {
		t.Fatalf("after the waits: %+v", res)
	}
}

// A client imported from another panel keeps its old link, a type after the
// token and a query included: the app endpoints are under its path all the
// same.
func TestMikanEndToEndOldLink(t *testing.T) {
	mikanAccountSetHwid(t, true)
	var mu sync.Mutex
	var paths []string
	srv := mikanE2EPanel(t, func(r mikanE2ERequest) mikanE2EAnswer {
		mu.Lock()
		paths = append(paths, r.path)
		mu.Unlock()
		return mikanE2EAnswer{status: http.StatusOK, body: mikanE2EState(true)}
	})
	a, _, _ := mikanE2EApp(t, "mikan-e2e-old-link", srv)
	for _, link := range []string{"/sub/" + mikanE2EToken + "/clash?format=clash", "/api/sub/" + mikanE2EToken + "/mihomo/"} {
		a.mu.Lock()
		a.profiles[0].URL = srv.URL + link
		a.mu.Unlock()
		if acc := a.GetMikanAccount(true); !acc.Available {
			t.Fatalf("%s: %+v", link, acc)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"/sub/" + mikanE2EToken + "/clash/app/state", "/api/sub/" + mikanE2EToken + "/mihomo/app/state"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("asked %v, want %v", paths, want)
	}
}

func TestMikanEndToEndOlderPanel(t *testing.T) {
	srv := mikanE2EPanel(t, func(mikanE2ERequest) mikanE2EAnswer { return mikanE2ENotFound })
	a, p, dir := mikanE2EApp(t, "mikan-e2e-older", srv)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	off := func(f mikanFeature) bool {
		a.mikanWatch.mu.Lock()
		defer a.mikanWatch.mu.Unlock()
		return a.mikanWatch.offLocked(f, mikanKey(p), clock.Now(), mikanBodyStampOf(dir))
	}

	// The Account screen and the report button hide.
	if acc := a.GetMikanAccount(false); !acc.Mikan || acc.Available || acc.State != nil || acc.Error != "" {
		t.Fatalf("account of an older panel: %+v", acc)
	}
	if res := a.SendMikanReport("Hello", false); res.Code != mikanCodeNotSupported {
		t.Fatalf("report to an older panel: %+v", res)
	}

	// The changes are asked once, then not for six hours.
	a.runMikanChanges(context.Background(), p, dir)
	if !off(mikanFeatureChanges) {
		t.Fatal("GET changes answered 404 is asked again")
	}

	// The first reach report's 404 ends the reports and drops what waited.
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, clock.Now())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.runReachSender(ctx, mikanKey(p), p, c)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	a.reachNoteDelay("NL Reality", 143, http.StatusOK)
	select {
	case <-done:
	case <-time.After(mikanWatchWait):
		t.Fatal("the reports outlived a 404")
	}
	if !off(mikanFeatureReach) || len(reachTestPending(c)) != 0 {
		t.Fatal("POST reach answered 404: the reports go on")
	}
}

// The version is a millisecond clock of 13 digits today and up to 19, and a
// fingerprint: the app keeps it whole and sends it back byte for byte.
// Through mikan-sub the panel does not hold the request and answers next 30.
func TestMikanEndToEndChangesFollowTheVersion(t *testing.T) {
	mikanAccountSetHwid(t, true)
	srv, calls := mikanE2EHeld(t)
	a, p, dir := mikanE2EApp(t, "mikan-e2e-changes", srv)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	const v1, v2, v3 = "1796256000123.0f9e8d7c6b5a4932", "9223372036854775807.0123456789abcdef", "1796256004567.fedcba9876543210"
	writeKeptFile(appliedConnPath(dir), v1) // what runs now
	var applies atomic.Int32
	a.mikanWatch.apply = func(string) error {
		applies.Add(1)
		mikanWatchFetched(t, dir, v3)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.runMikanChanges(ctx, p, dir)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	ask := func(since string, answer mikanE2EAnswer) time.Time {
		t.Helper()
		c := mikanE2ENext(t, calls)
		at := clock.Now()
		q := c.r.query
		if c.r.method != http.MethodGet || c.r.name != "changes" || q.Get("wait") != "20" || q.Get("format") != "clash" ||
			!strings.Contains("&"+c.r.rawQuery+"&", "&since="+since+"&") {
			t.Fatalf("GET changes: %s %s ?%s, want since %s", c.r.method, c.r.name, c.r.rawQuery, since)
		}
		mikanE2EIdentity(t, c.r, true)
		c.reply <- answer
		return at
	}

	t1 := ask(v1, mikanE2EAnswer{status: http.StatusOK, body: `{"changed":false,"version":"` + v2 + `","next":30}`})
	t2 := ask(v2, mikanE2EAnswer{status: http.StatusOK, body: `{"changed":true,"version":"9223372036854775807.ffffffffffffffff","next":0}`})
	if gap := t2.Sub(t1); gap != 30*time.Second {
		t.Fatalf("next 30 (no hold through mikan-sub): asked again after %v", gap)
	}
	// Applied: what runs now is the body that came, with its own version.
	ask(v3, mikanE2EAnswer{status: http.StatusTooManyRequests, body: `{"code":"too_many_requests"}`, retryAfter: "45"})
	ask(v3, mikanE2ENotFound)
	select {
	case <-done:
	case <-time.After(mikanWatchWait):
		t.Fatal("GET changes answered 404 goes on")
	}
	if applies.Load() != 1 {
		t.Fatalf("a change was applied %d times", applies.Load())
	}
}

// The reports as the final panel takes them: profile_at is the Date of the
// answer that brought the profile the checks ran against; every server the
// profile gives a TLS name goes with it; a server the admin changed after the
// profile came is stale, and the app fetches the subscription again; what was
// checked against the older profile never goes with the newer one's time.
func TestMikanEndToEndReachReports(t *testing.T) {
	mikanAccountSetHwid(t, true)
	srv, calls := mikanE2EHeld(t)
	a, p, dir := mikanE2EApp(t, "mikan-e2e-reach", srv)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	// The panel served the profile two minutes ago by its clock.
	served := clock.Now().Add(-2 * time.Minute)
	if err := mikanE2EFetchBuild(dir, mikanE2EBody, mikanWatchV1, served); err != nil {
		t.Fatal(err)
	}
	panel := &mikanE2EReachPanel{now: clock.Now, servers: mikanE2EServers(served.Add(-time.Hour).Unix())}
	refetched := served.Add(20 * time.Minute)
	var applies atomic.Int32
	applied := make(chan error, 1)
	a.mikanWatch.apply = func(string) error {
		applies.Add(1)
		err := mikanE2EFetchBuild(dir, mikanE2EBody, mikanWatchV2, refetched)
		applied <- err
		return err
	}
	c := reachTestFollow(t, a, p, dir, clock.Now())
	reply := func(x mikanE2ECall, want string) {
		t.Helper()
		answer := panel.answer(x.r)
		if answer.body != want {
			t.Fatalf("the panel answered %d %s, want %s", answer.status, answer.body, want)
		}
		x.reply <- answer
	}
	result := func(name, result string, ms int) string {
		s := panel.servers[name]
		out := fmt.Sprintf(`{"proxy":%q,"server":%q,"port":%d`, name, s.server, s.port)
		if s.sni != "" {
			out += fmt.Sprintf(`,"sni":%q`, s.sni)
		}
		out += fmt.Sprintf(`,"result":%q`, result)
		if ms > 0 {
			out += fmt.Sprintf(`,"ms":%d`, ms)
		}
		return out + "}"
	}
	body := func(profileAt time.Time, results ...string) string {
		return fmt.Sprintf(`{"profile_at":%d,"results":[%s]}`, profileAt.Unix(), strings.Join(results, ","))
	}

	// No network from a desktop; ms only with ok; the SNI of every server the
	// profile gives one, TrustTunnel's with no tls: true included.
	a.reachNoteGroupDelay(map[string]int{"NL Reality": 143, "NL Trojan": 80, "HY2": 30, "TT": 55})
	a.reachNoteDelay("DE SS", 0, http.StatusGatewayTimeout)
	done := mikanE2EReach(t, a, p, c)
	x := mikanE2EReport(t, calls)
	if want := body(served, result("DE SS", "timeout", 0), result("HY2", "ok", 30), result("NL Reality", "ok", 143),
		result("NL Trojan", "ok", 80), result("TT", "ok", 55)); string(x.r.body) != want {
		t.Fatalf("reach body\n got %s\nwant %s", x.r.body, want)
	}
	reply(x, `{"accepted":5,"stale":0,"ignored":0,"counted":true,"next":912}`)

	// The admin changes NL Reality a minute after the profile came (new keys,
	// say: same address, port and name). The app checks it the old way.
	panel.servers["NL Reality"] = mikanE2EServer{server: "nl.example.test", port: 443, sni: "www.example.com", changedAt: served.Add(time.Minute).Unix()}
	a.reachNoteDelay("NL Reality", 0, http.StatusGatewayTimeout)
	x = mikanE2EReport(t, calls)
	if want := body(served, result("NL Reality", "timeout", 0)); string(x.r.body) != want {
		t.Fatalf("reach body\n got %s\nwant %s", x.r.body, want)
	}
	// Meanwhile HY2 is checked, against the same older profile.
	a.reachNoteDelay("HY2", 31, http.StatusOK)
	reply(x, `{"accepted":0,"stale":1,"ignored":0,"counted":false,"next":912}`)
	select {
	case err := <-applied:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(mikanWatchWait):
		t.Fatal("a stale answer did not fetch the subscription again")
	}

	// The next report is of the profile fetched again: HY2's check of the older
	// one is not in it.
	a.reachNoteDelay("TT", 50, http.StatusOK)
	x = mikanE2EReport(t, calls)
	if want := body(refetched, result("TT", "ok", 50)); string(x.r.body) != want {
		t.Fatalf("reach body\n got %s\nwant %s", x.r.body, want)
	}
	reply(x, `{"accepted":1,"stale":0,"ignored":0,"counted":true,"next":912}`)
	a.reachNoteDelay("NL Reality", 90, http.StatusOK)
	x = mikanE2EReport(t, calls)
	reply(x, `{"accepted":1,"stale":0,"ignored":0,"counted":true,"next":912}`)
	if applies.Load() != 1 {
		t.Fatalf("the subscription was fetched again %d times", applies.Load())
	}
	select {
	case <-done:
		t.Fatal("the reports ended")
	default:
	}
}

// The answers of the panel and of mikan-sub that mean "later": 503 with
// Retry-After from mikan-sub, 429 with Retry-After, a 400 of a profile_at past
// the panel's clock; and the one that means "no reports here", 404.
func TestMikanEndToEndReachWaits(t *testing.T) {
	mikanAccountSetHwid(t, true)
	mikanWatchReachSwitch(t, true)
	srv, calls := mikanE2EHeld(t)
	a, p, dir := mikanE2EApp(t, "mikan-e2e-reach-waits", srv)
	clock := newMikanWatchClock()
	a.mikanWatch.clock = clock
	// An answer without Date: the profile's time is this device's clock at the
	// fetch, here 20 minutes ahead of the panel's.
	if err := mikanE2EFetchBuild(dir, mikanE2EBody, mikanWatchV1, time.Time{}); err != nil {
		t.Fatal(err)
	}
	panel := &mikanE2EReachPanel{now: func() time.Time { return time.Now().Add(-20 * time.Minute) }, servers: mikanE2EServers(1)}
	c := reachTestFollow(t, a, p, dir, clock.Now())
	done := mikanE2EReach(t, a, p, c)
	gap := func(from time.Time) time.Duration { return clock.Now().Sub(from) }

	a.reachNoteDelay("HY2", 30, http.StatusOK)
	x := mikanE2EReport(t, calls)
	if answer := panel.answer(x.r); answer.status != http.StatusBadRequest {
		t.Fatalf("a profile_at 20 minutes past the panel's clock: %+v", answer)
	}
	sent := clock.Now()
	x.reply <- mikanE2EAnswer{status: http.StatusBadRequest, body: `{"code":"bad_request"}`}
	mikanWatchEventually(t, "the refused batch is dropped", func() bool {
		_, waiting := c.dueAt(time.Time{})
		return !waiting
	})
	// The next report waits as after a failure. The panel's clock is right
	// again from here on.
	panel.now = time.Now
	a.reachNoteDelay("TT", 55, http.StatusOK)
	x = mikanE2EReport(t, calls)
	if d := gap(sent); d < time.Duration(float64(reachBackoff)*0.8) || strings.Contains(string(x.r.body), `"HY2"`) {
		t.Fatalf("after a 400: %v later, %s", d, x.r.body)
	}

	// mikan-sub had no slot for the report: the same report a minute later.
	sent = clock.Now()
	x.reply <- mikanE2EBusy
	again := mikanE2EReport(t, calls)
	if d := gap(sent); d != 60*time.Second || string(again.r.body) != string(x.r.body) {
		t.Fatalf("after mikan-sub's 503: %v later, %s", d, again.r.body)
	}
	// Past 30 reports in 10 minutes: as long as Retry-After says.
	sent = clock.Now()
	again.reply <- mikanE2EAnswer{status: http.StatusTooManyRequests, body: `{"code":"too_many_requests"}`, retryAfter: "537"}
	x = mikanE2EReport(t, calls)
	if d := gap(sent); d != 537*time.Second || string(again.r.body) != string(x.r.body) {
		t.Fatalf("after a 429: %v later, %s", d, x.r.body)
	}
	answer := panel.answer(x.r)
	if answer.status != http.StatusOK || !strings.Contains(answer.body, `"accepted":1`) {
		t.Fatalf("the report that waited out the 503 and the 429: %+v", answer)
	}
	x.reply <- answer

	// No reports here: they stop until six hours passed and the subscription
	// was fetched again, or the app starts again.
	a.reachNoteDelay("HY2", 31, http.StatusOK)
	mikanE2EReport(t, calls).reply <- mikanE2ENotFound
	select {
	case <-done:
	case <-time.After(mikanWatchWait):
		t.Fatal("a 404 did not end the reports")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); a.mikanStopAll() })
	clock.advance(mikanOffFor)
	a.mikanReconcile(ctx, a.mikanSnapshot())
	if _, reach, _, _ := mikanWatchTasks(a); reach {
		t.Fatal("six hours after a 404, with no fetch since, the reports went on")
	}
	if err := mikanE2EFetchBuild(dir, mikanE2EBody, mikanWatchV2, clock.Now()); err != nil {
		t.Fatal(err)
	}
	a.mikanReconcile(ctx, a.mikanSnapshot())
	if _, reach, _, _ := mikanWatchTasks(a); !reach {
		t.Fatal("six hours after a 404 and a fetch the reports did not start again")
	}
}
