package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"SlothClashDesktop/mikanapi"
)

// reachTestLogLine is a core log line in the core's text format.
func reachTestLogLine(at time.Time, msg string) string {
	return `time="` + at.Format("2006-01-02T15:04:05.000000000Z07:00") + `" level=warning msg="` + msg + `"` + "\n"
}

const reachTestDial = "[TCP] dial Main (match Match/) 127.0.0.1:50000(chrome.exe) --> www.example.org:443 error: "

func TestReachCoreLogLines(t *testing.T) {
	cases := []struct {
		name, line string
		host       string
		port       int
		outcome    mikanapi.Outcome
	}{
		{"vless timeout", reachTestDial + "nl.example.test:443 connect error: dial tcp 203.0.113.5:443: i/o timeout", "nl.example.test", 443, mikanapi.Timeout},
		{"trojan tls", reachTestDial + "tr.example.test:8443 connect error: tls: handshake failure", "tr.example.test", 8443, mikanapi.TLS},
		{"ss refused", reachTestDial + "de.example.test:8388 connect error: dial tcp 198.51.100.7:8388: connect: connection refused", "de.example.test", 8388, mikanapi.Refused},
		{"restls eof", reachTestDial + "de.example.test:8388 (restls) connect error: EOF", "de.example.test", 8388, mikanapi.Reset},
		{"jls reset", reachTestDial + "de.example.test:8388 (jls) connect error: read tcp 192.0.2.1:50000->198.51.100.7:8388: wsarecv: An existing connection was forcibly closed by the remote host.", "de.example.test", 8388, mikanapi.Reset},
		{"ipv6 refused", reachTestDial + "[2001:db8::1]:443 connect error: dial tcp [2001:db8::1]:443: connectex: No connection could be made because the target machine actively refused it.", "2001:db8::1", 443, mikanapi.Refused},
		{"udp dns", "[UDP] dial Main 127.0.0.1:50001 --> 1.1.1.1:53 error: gost.example.test:1080 udp connect error: dial tcp: lookup gost.example.test: no such host", "gost.example.test", 1080, mikanapi.DNS},
		{"windows timeout", reachTestDial + "nl.example.test:443 connect error: dial tcp 203.0.113.5:443: connectex: A connection attempt failed because the connected party did not properly respond after a period of time.", "nl.example.test", 443, mikanapi.Timeout},
		{"reality", reachTestDial + "nl.example.test:443 connect error: REALITY: processed invalid connection", "nl.example.test", 443, mikanapi.TLS},
		{"tls timeout is tls", reachTestDial + "nl.example.test:443 connect error: net/http: TLS handshake timeout", "nl.example.test", 443, mikanapi.TLS},
		{"deadline", reachTestDial + "nl.example.test:443 connect error: context deadline exceeded", "nl.example.test", 443, mikanapi.Timeout},
		{"other", reachTestDial + "nl.example.test:443 connect error: something unheard of", "nl.example.test", 443, mikanapi.Other},
		{"nested: the inner one failed", reachTestDial + "relay.example.test:443 connect error: nl.example.test:443 connect error: dial tcp: i/o timeout", "nl.example.test", 443, mikanapi.Timeout},
		{"json format", `{"level":"warning","msg":"` + reachTestDial + `nl.example.test:443 connect error: dial tcp 203.0.113.5:443: i/o timeout","time":"2026-12-03T11:59:00Z"}`, "nl.example.test", 443, mikanapi.Timeout},
	}
	for _, tc := range cases {
		host, port, cause, ok := reachLogDial(tc.line)
		if !ok || host != tc.host || port != tc.port || reachLogOutcome(cause) != tc.outcome {
			t.Fatalf("%s: %q %d %q (%s) %v", tc.name, host, port, cause, reachLogOutcome(cause), ok)
		}
	}
	for _, line := range []string{
		reachTestDial + "xdrive connect error: dial failed",
		reachTestDial + "connect error: nothing before it",
		"[TCP] dial Main --> www.example.org:443 error: dial tcp 203.0.113.5:443: i/o timeout",
		reachTestDial + "nl.example.test connect error: no port",
		reachTestDial + "nl.example.test:0 connect error: no port",
	} {
		if host, port, _, ok := reachLogDial(line); ok {
			t.Fatalf("read %q %d from %q", host, port, line)
		}
	}
}

