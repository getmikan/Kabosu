package main

import (
	"cmp"
	"slices"
	"strings"
)

// sortProxyGroupsAsProfile puts the core's groups in the profile's order, the order the
// Proxies screen and Home show them in (and the one the profile's groups have before Connect).
// GET /proxies is a map and keeps no order, but the core's GLOBAL lists every proxy and group
// as the config has them: Citrus, like mihomo, adds the proxies and then the groups in the
// config's order. GLOBAL itself comes first; groups GLOBAL does not list (all of them when the
// core reports no GLOBAL) follow by name.
func sortProxyGroupsAsProfile(groups []ProxyGroup) {
	var order []string
	for _, g := range groups {
		if g.Name == "GLOBAL" {
			order = g.Proxies
		}
	}
	rank := make(map[string]int, len(order))
	for i, name := range order {
		if _, seen := rank[name]; !seen {
			rank[name] = i
		}
	}
	at := func(g ProxyGroup) int {
		if g.Name == "GLOBAL" {
			return -1
		}
		if i, ok := rank[g.Name]; ok {
			return i
		}
		return len(order)
	}
	slices.SortFunc(groups, func(a, b ProxyGroup) int {
		return cmp.Or(cmp.Compare(at(a), at(b)), strings.Compare(a.Name, b.Name))
	})
}
