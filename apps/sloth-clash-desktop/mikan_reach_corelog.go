package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"SlothClashDesktop/mikanapi"
)

// The core's log as a source of reach results: while connected, the failed
// dials of the subscription's servers the core logs, as in
//
//	time="..." level=warning msg="[TCP] dial Proxy (match Match/) 127.0.0.1:50000 --> example.com:443
//	error: nl.example.com:443 connect error: dial tcp 203.0.113.5:443: i/o timeout"
//
// Only the bytes the core appended since the last read are read, and only the
// lines holding reachLogMarker are looked at. The same task looks at the core's
// history every reachHistoryEvery while no result waits: the checks the core
// makes of its own accord (health checks of its groups and providers) say
// which servers get through even when nothing fails.

const (
	reachLogEvery     = time.Minute     // how often the core's log is read
	reachLogMaxRead   = 256 << 10       // the most of it read at once: the newest bytes
	reachLogMarker    = "connect error" // what a failed dial's line holds
	reachHistoryEvery = 5 * time.Minute // how often the core's history is looked at
)

// reachLogTags may stand between a server's address and reachLogMarker.
var reachLogTags = []string{" (restls)", " (jls)", " udp"}

// reachLogCauses read a failed dial's cause as the panel's outcome: the first
// that matches, in this order (a TLS handshake that timed out is tls). The
// words are Go's and Windows' (WSAETIMEDOUT: "did not properly respond").
var reachLogCauses = []struct {
	outcome mikanapi.Outcome
	words   []string
}{
	{mikanapi.DNS, []string{"no such host", "lookup ", "server misbehaving"}},
	{mikanapi.Refused, []string{"connection refused", "actively refused"}},
	{mikanapi.Reset, []string{"connection reset", "forcibly closed", "broken pipe", "eof"}},
	{mikanapi.TLS, []string{"tls:", "x509", "certificate", "handshake", "reality"}},
	{mikanapi.Timeout, []string{"timeout", "timed out", "deadline exceeded", "did not properly respond"}},
}

// reachLogTimeKeys open the time of a log line: the core's text format
// (time="...") and its JSON format ("time":"...").
var reachLogTimeKeys = []string{`time="`, `"time":"`}

// runReachCoreLog notes, once a minute, the failed dials of the subscription's
// servers the core logged since the last look, and every reachHistoryEvery the
// core's own checks, until ctx is done.
func (a *App) runReachCoreLog(ctx context.Context, key, profileID string) {
	w := &a.mikanWatch
	clock := w.clockOf()
	r := reachLogStart(profileID)
	var historyAt time.Time
	for clock.Sleep(ctx, reachLogEvery, nil) {
		now, c := clock.Now(), w.collectorOf(key)
		a.reachReadCoreLog(r, c, now)
		if c != nil && now.Sub(historyAt) >= reachHistoryEvery {
			historyAt = now
			a.reachNoteCoreHistory(ctx, c, now)
		}
	}
}

// reachReadCoreLog notes the failed dials the core logged since the last read.
func (a *App) reachReadCoreLog(r *reachLogReader, c *reachCollector, now time.Time) {
	text, err := r.read()
	if err != nil {
		if !r.failing {
			a.appendRuntimeDiag(mikanDiagReach, "log_unread")
		}
		r.failing = true
		return
	}
	r.failing = false
	if c == nil || len(text) == 0 {
		return
	}
	a.reachRefreshIndex(c)
	c.add(now, reachLogFailures(text, c.indexNow(), now))
}

// reachLogReader reads what the core appends to its log (coreLogPathForProfile).
type reachLogReader struct {
	profileID string
	path      string      // the log last read
	offset    int64       // where the next read starts in it
	file      os.FileInfo // its identity, to tell a new file at the same path; nil while there was none
	failing   bool        // the last read failed (logged once, until a read works)
}

