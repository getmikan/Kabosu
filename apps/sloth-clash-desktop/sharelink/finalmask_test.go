package sharelink

import (
	"net/url"
	"reflect"
	"testing"
)

func TestFinalMaskFragmentMapping(t *testing.T) {
	for _, tc := range []struct {
		name string
		fm   string
		want map[string]any // nil: no fragment-opts
	}{
		{"all keys", `{"tcp":[{"type":"header-custom","settings":{}},{"type":"fragment","settings":{"packets":"tlshello","length":"10-20","delay":0,"maxSplit":"5-9"}}]}`,
			map[string]any{"packets": "tlshello", "length": "10-20", "delay": "0", "max-split": "5-9"}},
		{"numbers truncate", `{"tcp":[{"type":"fragment","settings":{"length":5.9,"delay":1e1}}]}`,
			map[string]any{"length": "5", "delay": "10"}},
		{"lists give their first entry", `{"tcp":[{"type":"fragment","settings":{"packets":"tlshello","lengths":["10-20","30"],"delays":[0]}}]}`,
			map[string]any{"packets": "tlshello", "length": "10-20", "delay": "0"}},
		{"explicit value wins over list", `{"tcp":[{"type":"fragment","settings":{"length":"7","lengths":["10-20"],"delays":["3-4"]}}]}`,
			map[string]any{"length": "7", "delay": "3-4"}},
		{"reversed range kept as given", `{"tcp":[{"type":"fragment","settings":{"length":"20-10"}}]}`,
			map[string]any{"length": "20-10"}},
		{"no settings defaults to tlshello", `{"tcp":[{"type":"fragment"}]}`,
			map[string]any{"packets": "tlshello"}},
		{"unknown keys ignored", `{"tcp":[{"type":"fragment","settings":{"packets":"tlshello","interval":"1-2","foo":true}}],"udp":[{"type":"noise"}]}`,
			map[string]any{"packets": "tlshello"}},
		{"type is case-insensitive", `{"tcp":[{"type":"Fragment","settings":{"packets":"TLSHello"}}]}`,
			map[string]any{"packets": "TLSHello"}},
		{"bool and null values ignored", `{"tcp":[{"type":"fragment","settings":{"packets":true,"length":null,"delay":"1"}}]}`,
			map[string]any{"delay": "1"}},
		{"values with spaces", `{"tcp":[{"type":"fragment","settings":{"length":" 10 - 20 "}}]}`,
			map[string]any{"length": " 10 - 20 "}},

		// Citrus cuts only the ClientHello: Xray's other kind, a range of writes, is refused.
		{"packets as a range of writes", `{"tcp":[{"type":"fragment","settings":{"packets":"1-3"}}]}`, nil},
		{"packets word", `{"tcp":[{"type":"fragment","settings":{"packets":"first"}}]}`, nil},
		{"length from 0", `{"tcp":[{"type":"fragment","settings":{"length":"0-5"}}]}`, nil},
		{"length list from 0", `{"tcp":[{"type":"fragment","settings":{"lengths":["0-5"]}}]}`, nil},
		{"negative max-split", `{"tcp":[{"type":"fragment","settings":{"maxSplit":"-2"}}]}`, nil},
		{"range above int32", `{"tcp":[{"type":"fragment","settings":{"length":"1-2147483648"}}]}`, nil},
		{"huge number", `{"tcp":[{"type":"fragment","settings":{"delay":1e300}}]}`, nil},
		{"bad range text", `{"tcp":[{"type":"fragment","settings":{"delay":"1-x"}}]}`, nil},
		{"only the first fragment mask counts", `{"tcp":[{"type":"fragment","settings":{"packets":"abc"}},{"type":"fragment","settings":{"packets":"tlshello"}}]}`, nil},
		{"fragment under udp only", `{"udp":[{"type":"fragment","settings":{"packets":"tlshello"}}]}`, nil},
		{"malformed json", `{"tcp":[{"type":"fragment"`, nil},
		{"settings not an object", `{"tcp":[{"type":"fragment","settings":[1]}]}`, nil},
		{"empty", ``, nil},
	} {
		got := fragmentOptsFromFinalMask(tc.fm)
		if tc.want == nil && got != nil || tc.want != nil && !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: fragment-opts = %#v, want %#v", tc.name, got, tc.want)
		}
	}
}

// The mask lands on the vless proxy only with TLS (or REALITY), and a bad one
// leaves the link importing without it.
func TestParseVlessFinalMaskFragment(t *testing.T) {
	fm := url.QueryEscape(`{"tcp":[{"type":"fragment","settings":{"packets":"tlshello","length":"100-200","delay":"0"}}]}`)
	bad := url.QueryEscape(`{"tcp":[{"type":"fragment","settings":{"packets":"1-3"}}]}`)
	base := "vless://11111111-2222-3333-4444-555555555555@example.com:443?type=tcp"
	want := map[string]any{"packets": "tlshello", "length": "100-200", "delay": "0"}
	for _, tc := range []struct {
		name, link string
		want       map[string]any
	}{
		{"tls", base + "&security=tls&sni=example.com&fm=" + fm, want},
		{"reality", base + "&security=reality&sni=example.com&pbk=abc&sid=01&fm=" + fm, want},
		{"no tls", base + "&security=none&fm=" + fm, nil},
		{"no fm", base + "&security=tls&sni=example.com", nil},
		{"refused by the check", base + "&security=tls&sni=example.com&fm=" + bad, nil},
	} {
		p, err := ParseLink(tc.link + "#" + tc.name)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got, has := p["fragment-opts"]
		if tc.want == nil {
			if has {
				t.Errorf("%s: fragment-opts = %#v, want none", tc.name, got)
			}
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: fragment-opts = %#v, want %#v", tc.name, got, tc.want)
		}
	}
}
