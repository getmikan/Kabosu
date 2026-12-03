package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"SlothClashDesktop/mikanapi"
)

// The servers a reach report may name, and the core's own record of them.

const (
	// reachMaxName is the longest proxy name a report may give, in bytes: the
	// panel ignores a longer one.
	reachMaxName = 256
	// reachHistoryTimeout bounds the read of the core's history (GET /proxies
	// on the local core).
	reachHistoryTimeout = 10 * time.Second
)

// reachRunningConfigPath is the runtime config the core was last given, in a
// profile's runtime dir.
func reachRunningConfigPath(dir string) string {
	return filepath.Join(dir, "config.yaml")
}

// reachTarget is how the profile dials one of its servers, as a reach result
// names it.
type reachTarget struct {
	Server string
	Port   int
	SNI    string // the TLS server name; "" without TLS
}

// reachAddr is a server's address as the core's log names it: the host in
// lower case, without IPv6 brackets.
type reachAddr struct {
	host string
	port int
}

func reachAddrOf(host string, port int) reachAddr {
	return reachAddr{host: strings.ToLower(strings.Trim(host, "[]")), port: port}
}

// reachIndex is the servers a report may name: those of the subscription's
// cached body (the panel's servers, by the panel's names) that the running
// config dials the same way (what the core runs and checks). By name, what a
// report may name; by address, how the core's log names them.
type reachIndex struct {
	stamp reachStamp // of the files it was read from
	// profileAt is when the app got the profile the running config was built
	// from (config.at), unix seconds: the profile_at of a report, which every
	// result kept under this index is pinned to. 0 while unknown (a config
	// built by an older Kabosu, or by hand): no result is kept or sent.
	profileAt int64
	byName    map[string]reachTarget
	byAddr    map[reachAddr][]string
}

// dated reports an index whose results a report may carry: its profile's time
// is known.
func (idx *reachIndex) dated() bool { return idx != nil && idx.profileAt > 0 }

// reachStamp tells one set of the cached body, the running config and its
// profile's time from the next: every body fetch writes the body again, every
// build the config and then the time.
type reachStamp struct {
	body, config, profileAt mikanFileStamp
}

func reachStampOf(dir string) reachStamp {
	if dir == "" {
		return reachStamp{}
	}
	return reachStamp{body: mikanFileStampOf(subscriptionBodyCachePath(dir)), config: mikanFileStampOf(reachRunningConfigPath(dir)),
		profileAt: mikanFileStampOf(appliedAtPath(dir))}
}

// refreshIndex reads the servers again when the cached body, the running
// config or its profile's time changed since. It may run in two tasks at
// once: a read that finds another one stored meanwhile is dropped, so an older
// read never replaces a newer one. An error means a file did not read: the
// index is empty until the files change.
func (c *reachCollector) refreshIndex() error {
	stamp := reachStampOf(c.dir)
	c.mu.Lock()
	cur := c.index
	c.mu.Unlock()
	if cur != nil && cur.stamp == stamp {
		return nil
	}
	// The time before the config: a build writes it after the config, so a
	// newer time never goes with an older config. An older time with a newer
	// config is read again once the time is written: its stamp moved.
	profileAt := reachReadProfileAt(c.dir)
	config, readErr := reachReadRunningConfig(c.dir)
	idx, err := reachIndexOf(readSubscriptionBodyCache(c.dir), config)
	idx.stamp, idx.profileAt = stamp, profileAt
	c.mu.Lock()
	if c.index == cur {
		c.index = idx
	}
	c.mu.Unlock()
	return errors.Join(readErr, err)
}

// reachReadProfileAt is when the app got the profile the running config was
// built from; 0 when unknown.
func reachReadProfileAt(dir string) int64 {
	if dir == "" {
		return 0
	}
	return readProfileAtFile(appliedAtPath(dir))
}

