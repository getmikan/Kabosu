package main

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Which services and countries the geo databases know. A GEOSITE or GEOIP rule
// with an unknown name rejects the whole config in the core, so routes check
// against the same files the core will load, and the Routes screen offers them
// as a list.

// RouteCatalog lists the names routes can use, lower case and sorted.
type RouteCatalog struct {
	Geosite []string `json:"geosite"`
	Geoip   []string `json:"geoip"`
}

// GetRouteCatalog is the Wails getter for the route dialog.
func (a *App) GetRouteCatalog() RouteCatalog {
	return RouteCatalog{
		Geosite: sortedGeoNames(a.geoCategories(geositeDB)),
		Geoip:   sortedGeoNames(a.geoCategories(geoipDB)),
	}
}

func sortedGeoNames(names map[string]bool) []string {
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// geoCategories reads the active profile's copy, which is the one the core
// uses, and the app's bundled one when no profile has been run yet. nil when
// neither is there, as in a build without geo data.
func (a *App) geoCategories(db string) map[string]bool {
	a.mu.RLock()
	activeID := strings.TrimSpace(a.state.Profile.ActiveProfileID)
	a.mu.RUnlock()
	if root, err := slothDataRoot(); err == nil && activeID != "" {
		if names, err := readGeoCategories(filepath.Join(root, "runtime", activeID, db)); err == nil {
			return names
		}
	}
	data, err := a.bundle.ReadFile("build/resources/" + db)
	if err != nil {
		return nil
	}
	names, err := parseGeoCategories(data)
	if err != nil {
		return nil
	}
	return names
}

// geoKnown is the check SaveRoute runs. Without a catalog it lets the name pass:
// the overlay checks again against the files of the profile being connected.
func (a *App) geoKnown(db, name string) bool {
	names := a.geoCategories(db)
	return names == nil || names[name]
}

var (
	geoCacheMu sync.Mutex
	geoCache   = map[string]geoCacheEntry{}
)

type geoCacheEntry struct {
	size    int64
	modTime time.Time
	names   map[string]bool
}

// readGeoCategories parses a database once per file version: they weigh up to
// tens of megabytes, and every config write with a geo route asks again.
func readGeoCategories(path string) (map[string]bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	geoCacheMu.Lock()
	entry, ok := geoCache[path]
	geoCacheMu.Unlock()
	if ok && entry.size == st.Size() && entry.modTime.Equal(st.ModTime()) {
		return entry.names, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	names, err := parseGeoCategories(data)
	if err != nil {
		return nil, err
	}
	geoCacheMu.Lock()
	geoCache[path] = geoCacheEntry{size: st.Size(), modTime: st.ModTime(), names: names}
	geoCacheMu.Unlock()
	return names, nil
}

var errGeoFormat = errors.New("not a geo database")

// parseGeoCategories reads the names out of a V2Ray geosite.dat or geoip.dat
// without decoding the rest. Both are a protobuf list: repeated field 1 holds an
// entry, and field 1 of the entry is its name in upper case.
func parseGeoCategories(data []byte) (map[string]bool, error) {
	names := map[string]bool{}
	for len(data) > 0 {
		field, entry, rest, err := nextProtoField(data)
		if err != nil {
			return nil, err
		}
		data = rest
		if field != 1 {
			continue
		}
		for len(entry) > 0 {
			inner, value, after, err := nextProtoField(entry)
			if err != nil {
				return nil, err
			}
			entry = after
			if inner == 1 {
				names[strings.ToLower(string(value))] = true
				break
			}
		}
	}
	return names, nil
}

// nextProtoField splits off one protobuf field; value is set for
// length-delimited ones, the only kind the parser above looks into.
func nextProtoField(data []byte) (field uint64, value, rest []byte, err error) {
	tag, n := binary.Uvarint(data)
	if n <= 0 {
		return 0, nil, nil, errGeoFormat
	}
	data = data[n:]
	field = tag >> 3
	switch tag & 7 {
	case 0:
		_, n := binary.Uvarint(data)
		if n <= 0 {
			return 0, nil, nil, errGeoFormat
		}
		return field, nil, data[n:], nil
	case 1:
		if len(data) < 8 {
			return 0, nil, nil, errGeoFormat
		}
		return field, nil, data[8:], nil
	case 2:
		size, n := binary.Uvarint(data)
		if n <= 0 || size > uint64(len(data)-n) {
			return 0, nil, nil, errGeoFormat
		}
		end := n + int(size)
		return field, data[n:end], data[end:], nil
	case 5:
		if len(data) < 4 {
			return 0, nil, nil, errGeoFormat
		}
		return field, nil, data[4:], nil
	}
	return 0, nil, nil, errGeoFormat
}
