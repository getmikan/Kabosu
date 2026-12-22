package main

import (
	"testing"

	"github.com/Nemu-x/desync/presets"
)

// presetID is the catalog ID of the preset called name.
func presetID(t *testing.T, name string) string {
	t.Helper()
	for _, p := range presets.TCP() {
		if p.Name == name {
			return p.ID()
		}
	}
	for _, p := range presets.UDP() {
		if p.Name == name {
			return p.ID()
		}
	}
	t.Fatalf("no preset %s", name)
	return ""
}

// desyncMembers is a generated group's members. They are []any, like the
// members of a group read from YAML, which the rest of the pipeline expects.
func desyncMembers(g map[string]any) []string {
	var names []string
	for _, raw := range desyncSlice(g["proxies"]) {
		name, _ := raw.(string)
		names = append(names, name)
	}
	return names
}
