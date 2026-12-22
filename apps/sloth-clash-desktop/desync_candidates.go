package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"SlothClashDesktop/internal/desync"
)

// desyncCaps is what the desync library implements on this OS; the config
// generation and the calibration only use strategies it covers. A variable
// so tests pin one platform's set.
var desyncCaps = desync.Platform

type DesyncNetworkCache struct {
	Network string `json:"network"`
	YouTube string `json:"youtube,omitempty"`
	Discord string `json:"discord,omitempty"`
	Voice   string `json:"voice,omitempty"`
	// Custom maps a custom entry key (domain, or preset:<id>) to its winner
	// (desync.CacheEntry.Custom).
	Custom  map[string]string `json:"custom,omitempty"`
	Updated int64             `json:"updated"`
}

// desyncTunInterface reports an interface that is the core's own TUN (or
// another VPN adapter): it comes and goes with the connection, so it must not
// change which network the device is on. Kabosu's adapter is "SlothClash" on
// Windows (subscription_overlay.go), the core's default "utun*" on macOS and
// "Meta" elsewhere; a name set in the TUN settings counts too.
func desyncTunInterface(name, configured string) bool {
	name = strings.ToLower(name)
	if configured = strings.ToLower(strings.TrimSpace(configured)); configured != "" && name == configured {
		return true
	}
	return strings.Contains(name, "sloth") || strings.Contains(name, "kabosu") || strings.Contains(name, "wintun") ||
		strings.HasPrefix(name, "utun") || name == "meta"
}

func desyncNetworkKey() string {
	// Digest only; neither addresses nor interface identifiers leave this helper.
	var parts []string
	device := currentDesktopPrefs().TUN.Device
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if desyncTunInterface(i.Name, device) {
			continue
		}
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			// The TUN's own ranges (fake-ip 198.18.0.0/16, fdfe:dcba:...) and
			// link-local addresses say nothing about the network.
			if s := a.String(); strings.HasPrefix(s, "198.18.") || strings.HasPrefix(s, "fdfe:dcba:") || strings.HasPrefix(s, "fe80:") {
				continue
			}
			parts = append(parts, fmt.Sprintf("%d:%s:%s", i.Index, i.Name, a.String()))
		}
	}
	sort.Strings(parts)
	build, _ := bundledResources.ReadFile(embeddedCoreBuildFile)
	sum := sha256.Sum256(append([]byte("desync-auto-v1\n"+strings.Join(parts, "\n")), build...))
	return hex.EncodeToString(sum[:12])
}

// desyncCacheEntries converts the persisted winner cache to the catalog's type
// (same fields; DesyncNetworkCache only adds the JSON tags).
func desyncCacheEntries(cache []DesyncNetworkCache) []desync.CacheEntry {
	if len(cache) == 0 {
		return nil
	}
	out := make([]desync.CacheEntry, len(cache))
	for i, c := range cache {
		out[i] = desync.CacheEntry(c)
	}
	return out
}

func desyncCachedSelection(network, service string) string {
	return desync.CachedSelection(desyncCacheEntries(currentDesktopPrefs().DesyncCache), network, service)
}

func saveDesyncSelection(network, service, id string) {
	prefsMu.Lock()
	defer prefsMu.Unlock()
	entries := append([]DesyncNetworkCache(nil), prefsCurrent.DesyncCache...)
	var entry DesyncNetworkCache
	filtered := []DesyncNetworkCache{}
	for _, c := range entries {
		if c.Network == network {
			entry = c
		} else {
			filtered = append(filtered, c)
		}
	}
	entry.Network = network
	entry.Updated = time.Now().Unix()
	if domain, ok := desync.CustomServiceDomain(service); ok {
		// Keep winners of current entries only (the active profile's and
		// the other profiles'), so the cache stays bounded by the entries.
		current := map[string]bool{}
		for _, e := range sanitizeDesyncCustom(prefsCurrent.Desync.Custom) {
			if e.calibrated() {
				current[e.key()] = true
			}
		}
		for key := range desyncOtherProfileKeys {
			current[key] = true
		}
		custom := map[string]string{}
		for d, winner := range entry.Custom {
			if current[d] {
				custom[d] = winner
			}
		}
		custom[domain] = id
		entry.Custom = custom
	}
	switch service {
	case "youtube":
		entry.YouTube = id
	case "discord":
		entry.Discord = id
	case "voice":
		entry.Voice = id
	}
	filtered = append(filtered, entry)
	if len(filtered) > 6 {
		filtered = filtered[len(filtered)-6:]
	}
	prefsCurrent.DesyncCache = filtered
	savePrefsBestEffort(prefsCurrent)
}
