package main

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Size caps for JSON read from the core controller. They exist only to bound
// memory if the core misbehaves; a cap that a healthy core can exceed is a bug,
// because the old io.ReadAll(io.LimitReader(...)) pattern silently truncated
// the body and the user saw "unexpected end of JSON input" over an empty page.
//
// Sizes measured with core-shaped bodies (every field the core emits, long
// names, full 10-entry delay history):
//   - /connections: ~920 B per connection; 20k connections = 17.6 MiB.
//     32 MiB leaves room for ~36k connections (TUN with a busy browser plus
//     torrent/game clients).
//   - /proxies: ~2.5 KB per proxy (history + two extra test URLs) plus every
//     group listing all nodes; 10k proxies = 23.6 MiB. 48 MiB leaves room for
//     ~20k proxies.
//   - /rules: ~120 B per rule; 8 MiB covers ~70k rules.
//   - Anything else (/proxies/<name>, /group/<name>, /configs): the largest is
//     a single group detail whose "all" lists every node, about 45 B per
//     member, so 4 MiB covers groups with ~90k members.
const (
	coreConnectionsMaxJSONBytes = 32 << 20
	coreProxiesMaxJSONBytes     = 48 << 20
	coreRulesMaxJSONBytes       = 8 << 20
	coreDefaultMaxJSONBytes     = 4 << 20
	// Fixed-shape replies: {"version":..,"meta":..} and {"delay":N}.
	coreVersionMaxJSONBytes = 64 << 10
	coreDelayMaxJSONBytes   = 4 << 10
	// HTTP error bodies are only quoted in messages; truncating them is fine.
	coreErrorBodyMaxBytes = 4096
)

// coreJSONLimitForRoute picks the cap for a controller route (query ignored).
func coreJSONLimitForRoute(route string) int64 {
	path, _, _ := strings.Cut(route, "?")
	path = strings.TrimRight(path, "/")
	switch path {
	case "/connections":
		return coreConnectionsMaxJSONBytes
	case "/proxies", "/providers/proxies":
		return coreProxiesMaxJSONBytes
	case "/rules", "/providers/rules":
		return coreRulesMaxJSONBytes
	case "/version":
		return coreVersionMaxJSONBytes
	}
	if strings.HasSuffix(path, "/delay") {
		// /proxies/<name>/delay is {"delay":N}; /group/<name>/delay maps every
		// member to its delay, sized like a group detail.
		if strings.HasPrefix(path, "/proxies/") {
			return coreDelayMaxJSONBytes
		}
		return coreDefaultMaxJSONBytes
	}
	return coreDefaultMaxJSONBytes
}

// readCoreJSONBody reads a 2xx controller body for route, refusing one over
// its cap (coreJSONLimitForRoute) instead of truncating it.
func readCoreJSONBody(reader io.Reader, method, route string) ([]byte, error) {
	path, _, _ := strings.Cut(route, "?")
	return readBounded(reader, method+" "+path, coreJSONLimitForRoute(route))
}

// readCoreErrorBody returns the (possibly truncated) text of a non-2xx body.
func readCoreErrorBody(reader io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(reader, coreErrorBodyMaxBytes))
	return strings.TrimSpace(string(b))
}

// readRulesOverviewJSON reads a /rules or /providers/rules body. The frontend
// parses it as JSON, so truncating its text (as a display cap once did)
// corrupts it and turns a connected, populated core into an empty table.
func readRulesOverviewJSON(reader io.Reader, route string) ([]byte, error) {
	body, err := readCoreJSONBody(reader, "GET", route)
	if err != nil {
		return nil, err
	}
	if !json.Valid(body) {
		return nil, errInvalidRulesJSON
	}
	return body, nil
}

var errInvalidRulesJSON = errors.New("core returned invalid rules JSON")
