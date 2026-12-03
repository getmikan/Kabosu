package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestReachIndexReadsTheBody(t *testing.T) {
	long := strings.Repeat("x", reachMaxName+1)
	body := `proxies:
  - {name: vless-reality, type: vless, server: nl.example.test, port: 443, uuid: u, tls: true, servername: www.example.com, network: tcp}
  - {name: vless-plain, type: vless, server: nl.example.test, port: 80, uuid: u, servername: unused.example.com}
  - {name: vmess-tls, type: vmess, server: vm.example.test, port: "2083", uuid: u, cipher: auto, tls: true, sni: vm.example.com}
  - {name: trojan, type: trojan, server: tr.example.test, port: 8443, password: p, sni: tr.example.com}
  - {name: hy2, type: hysteria2, server: hy.example.test, port: 443, password: p, sni: hy.example.com}
  - {name: tuic, type: tuic, server: tu.example.test, port: 443, uuid: u, password: p, sni: tu.example.com}
  - {name: anytls, type: anytls, server: an.example.test, port: 443, password: p}
  - {name: trusttunnel, type: trusttunnel, server: tt.example.test, port: 443, username: u, password: p, sni: tt.example.com}
  - {name: shadowquic, type: shadowquic, server: sq.example.test, port: 443, username: u, password: p, sni: sq.example.com}
  - {name: ss, type: ss, server: SS.Example.test, port: 8388, cipher: aes-128-gcm, password: p}
  - {name: v6, type: ss, server: "2001:db8::1", port: 8388, cipher: aes-128-gcm, password: p}
  - {name: ss, type: ss, server: dup.example.test, port: 1, cipher: aes-128-gcm, password: p}
  - {name: no-server, type: ss, port: 8388, cipher: aes-128-gcm, password: p}
  - {name: bad-port, type: ss, server: bad.example.test, port: 70000, cipher: aes-128-gcm, password: p}
  - {name: ` + long + `, type: ss, server: long.example.test, port: 1, cipher: aes-128-gcm, password: p}
proxy-groups:
  - {name: Main, type: select, proxies: [vless-reality, DIRECT]}
`
	// The running config built from this very body. Every entry that gives a
	// TLS name goes with it, whatever its type and tls say: the panel skips the
	// result of one without it.
	idx, err := reachIndexOf([]byte(body), []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]reachTarget{
		"vless-reality": {Server: "nl.example.test", Port: 443, SNI: "www.example.com"},
		"vless-plain":   {Server: "nl.example.test", Port: 80, SNI: "unused.example.com"},
		"vmess-tls":     {Server: "vm.example.test", Port: 2083, SNI: "vm.example.com"},
		"trojan":        {Server: "tr.example.test", Port: 8443, SNI: "tr.example.com"},
		"hy2":           {Server: "hy.example.test", Port: 443, SNI: "hy.example.com"},
		"tuic":          {Server: "tu.example.test", Port: 443, SNI: "tu.example.com"},
		"anytls":        {Server: "an.example.test", Port: 443},
		"trusttunnel":   {Server: "tt.example.test", Port: 443, SNI: "tt.example.com"},
		"shadowquic":    {Server: "sq.example.test", Port: 443, SNI: "sq.example.com"},
		"ss":            {Server: "SS.Example.test", Port: 8388},
		"v6":            {Server: "2001:db8::1", Port: 8388},
	}
	if len(idx.byName) != len(want) {
		t.Fatalf("indexed: %+v", idx.byName)
	}
	for name, target := range want {
		if idx.byName[name] != target {
			t.Fatalf("%s: %+v, want %+v", name, idx.byName[name], target)
		}
	}
	if _, ok := idx.byName["Main"]; ok {
		t.Fatal("a group was indexed")
	}
	for _, tc := range []struct {
		host string
		port int
		name string
		ok   bool
	}{
		{"ss.example.TEST", 8388, "ss", true},
		{"[2001:db8::1]", 8388, "v6", true},
		{"nl.example.test", 443, "vless-reality", true},
		{"nl.example.test", 8443, "", false},
		{"dup.example.test", 1, "", false},
	} {
		if name, ok := idx.lookupAddr(tc.host, tc.port); name != tc.name || ok != tc.ok {
			t.Fatalf("%s:%d -> %q %v", tc.host, tc.port, name, ok)
		}
	}
}

