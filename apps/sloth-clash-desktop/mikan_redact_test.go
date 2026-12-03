package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestRedactReportTable(t *testing.T) {
	const hwid = "5d41402abc4b2a76b9719d911017c592ae2f5d41402abc4b2a76b9719d911017"
	secrets := []string{mikanAccountLink, "AbCdEfGhIjKlMnOpQrStUvWx", hwid, "hunt3r", "abc"}
	cases := []struct {
		name, in, want string
	}{
		{"subscription link", "fetch https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx?format=clash failed",
			"fetch https://panel.example.test/… failed"},
		{"another provider's link", `Get "https://other.example.test/api/v1/client/subscribe?token=0123456789abcdef": EOF`,
			`Get "https://other.example.test/…": EOF`},
		{"token alone", "sub AbCdEfGhIjKlMnOpQrStUvWx refreshed", "sub ••• refreshed"},
		{"link without a scheme", "link panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx", "link panel.example.test/sub/•••"},
		{"link credentials", "proxy socks5://user:pa55word@127.0.0.1:1080 up", "proxy socks5://127.0.0.1:1080/… up"},
		{"vless share link", "import vless://0f9e8d7c-6b5a-4932-8f1e-2d3c4b5a6978@nl.example.test:443?security=reality&pbk=Xy&sid=12ab#NL done",
			"import vless://nl.example.test:443/… done"},
		{"vmess share link", "import vmess://eyJ2IjoiMiIsInBzIjoibmwiLCJhZGQiOiJubC5leGFtcGxlLnRlc3QiLCJpZCI6IjBmOWUifQ==",
			"import vmess://•••"},
		{"old ss share link", "ss://YWVzLTI1Ni1nY206cGFzc3dvcmRAMTI3LjAuMC4xOjgzODg#home", "ss://•••"},
		{"uuid in any case", "user 0F9E8D7C-6B5A-4932-8f1e-2d3c4b5a6978 ok", "user ••• ok"},
		{"pem", "key -----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBg\nkqhkiG9w0BAQEF\n-----END PRIVATE KEY-----\nnext",
			"key •••\nnext"},
		{"pem cut short", "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk", "•••"},
		{"bearer", "Authorization: Bearer eyJhbGciOi.eyJzdWIi.c2lnbmF0", "Authorization: •••"},
		{"bearer in text", "sent bearer abcdef123456 to the api", "sent bearer ••• to the api"},
		{"basic auth", "authorization=Basic dXNlcjpwYXNz", "authorization=•••"},
		{"yaml", "  password: hunter22\n  short-id: 1a2b\n  name: nl", "  password: •••\n  short-id: •••\n  name: nl"},
		{"yaml flow", "{name: nl, type: hysteria2, password: x, auth-str: y, obfs-password: z}",
			"{name: nl, type: hysteria2, password: •••, auth-str: •••, obfs-password: •••}"},
		{"json", `{"uuid":"x1","private-key":"AAAA","pre-shared-key":"BBBB","name":"nl"}`,
			`{"uuid":"•••","private-key":"•••","pre-shared-key":"•••","name":"nl"}`},
		{"json in a quoted value", `data="{\"password\":\"hunter22\",\"port\":443}"`,
			`data="{\"password\":\"•••\",\"port\":443}"`},
		{"logfmt", `msg="dial" token=abcdef sid=1a2b passwd='x y' X-Hwid: 12345`,
			`msg="dial" token=••• sid=••• passwd='•••' X-Hwid: •••`},
		{"names with words before them", "access_token=a1 client-secret: b2 private_key=c3",
			"access_token=••• client-secret: ••• private_key=•••"},
		{"age identity", "key AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQ end", "key ••• end"},
		{"hwid", "x-device " + hwid + " seen", "x-device ••• seen"},
		{"short secret stays to the patterns", "abc and hunt3r", "abc and •••"},
		{"control characters", "a\x00b\x1b[31mred\x1b[0m\r\nnext\tline", "abred\nnext\tline"},
		{"invalid utf-8", "a\xffb", "a\uFFFDb"},
	}
	for _, tc := range cases {
		if got := redactReport(tc.in, secrets); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestRedactReportLeavesHarmlessText(t *testing.T) {
	for _, line := range []string{
		`time="2026-12-03T10:00:00+03:00" level=info msg="[TUN] Tun adapter listening at: Meta([198.18.0.1/30])"`,
		`time="2026-12-03T10:00:01+03:00" level=warning msg="[TCP] dial Proxy 198.18.0.1:52345 --> nl.example.test:443 error: i/o timeout"`,
		"Connected to nl.example.test:443 in 120 ms",
		"bypass: true, tokens: 5, passthrough=on, inside=1",
		"2026-12-03T10:00:00+03:00 core.reload ok",
		"Ошибка: сервер не ответил, 你好",
		"https://panel.example.test",
	} {
		if got := redactReport(line, []string{"AbCdEfGhIjKlMnOpQrStUvWx"}); got != line {
			t.Errorf("changed harmless text:\n got %q\nwant %q", got, line)
		}
	}
}

func TestRedactReportHomeDirectory(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 3 {
		t.Skip("no home directory")
	}
	in := "open " + filepath.Join(home, "AppData", "SlothClash", "prefs.json") + ": denied"
	want := "open " + filepath.Join("~", "AppData", "SlothClash", "prefs.json") + ": denied"
	if got := redactReport(in, nil); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := redactReport(`{"logDir":"`+strings.ReplaceAll(home, `\`, `\\`)+`\\logs"}`, nil); strings.Contains(got, filepath.Base(home)+`\\`) || !strings.Contains(got, `"~`) {
		t.Fatalf("JSON-escaped home kept: %q", got)
	}
	if runtime.GOOS == "windows" {
		if got := redactReport(strings.ToUpper(home)+`\x`, nil); got != `~\x` {
			t.Fatalf("home in another case: %q", got)
		}
	}
}

func TestRedactLinkSecrets(t *testing.T) {
	got := redactLinkSecrets(" https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx?key=0123456789abcdefXY&format=clash ")
	for _, want := range []string{
		"https://panel.example.test/sub/AbCdEfGhIjKlMnOpQrStUvWx?key=0123456789abcdefXY&format=clash",
		"AbCdEfGhIjKlMnOpQrStUvWx",
		"0123456789abcdefXY",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, short := range []string{"sub", "clash", ""} {
		if slices.Contains(got, short) {
			t.Errorf("%q taken for a secret", short)
		}
	}
	if redactLinkSecrets("  ") != nil {
		t.Error("an empty link gave secrets")
	}
}

func TestRedactBodySecrets(t *testing.T) {
	const id = "mikan-account-body"
	root, err := slothDataRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "runtime", id)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	writeSubscriptionBodyCache(dir, []byte(`proxies:
  - {name: a, type: vless, server: a.example.test, port: 443, uuid: 0f9e8d7c-6b5a-4932-8f1e-2d3c4b5a6978,
     reality-opts: {public-key: pubkey-not-secret, short-id: 1a2b3c4d}}
  - {name: b, type: ss, server: b.example.test, port: 8388, cipher: aes-128-gcm, password: 12345678}
  - {name: c, type: hysteria, server: c.example.test, port: 443, auth_str: hy-auth-string}
  - name: d
    type: wireguard
    server: d.example.test
    port: 51820
    private-key: wg-private-key-value
    peers:
      - {public-key: wg-public, pre-shared-key: wg-psk-value}
`))
	got, err := redactBodySecrets(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"0f9e8d7c-6b5a-4932-8f1e-2d3c4b5a6978", "1a2b3c4d", "12345678", "hy-auth-string", "wg-private-key-value", "wg-psk-value"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, public := range []string{"pubkey-not-secret", "wg-public", "a.example.test"} {
		if slices.Contains(got, public) {
			t.Errorf("%q taken for a secret", public)
		}
	}
	if none, err := redactBodySecrets("mikan-account-no-body"); none != nil || err != nil {
		t.Errorf("a profile without a cached body: %q %v", none, err)
	}
}