// reachLogStart begins at the log's current end: what the core logged before
// is no news.
func reachLogStart(profileID string) *reachLogReader {
	r := &reachLogReader{profileID: profileID}
	path, err := coreLogPathForProfile(profileID)
	if err != nil {
		return r
	}
	r.path = path
	f, err := os.Open(path)
	if err != nil {
		return r // no log yet: all of it will be news
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil {
		r.file, r.offset = st, st.Size()
	}
	return r
}

// read returns the whole lines the core appended since the last read, at most
// reachLogMaxRead (the newest). A new file at the same path (the core started
// again and its old log was moved aside) is read from its start. A log at
// another path (the service's log after the core's own) is read from its end,
// so that no old line passes for news.
func (r *reachLogReader) read() ([]byte, error) {
	path, err := coreLogPathForProfile(r.profileID)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// The identity comes from the open file: a FileInfo of os.Stat on Windows
	// would look it up by path later, when the path may name another file.
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	from := r.startIn(path, st)
	r.path, r.file = path, st
	return r.readLines(f, from, st.Size())
}

// startIn is where the read of the log at path, now st, starts.
func (r *reachLogReader) startIn(path string, st os.FileInfo) int64 {
	switch {
	case path != r.path:
		return st.Size()
	case r.file == nil, !os.SameFile(r.file, st), st.Size() < r.offset:
		return 0
	}
	return r.offset
}

// readLines reads f from from to size, the newest reachLogMaxRead at most, cut
// to whole lines; the next read starts after the last of them, so a line the
// core is still writing waits for it.
func (r *reachLogReader) readLines(f *os.File, from, size int64) ([]byte, error) {
	cut := size-from > reachLogMaxRead
	if cut {
		from = size - reachLogMaxRead
	}
	r.offset = from
	if size <= from {
		return nil, nil
	}
	buf := make([]byte, size-from)
	n, err := f.ReadAt(buf, from)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	buf = buf[:n]
	end := bytes.LastIndexByte(buf, '\n')
	if end < 0 {
		return nil, nil
	}
	r.offset = from + int64(end) + 1
	buf = buf[:end+1]
	if cut {
		// The read began inside a line, whose head went with the older bytes.
		buf = buf[bytes.IndexByte(buf, '\n')+1:]
	}
	return buf, nil
}

// reachLogFailures reads the failed dials in text: per server of the index,
// the latest line's outcome at the time the line was logged.
func reachLogFailures(text []byte, idx *reachIndex, now time.Time) map[string]reachNote {
	out := map[string]reachNote{}
	marker := []byte(reachLogMarker)
	for {
		i := bytes.Index(text, marker)
		if i < 0 {
			return out
		}
		start := bytes.LastIndexByte(text[:i], '\n') + 1
		end := len(text)
		if j := bytes.IndexByte(text[i:], '\n'); j >= 0 {
			end = i + j
		}
		if name, n, ok := reachLogNote(string(text[start:end]), idx, now); ok && !n.At.Before(out[name].At) {
			out[name] = n
		}
		text = text[end:]
	}
}

// reachLogNote reads one log line of a failed dial of a server of the index,
// logged while the core ran the config the index was read with.
func reachLogNote(line string, idx *reachIndex, now time.Time) (string, reachNote, bool) {
	host, port, cause, ok := reachLogDial(line)
	if !ok {
		return "", reachNote{}, false
	}
	name, ok := idx.lookupAddr(host, port)
	at := reachLogTime(line, now)
	if !ok || at.Before(idx.runningSince()) {
		return "", reachNote{}, false
	}
	return name, reachNote{Result: reachLogOutcome(cause), At: at}, true
}

// reachLogDial reads "<host>:<port> connect error: <cause>" in a log line, the
// address maybe followed by a tag (reachLogTags). Of nested failures (a proxy
// dialed through another) the last is the one that failed itself. A line with
// no address before the marker ("xdrive connect error") reads as nothing.
func reachLogDial(line string) (string, int, string, bool) {
	i := strings.LastIndex(line, reachLogMarker)
	if i < 0 {
		return "", 0, "", false
	}
	cause := strings.TrimSpace(strings.TrimPrefix(line[i+len(reachLogMarker):], ":"))
	before := strings.TrimSpace(line[:i])
	for _, tag := range reachLogTags {
		before = strings.TrimSuffix(before, tag)
	}
	host, port, ok := reachSplitAddr(before[strings.LastIndexAny(before, " \t\"'=")+1:])
	return host, port, cause, ok
}

// reachSplitAddr reads "<host>:<port>" or "[<v6>]:<port>".
func reachSplitAddr(addr string) (string, int, bool) {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return "", 0, false
	}
	port := reachPortOf(portText)
	return host, port, port != 0
}

// reachLogOutcome reads a failed dial's cause (reachLogCauses).
func reachLogOutcome(cause string) mikanapi.Outcome {
	c := strings.ToLower(cause)
	for _, k := range reachLogCauses {
		for _, w := range k.words {
			if strings.Contains(c, w) {
				return k.outcome
			}
		}
	}
	return mikanapi.Other
}

// reachLogTime is when a log line was written; fallback when it names no time
// that reads, or a later one (a clock that moved back).
func reachLogTime(line string, fallback time.Time) time.Time {
	for _, key := range reachLogTimeKeys {
		_, rest, found := strings.Cut(line, key)
		if !found {
			continue
		}
		value, _, closed := strings.Cut(rest, `"`)
		t, err := time.Parse(time.RFC3339Nano, value)
		if closed && err == nil && !t.After(fallback) {
			return t
		}
	}
	return fallback
}