func TestReachCoreLogTime(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	at := now.Add(-40 * time.Second)
	if got := reachLogTime(reachTestLogLine(at, "x"), now); !got.Equal(at) {
		t.Fatalf("text format: %v", got)
	}
	if got := reachLogTime(`{"msg":"x","time":"2026-12-03T11:59:00Z"}`, now); !got.Equal(now.Add(-time.Minute)) {
		t.Fatalf("JSON format: %v", got)
	}
	for _, line := range []string{"no time at all", `time="yesterday" msg="x"`, reachTestLogLine(now.Add(time.Hour), "x")} {
		if got := reachLogTime(line, now); !got.Equal(now) {
			t.Fatalf("%q read as %v", line, got)
		}
	}
}

func TestReachCoreLogFailuresMapToOneServer(t *testing.T) {
	// Two servers share nl.example.test:443: a failure there names neither.
	const body = `proxies:
  - {name: "NL Reality", type: vless, server: nl.example.test, port: 443, uuid: u, tls: true, servername: www.example.com}
  - {name: "NL XHTTP", type: vless, server: nl.example.test, port: 443, uuid: u, tls: true, servername: www.example.com, network: xhttp}
  - {name: "NL Trojan", type: trojan, server: nl.example.test, port: 8443, password: p, sni: trojan.example.com}
  - {name: "DE SS", type: ss, server: de.example.test, port: 8388, cipher: aes-128-gcm, password: p}
`
	idx, err := reachIndexOf([]byte(body), []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	var text strings.Builder
	text.WriteString(reachTestLogLine(now.Add(-50*time.Second), reachTestDial+"DE.example.test:8388 connect error: dial tcp 198.51.100.7:8388: i/o timeout"))
	text.WriteString(reachTestLogLine(now.Add(-40*time.Second), "[TCP] dial Main --> www.example.org:443 using DE SS"))
	text.WriteString(reachTestLogLine(now.Add(-30*time.Second), reachTestDial+"de.example.test:8388 connect error: dial tcp 198.51.100.7:8388: connect: connection refused"))
	text.WriteString(reachTestLogLine(now.Add(-20*time.Second), reachTestDial+"nl.example.test:443 connect error: dial tcp 203.0.113.5:443: i/o timeout"))
	text.WriteString(reachTestLogLine(now.Add(-10*time.Second), reachTestDial+"nl.example.test:8443 connect error: tls: bad certificate"))
	text.WriteString(reachTestLogLine(now.Add(-5*time.Second), reachTestDial+"elsewhere.example.test:443 connect error: dial tcp: i/o timeout"))
	got := reachLogFailures([]byte(text.String()), idx, now)
	want := map[string]reachNote{
		"DE SS":     {Result: mikanapi.Refused, At: now.Add(-30 * time.Second)},
		"NL Trojan": {Result: mikanapi.TLS, At: now.Add(-10 * time.Second)},
	}
	if len(got) != len(want) {
		t.Fatalf("read: %+v", got)
	}
	for name, n := range want {
		if g := got[name]; g.Result != n.Result || !g.At.Equal(n.At) {
			t.Fatalf("%s: %+v, want %+v", name, g, n)
		}
	}
}

func TestReachCoreLogSkipsWhatTheConfigBeforeLogged(t *testing.T) {
	idx, err := reachIndexOf([]byte(mikanWatchBody), []byte(mikanWatchBody))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	// The running config was written 30 s ago: the line before it is of the
	// config before, which may have had another server at that address.
	idx.stamp.config.mod = now.Add(-30 * time.Second).UnixNano()
	text := reachTestLogLine(now.Add(-40*time.Second), reachTestDial+"de.example.test:8388 connect error: dial tcp: i/o timeout") +
		reachTestLogLine(now.Add(-20*time.Second), reachTestDial+"nl.example.test:8443 connect error: tls: bad certificate")
	got := reachLogFailures([]byte(text), idx, now)
	if len(got) != 1 || got["NL Trojan"].Result != mikanapi.TLS {
		t.Fatalf("read: %+v", got)
	}
}

func TestReachCoreLogReadsWhatIsAppended(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-corelog")
	logPath := filepath.Join(dir, "core.log")
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	fail := func(server string) string {
		return reachTestLogLine(now, reachTestDial+server+" connect error: dial tcp: i/o timeout")
	}
	write := func(flag int, text string) {
		t.Helper()
		f, err := os.OpenFile(logPath, flag|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	read := func(r *reachLogReader) string {
		t.Helper()
		b, err := r.read()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	write(os.O_CREATE|os.O_TRUNC, fail("old.example.test:1"))
	r := reachLogStart(p.ID)
	if got := read(r); got != "" {
		t.Fatalf("what was logged before the start was read: %q", got)
	}
	whole := fail("nl.example.test:443")
	partial := fail("de.example.test:8388")
	write(os.O_APPEND, whole+partial[:20])
	if got := read(r); got != whole {
		t.Fatalf("appended: %q", got)
	}
	write(os.O_APPEND, partial[20:])
	if got := read(r); got != partial {
		t.Fatalf("a line finished later: %q", got)
	}

	// The core started again: its old log moved aside, a new one begun.
	if err := os.Rename(logPath, logPath+".1"); err != nil {
		t.Fatal(err)
	}
	fresh := fail("tr.example.test:8443")
	write(os.O_CREATE|os.O_TRUNC, fresh+fail("hy.example.test:443")+fail("x.example.test:1"))
	if got := read(r); !strings.HasPrefix(got, fresh) {
		t.Fatalf("a new log was not read from its start: %q", got)
	}
	// The same file cut shorter is read from its start too.
	write(os.O_TRUNC, fresh)
	if got := read(r); got != fresh {
		t.Fatalf("a log cut shorter: %q", got)
	}

	// Much appended at once: only the newest bytes, from a line's start.
	var big bytes.Buffer
	for big.Len() < 2*reachLogMaxRead {
		big.WriteString(fail("bulk.example.test:1"))
	}
	last := fail("last.example.test:2")
	big.WriteString(last)
	write(os.O_APPEND, big.String())
	got := read(r)
	if len(got) > reachLogMaxRead || !strings.HasSuffix(got, last) || !strings.HasPrefix(got, `time="`) {
		t.Fatalf("a large append: %d bytes, starts %q", len(got), got[:min(len(got), 40)])
	}
	if got := read(r); got != "" {
		t.Fatalf("read twice: %q", got)
	}
}

func TestReachCoreLogNotesFailures(t *testing.T) {
	p, dir := mikanWatchProfile(t, "mikan-watch-corenote")
	a := mikanWatchApp(p)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := reachTestCollector(t, a, p, dir, mikanWatchBody, now.Add(-time.Hour))
	logPath := filepath.Join(dir, "core.log")
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := reachLogStart(p.ID)
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(reachTestLogLine(now.Add(-time.Second), reachTestDial+"hy.example.test:443 connect error: dial tcp: lookup hy.example.test: no such host"))
	if cerr := f.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	a.reachReadCoreLog(r, c, now)
	if n := reachTestPending(c)["HY2"]; n.Result != mikanapi.DNS || !n.At.Equal(now.Add(-time.Second)) {
		t.Fatalf("a failed dial in the log: %+v", n)
	}
	// Without the reach task the log is still followed, and nothing is kept.
	a.reachReadCoreLog(r, nil, now)
}