func TestReachIndexKeepsWhatTheConfigDialsAsTheBodyDoes(t *testing.T) {
	const body = `proxies:
  - {name: same, type: trojan, server: a.example.test, port: 443, password: p, sni: a.example.com}
  - {name: moved, type: ss, server: b.example.test, port: 8388, cipher: aes-128-gcm, password: p}
  - {name: other-host, type: ss, server: c.example.test, port: 1, cipher: aes-128-gcm, password: p}
  - {name: other-sni, type: vless, server: d.example.test, port: 443, uuid: u, tls: true, servername: d.example.com}
  - {name: not-built-yet, type: ss, server: e.example.test, port: 1, cipher: aes-128-gcm, password: p}
`
	// Built from an older body, with the user's own proxy added.
	const config = `mixed-port: 7890
proxies:
  - {name: same, type: trojan, server: a.example.test, port: 443, password: p, sni: a.example.com}
  - {name: moved, type: ss, server: b.example.test, port: 9388, cipher: aes-128-gcm, password: p}
  - {name: other-host, type: ss, server: c2.example.test, port: 1, cipher: aes-128-gcm, password: p}
  - {name: other-sni, type: vless, server: d.example.test, port: 443, uuid: u, tls: true, servername: www.example.org}
  - {name: My own proxy, type: socks5, server: 127.0.0.1, port: 1080}
`
	idx, err := reachIndexOf([]byte(body), []byte(config))
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.byName) != 1 || idx.byName["same"] != (reachTarget{Server: "a.example.test", Port: 443, SNI: "a.example.com"}) {
		t.Fatalf("indexed: %+v", idx.byName)
	}
	for _, addr := range []reachAddr{{"b.example.test", 9388}, {"b.example.test", 8388}, {"c2.example.test", 1}, {"127.0.0.1", 1080}} {
		if name, ok := idx.lookupAddr(addr.host, addr.port); ok {
			t.Fatalf("%v names %q", addr, name)
		}
	}

	// Before the first build nothing is checked; a config that does not read
	// leaves nothing to report.
	if idx, err := reachIndexOf([]byte(body), nil); err != nil || len(idx.byName) != 0 {
		t.Fatalf("no running config: %+v %v", idx.byName, err)
	}
	if idx, err := reachIndexOf([]byte(body), []byte("proxies: [unclosed")); err == nil || len(idx.byName) != 0 {
		t.Fatalf("a broken running config: %+v %v", idx.byName, err)
	}
}

func TestReachIndexKeepsEveryServerOfABuiltConfig(t *testing.T) {
	// The app's own build changes nothing a report names: a config built of
	// the body gives every server of it alike.
	const body = `proxies:
  - {name: "🇳🇱 NL Reality", type: vless, server: nl.example.test, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, servername: www.example.com, network: tcp, client-fingerprint: chrome, reality-opts: {public-key: k, short-id: ab}}
  - {name: "NL Trojan", type: trojan, server: nl.example.test, port: 8443, password: secret, sni: trojan.example.com}
  - {name: "DE SS", type: ss, server: de.example.test, port: 8388, cipher: aes-128-gcm, password: secret}
  - {name: "HY2", type: hysteria2, server: hy.example.test, port: 443, password: secret, servername: hy.example.com}
  - {name: "TUIC", type: tuic, server: tu.example.test, port: "8443", uuid: 22222222-2222-2222-2222-222222222222, password: secret, sni: tu.example.com}
proxy-groups:
  - {name: Main, type: select, proxies: ["🇳🇱 NL Reality", "NL Trojan", "DE SS", "HY2", "TUIC", DIRECT]}
rules:
  - MATCH,Main
`
	m, err := parseClashDocToMap([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := finalizeRuntimeConfigPipeline(m, t.TempDir(), 7890, 9090, "secret", "tun", true, true); err != nil {
		t.Fatal(err)
	}
	config, err := marshalRuntimeYAML(m)
	if err != nil {
		t.Fatal(err)
	}
	served, err := reachTargetsOf([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	idx, err := reachIndexOf([]byte(body), config)
	if err != nil {
		t.Fatal(err)
	}
	for name, target := range served {
		if idx.byName[name] != target {
			t.Errorf("%s: %+v, want %+v", name, idx.byName[name], target)
		}
	}
	if len(served) != 5 {
		t.Fatalf("the body reads %d servers", len(served))
	}
}

func TestReachIndexFollowsTheBody(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-index")
	a := mikanWatchApp(p)
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, t0)
	first := c.indexNow()
	if err := c.refreshIndex(); err != nil || c.indexNow() != first {
		t.Fatal("an unchanged body was read again")
	}
	c.add(t0, map[string]reachNote{"NL Reality": {Result: "ok", Ms: 1, At: t0}, "DE SS": {Result: "timeout", At: t0}})

	// The body loses a server: its result goes unsent.
	next := strings.Replace(mikanWatchBody, `  - {name: "DE SS", type: ss, server: de.example.test, port: 8388, cipher: aes-128-gcm, password: secret}`+"\n", "", 1)
	if next == mikanWatchBody {
		t.Fatal("the test body did not change")
	}
	mikanWatchWriteBody(t, dir, next)
	if err := c.refreshIndex(); err != nil {
		t.Fatal(err)
	}
	if c.indexNow() == first {
		t.Fatal("a changed body was not read again")
	}
	b := c.batch(t0.Add(time.Minute), nil)
	if len(b) != 1 || b[0].name != "NL Reality" {
		t.Fatalf("after the body changed: %+v", b)
	}

	// A body that does not read leaves no server to report.
	if err := os.WriteFile(subscriptionBodyCachePath(dir), []byte("proxies: [unclosed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.refreshIndex(); err == nil {
		t.Fatal("a broken body read")
	}
	if len(c.indexNow().byName) != 0 {
		t.Fatal("a broken body left servers to report")
	}
	if err := c.refreshIndex(); err != nil {
		t.Fatal("the same broken body was read again")
	}
}

func TestReachCoreHistoryLatest(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	var r reachCoreProxies
	r.Proxies = map[string]struct {
		History []reachCoreRecord `json:"history"`
	}{
		"a": {History: []reachCoreRecord{{Time: t0.Add(2 * time.Second), Delay: 0}, {Time: t0, Delay: 100}}},
		"b": {History: []reachCoreRecord{{Time: t0, Delay: 0}, {Time: t0.Add(time.Second), Delay: 77}}},
		"c": {},
	}
	got := r.latest()
	if len(got) != 2 || got["a"].Result != "other" || !got["a"].At.Equal(t0.Add(2*time.Second)) || got["b"].Result != "ok" || got["b"].Ms != 77 {
		t.Fatalf("latest: %+v", got)
	}
}
