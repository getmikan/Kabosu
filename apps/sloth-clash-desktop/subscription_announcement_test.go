package main

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

// announcementLines is an announcement as a mikan panel sends it to Kabosu: its lines, a blank
// line between paragraphs and the spaces a line starts with, the first line's too.
const announcementLines = "  тариф: 💻 Премиум\n\nосталось дней: 28\n    до 01.01.2027"

func base64Announce(text string) string {
	return "base64:" + base64.StdEncoding.EncodeToString([]byte(text))
}

func TestNormalizeSubscriptionAnnouncementKeepsLinesAndIndents(t *testing.T) {
	cases := []struct{ name, header, want string }{
		{"lines", base64Announce(announcementLines), announcementLines},
		{"blank lines and spaces around", base64Announce("\n \n" + announcementLines + "  \n\n"), announcementLines},
		{"CRLF", base64Announce("a\r\n\r\n  b"), "a\n\n  b"},
		{"one line", base64Announce("Скидка 20% до пятницы"), "Скидка 20% до пятницы"},
		{"plain with a literal \\n", `Скидка 20%\n  до пятницы`, "Скидка 20%\n  до пятницы"},
		{"only spaces", base64Announce(" \n\t\n "), ""},
	}
	for _, c := range cases {
		if got := normalizeSubscriptionAnnouncementFromHeader(c.header); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSubscriptionAnnouncementURLBesideItsLines(t *testing.T) {
	h := http.Header{}
	h.Set("Announce", base64Announce(announcementLines))
	h.Set("Announce-Url", "https://t.me/support")
	if p := parseSubscriptionPanel("https://panel.example.test/sub", h); p == nil || p.AnnouncementURL != "https://t.me/support" {
		t.Fatalf("announcement link lost: %+v", p)
	}
}

// serveAnnouncement serves a subscription whose answer carries announce in Announce.
func serveAnnouncement(t *testing.T, announce string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Announce", announce)
		w.Header().Set("Content-Type", "text/yaml")
		_, _ = w.Write([]byte(updateStatusTestYAML))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/sub/token"
}

// From the subscription's answer to profiles.json: the peek, the import and a refresh keep the
// announcement's lines and the first line's indent.
func TestSubscriptionAnnouncementReachesTheProfileWithItsLines(t *testing.T) {
	subURL := serveAnnouncement(t, base64Announce(announcementLines))

	peek, err := peekSubscription(context.Background(), subURL)
	if err != nil || peek.SubscriptionAnnouncement != announcementLines {
		t.Fatalf("peek: %q, %v", peek.SubscriptionAnnouncement, err)
	}

	imported, err := (&App{}).ImportProfileFromURL("", subURL)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if got := imported.Profile.Profiles[0].SubscriptionAnnouncement; got != announcementLines {
		t.Fatalf("import stored %q", got)
	}

	const id = "profile-910101"
	a := &App{profiles: []Profile{{ID: id, Name: "lines", Type: "subscription", URL: subURL}}}
	refreshed, err := a.refreshProfileSubscription(id, false)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := refreshed.Profile.Profiles[0].SubscriptionAnnouncement; got != announcementLines {
		t.Fatalf("refresh stored %q", got)
	}

	saved := &App{}
	saved.loadProfilesFromDisk()
	if len(saved.profiles) != 1 || saved.profiles[0].SubscriptionAnnouncement != announcementLines {
		t.Fatalf("profiles.json gave back %+v", saved.profiles)
	}
}
