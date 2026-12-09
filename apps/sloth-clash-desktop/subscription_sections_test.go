package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// sectionsHeader is X-Mikan-Sections as a mikan panel sends it: "base64:" and the JSON.
func sectionsHeader(json string) string {
	return "base64:" + base64.StdEncoding.EncodeToString([]byte(json))
}

func TestMikanSectionsAsThePanelSendsThem(t *testing.T) {
	h := http.Header{}
	h.Set("X-Mikan-Sections", sectionsHeader(`{"v":1,"main":"VPN","sections":[`+
		`{"id":3,"name":"Быстрые","group":"Быстрые","proxies":["🇳🇱 Vision","🇳🇱 XHTTP"]},`+
		`{"id":5,"name":"Для игр","group":"Для игр 2","proxies":null,"icon":"🎮"}],"later":{"x":1}}`))
	p := parseSubscriptionPanel("https://panel.example.test/sub", h)
	want := &MikanSections{Main: "VPN", Sections: []MikanSection{
		{ID: 3, Name: "Быстрые", Group: "Быстрые", Proxies: []string{"🇳🇱 Vision", "🇳🇱 XHTTP"}},
		{ID: 5, Name: "Для игр", Group: "Для игр 2"},
	}}
	if p == nil || !reflect.DeepEqual(p.Sections, want) {
		t.Fatalf("sections = %+v, want %+v", p, want)
	}
	if !p.Mikan {
		t.Fatal("a panel that sends sections not seen as mikan")
	}
	if parseSubscriptionPanel("http://panel.example.test/sub", h) != nil {
		t.Fatal("a plain-http subscription got sections")
	}
}

func TestMikanSectionsPlainJSONAndNulls(t *testing.T) {
	got := parseMikanSections(`{"v":1,"main":null,"sections":[{"id":1,"name":"Резерв","group":null,"proxies":[]}]}`)
	want := &MikanSections{Sections: []MikanSection{{ID: 1, Name: "Резерв"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sections = %+v, want %+v", got, want)
	}
}

func TestMikanSectionsRefused(t *testing.T) {
	for name, raw := range map[string]string{
		"absent":         "",
		"another v":      `{"v":2,"main":"VPN","sections":[{"id":1,"name":"A","group":"A"}]}`,
		"no v":           `{"main":"VPN","sections":[{"id":1,"name":"A","group":"A"}]}`,
		"not base64":     "base64:not-valid!",
		"not JSON":       sectionsHeader(`{"v":1,"sections":[`),
		"a wrong type":   `{"v":1,"sections":[{"id":"one","name":"A","group":"A"}]}`,
		"no sections":    `{"v":1,"main":"VPN","sections":[]}`,
		"only nameless":  `{"v":1,"main":"VPN","sections":[{"id":1,"name":" \u0007 ","group":"A"}]}`,
		"over 64 KiB":    `{"v":1,"main":"` + strings.Repeat("a", 64*1024) + `","sections":[{"id":1,"name":"A","group":"A"}]}`,
		"sections array": `[{"id":1,"name":"A","group":"A"}]`,
	} {
		if got := parseMikanSections(raw); got != nil {
			t.Errorf("%s: accepted as %+v", name, got)
		}
	}
}

func TestMikanSectionsNamesAsShown(t *testing.T) {
	long := strings.Repeat("я", 70)
	got := parseMikanSections(`{"v":1,"main":"VPN","sections":[` +
		`{"id":1,"name":"  Бы\u0000стр\nые \u001b","group":"Быстрые"},` +
		`{"id":2,"name":"","group":"Пустой"},` +
		`{"id":3,"name":"` + long + `","group":"Длинный"}]}`)
	if got == nil || len(got.Sections) != 2 {
		t.Fatalf("sections = %+v", got)
	}
	if got.Sections[0].Name != "Быстрые" || got.Sections[0].Group != "Быстрые" {
		t.Fatalf("control characters kept: %+v", got.Sections[0])
	}
	if got.Sections[1].Name != strings.Repeat("я", 64) || got.Sections[1].ID != 3 {
		t.Fatalf("a long name not cut to 64: %+v", got.Sections[1])
	}
}

func TestMikanSectionsProfileNamesByteForByte(t *testing.T) {
	long := strings.Repeat("g", 1025)
	got := parseMikanSections(`{"v":1,"main":" VPN ","sections":[` +
		`{"id":1,"name":"A","group":" Группа  A ","proxies":["a"," ","","b ` + long + `"," c "]},` +
		`{"id":2,"name":"B","group":"` + long + `"},` +
		`{"id":3,"name":"C","group":" VPN "},` +
		`{"id":4,"name":"D","group":"   "}]}`)
	if got == nil || got.Main != " VPN " || len(got.Sections) != 4 {
		t.Fatalf("sections = %+v", got)
	}
	if s := got.Sections[0]; s.Group != " Группа  A " || !reflect.DeepEqual(s.Proxies, []string{"a", " c "}) {
		t.Fatalf("names of the profile changed: %+v", s)
	}
	for _, s := range got.Sections[1:] {
		if s.Group != "" {
			t.Errorf("section %d keeps group %.20q", s.ID, s.Group)
		}
	}
}

func TestMikanSectionsBounds(t *testing.T) {
	var sections, proxies []string
	for i := range 70 {
		sections = append(sections, fmt.Sprintf(`{"id":%d,"name":"S%d","group":"S%d"}`, i, i, i))
	}
	for i := range 4100 {
		proxies = append(proxies, fmt.Sprintf(`"p%d"`, i))
	}
	sections[0] = `{"id":0,"name":"S0","group":"S0","proxies":[` + strings.Join(proxies, ",") + `]}`
	got := parseMikanSections(`{"v":1,"main":"VPN","sections":[` + strings.Join(sections, ",") + `]}`)
	if got == nil || len(got.Sections) != 64 || got.Sections[63].Name != "S63" {
		t.Fatalf("not the first 64 sections: %d", len(got.Sections))
	}
	if n := len(got.Sections[0].Proxies); n != 4096 || got.Sections[0].Proxies[4095] != "p4095" {
		t.Fatalf("not the first 4096 servers: %d", n)
	}
}

func TestMikanSectionsKeptPerProfileAndDroppedWithTheHeader(t *testing.T) {
	dir := t.TempDir()
	const link = "https://panel.example.test/sub"
	h := http.Header{}
	h.Set("X-Mikan-Sections", sectionsHeader(`{"v":1,"main":"VPN","sections":[{"id":3,"name":"Быстрые","group":"Быстрые","proxies":["a"]}]}`))
	persistBrandManifestFromHeaders(dir, link, h)
	p := readSubscriptionPanel(dir)
	if p == nil || p.Sections == nil || p.Sections.Main != "VPN" || p.Sections.Sections[0].Group != "Быстрые" {
		t.Fatalf("sections not kept: %+v", p)
	}
	h.Del("X-Mikan-Sections")
	h.Set("X-Mikan-Conn", "1043.0f9e8d7c6b5a4932")
	persistBrandManifestFromHeaders(dir, link, h)
	if p := readSubscriptionPanel(dir); p == nil || p.Sections != nil {
		t.Fatalf("sections of an answer without them survived: %+v", p)
	}
}