// reachReadRunningConfig reads the runtime config the core was last given; nil
// before the first build.
func reachReadRunningConfig(dir string) ([]byte, error) {
	if dir == "" {
		return nil, nil
	}
	b, err := os.ReadFile(reachRunningConfigPath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// indexNow is the index as last read; it is never changed once stored.
func (c *reachCollector) indexNow() *reachIndex {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.index
}

// reachIndexOf is the index of a subscription body and the running config:
// the servers of the body the config dials the same way. A server the two give
// differently (a refresh brought a body the config was not built from yet, the
// user's template or script changed it) is left out until they agree: the
// core checks the config's server, and its result under the body's address
// would tell the panel of a server nobody checked.
func reachIndexOf(body, config []byte) (*reachIndex, error) {
	idx := &reachIndex{byName: map[string]reachTarget{}, byAddr: map[reachAddr][]string{}}
	served, err := reachTargetsOf(body)
	if err != nil {
		return idx, err
	}
	running, err := reachTargetsOf(config)
	if err != nil {
		return idx, err
	}
	for name, t := range served {
		if r, ok := running[name]; !ok || r != t {
			continue
		}
		idx.byName[name] = t
		k := reachAddrOf(t.Server, t.Port)
		idx.byAddr[k] = append(idx.byAddr[k], name)
	}
	return idx, nil
}

// reachTargetsOf reads the servers of a Clash document (its proxies) by name.
// A server without a name, a server or a port is left out; of two of one name,
// the first counts, as the panel counts it.
func reachTargetsOf(doc []byte) (map[string]reachTarget, error) {
	out := map[string]reachTarget{}
	if len(bytes.TrimSpace(doc)) == 0 {
		return out, nil
	}
	m, err := parseClashDocToMap(doc)
	if err != nil {
		return out, err
	}
	proxies, _ := m["proxies"].([]any)
	for _, raw := range proxies {
		p, _ := raw.(map[string]any)
		name, t, ok := reachTargetOf(p)
		if _, dup := out[name]; ok && !dup {
			out[name] = t
		}
	}
	return out, nil
}

// runningSince is when the running config was written; zero when unknown. The
// core's log from before it is of the config before, whose servers may stand
// at the same addresses under other names.
func (idx *reachIndex) runningSince() time.Time {
	if idx == nil || idx.stamp.config.mod == 0 {
		return time.Time{}
	}
	return time.Unix(0, idx.stamp.config.mod)
}

// reachTargetOf reads one proxy of a Clash document.
func reachTargetOf(m map[string]any) (string, reachTarget, bool) {
	name, _ := m["name"].(string)
	server, _ := m["server"].(string)
	server = strings.TrimSpace(server)
	port := reachPortOf(m["port"])
	if name == "" || len(name) > reachMaxName || server == "" || port == 0 {
		return "", reachTarget{}, false
	}
	return name, reachTarget{Server: server, Port: port, SNI: reachSNIOf(m)}, true
}

// reachPortOf reads a port: a number, or a number written as text; 0 when it
// is neither or out of range.
func reachPortOf(v any) int {
	var n int
	switch x := v.(type) {
	case int:
		n = x
	case string:
		n, _ = strconv.Atoi(strings.TrimSpace(x))
	}
	if n < 1 || n > 65535 {
		return 0
	}
	return n
}

// reachSNIOf is the TLS name a proxy gives: servername, else sni, as the panel
// reads its own profile; "" without either. Whatever the type and tls say: the
// panel gives one only to a server with TLS (TrustTunnel and ShadowQUIC
// included, which carry no tls: true), and skips the result of a server it
// gives one without it.
func reachSNIOf(m map[string]any) string {
	if s, _ := m["servername"].(string); strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	s, _ := m["sni"].(string)
	return strings.TrimSpace(s)
}

// lookupAddr is the one server of the index at host:port; false when none is,
// or several are (the log cannot tell which of them failed).
func (idx *reachIndex) lookupAddr(host string, port int) (string, bool) {
	if idx == nil {
		return "", false
	}
	names := idx.byAddr[reachAddrOf(host, port)]
	if len(names) != 1 {
		return "", false
	}
	return names[0], true
}

// reachCoreProxies is what a reach report reads of the core's GET /proxies: the
// history of the checks of each proxy (the delay tests and the core's own
// health checks; delay 0 = failed).
type reachCoreProxies struct {
	Proxies map[string]struct {
		History []reachCoreRecord `json:"history"`
	} `json:"proxies"`
}

type reachCoreRecord struct {
	Time  time.Time `json:"time"`
	Delay int       `json:"delay"`
}

// reachCoreHistory is the newest check of each proxy the core keeps, as
// results; nil when the core does not run or did not answer.
func (a *App) reachCoreHistory(ctx context.Context) map[string]reachNote {
	a.mu.RLock()
	running := a.state.Core.Running
	a.mu.RUnlock()
	if !running {
		return nil
	}
	hctx, cancel := context.WithTimeout(ctx, reachHistoryTimeout)
	defer cancel()
	var out reachCoreProxies
	if err := a.coreGetJSON(hctx, "/proxies", &out); err != nil {
		if ctx.Err() == nil {
			a.appendRuntimeDiag(mikanDiagReach, "history_unread")
		}
		return nil
	}
	return out.latest()
}

// reachNoteCoreHistory keeps the checks of the core's history made since the
// last report, while no other result waits (a report that goes reads the
// history itself): the core's own health checks are results too, and without
// this they would reach the panel only when the user tests a server or a
// connection fails.
func (a *App) reachNoteCoreHistory(ctx context.Context, c *reachCollector, now time.Time) {
	if c.waiting() {
		return
	}
	history := a.reachCoreHistory(ctx)
	if len(history) == 0 {
		return
	}
	a.reachRefreshIndex(c)
	c.addHistory(now, history)
}

// reachRefreshIndex reads c's servers again when the files changed: a result
// is matched against the servers as they are now. A file that does not read
// is logged by its code.
func (a *App) reachRefreshIndex(c *reachCollector) {
	if err := c.refreshIndex(); err != nil {
		a.appendRuntimeDiag(mikanDiagReach, "index_unread")
	}
}

// latest is the newest record of each proxy: a delay got through, 0 failed in
// a way the history does not tell.
func (r reachCoreProxies) latest() map[string]reachNote {
	out := make(map[string]reachNote, len(r.Proxies))
	for name, p := range r.Proxies {
		var last reachCoreRecord
		for _, h := range p.History {
			if h.Time.After(last.Time) {
				last = h
			}
		}
		if last.Time.IsZero() {
			continue
		}
		n := reachNote{Result: mikanapi.Other, At: last.Time}
		if last.Delay > 0 {
			n.Result, n.Ms = mikanapi.OK, last.Delay
		}
		out[name] = n
	}
	return out
}
