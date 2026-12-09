package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// proxiesOfCore serves GET /proxies with body, as a core's controller does.
func proxiesOfCore(t *testing.T, body string) []ProxyGroup {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	groups, err := pullProxyGroupsFromCore(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	return groups
}

func groupNames(groups []ProxyGroup) []string {
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.Name)
	}
	return out
}

// The core lists its proxies in a map; its GLOBAL lists them in the config's order, the
// proxies first and then the groups as the profile has them.
func TestLiveGroupsKeepTheProfilesOrder(t *testing.T) {
	groups := proxiesOfCore(t, `{"proxies":{
		"Авто":{"type":"URLTest","all":["srv-b","srv-a"],"now":"srv-b"},
		"Быстрые":{"type":"Selector","all":["srv-b"],"now":"srv-b"},
		"GLOBAL":{"type":"Selector","all":["DIRECT","REJECT","srv-b","srv-a","VPN","Авто","Быстрые","PROXY"],"now":"VPN"},
		"PROXY":{"type":"Selector","all":["VPN"],"now":"VPN","hidden":true},
		"VPN":{"type":"Selector","all":["Авто","srv-a","Быстрые"],"now":"Авто"},
		"Zeta":{"type":"Selector","all":["srv-a"],"now":"srv-a"},
		"Alpha":{"type":"Selector","all":["srv-a"],"now":"srv-a"},
		"srv-a":{"type":"Vless"},"srv-b":{"type":"Vless"},"DIRECT":{"type":"Direct"}}}`)
	want := []string{"GLOBAL", "VPN", "Авто", "Быстрые", "PROXY", "Alpha", "Zeta"}
	if got := groupNames(groups); !slices.Equal(got, want) {
		t.Fatalf("groups %q, want %q", got, want)
	}
}

func TestLiveGroupsByNameWithoutGlobal(t *testing.T) {
	groups := proxiesOfCore(t, `{"proxies":{
		"VPN":{"type":"Selector","all":["srv-a"],"now":"srv-a"},
		"Авто":{"type":"URLTest","all":["srv-a"],"now":"srv-a"},
		"PROXY":{"type":"Selector","all":["VPN"],"now":"VPN"},
		"srv-a":{"type":"Vless"}}}`)
	want := []string{"PROXY", "VPN", "Авто"}
	if got := groupNames(groups); !slices.Equal(got, want) {
		t.Fatalf("groups %q, want %q", got, want)
	}
}
