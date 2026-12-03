package main

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"SlothClashDesktop/mikanapi"
)

// The logs a problem report attaches (mikan #303, item 4): a line saying what
// runs, the app's part (its diagnostics, then the end of its debug log) and the
// core's log without its debug lines and its line per connection. Each part is
// cleaned first (redactReport) and only then cut to its newest whole lines: the
// last lines tell what failed, and a line cut in two could keep half a secret
// the cleaning no longer recognizes.

const (
	// mikanReportAppBudget is the most bytes the app's part takes; the core's
	// log gets what is left of mikanapi.MaxReportLogs.
	mikanReportAppBudget = 64 << 10
	// mikanReportDiagBudget is the most of the app's part its diagnostics
	// take, so a busy debug log cannot push them out.
	mikanReportDiagBudget = 32 << 10
	// mikanReportDebugTail and mikanReportCoreTail are how much of the end of
	// the debug log and of the core's log is read.
	mikanReportDebugTail = 96 << 10
	mikanReportCoreTail  = 256 << 10
	// mikanReportTextJSON is the most a text of mikanapi.MaxReportText letters
	// takes in the report's JSON (U+2028 is written as six bytes). The logs are
	// fitted with room for the longest text, so the preview shows the very
	// logs a send attaches, whatever the text.
	mikanReportTextJSON = 6 * mikanapi.MaxReportText
)

// The lines that open the app's and the core's part.
const (
	mikanReportAppMark  = "== app =="
	mikanReportCoreMark = "== core =="
)

// mikanReportDebugLog is where the app's debug log is. Tests point it at a
// file of their own: the real one is the developer's.
var mikanReportDebugLog = resolveDebugLogPath

// mikanReportLevelRe finds a log line's level: level=info and level="warning"
// (mihomo), [INFO] (other writers).
var mikanReportLevelRe = regexp.MustCompile(`(?i)(?:\blevel\s*=\s*"?|\[)(trace|debug|info|warning|warn|error|fatal|panic)\b`)

// mikanReportSources is what a report's logs are made of, read at one moment.
type mikanReportSources struct {
	head  string
	diag  []RuntimeDiagEvent
	debug string // the end of the debug log, from a line's start
	core  string // the end of the core's log, from a line's start
}

// mikanReportParts are a report's logs as they are cut: the newest lines of
// each part, oldest first.
type mikanReportParts struct {
	head string
	app  []string // the diagnostics, then the debug log
	core []string
	cut  bool // lines were left out
}

// mikanReportLogs returns the logs a report attaches now, cleaned of secrets,
// and whether older lines were left out.
func (a *App) mikanReportLogs(secrets []string) (string, bool) {
	return mikanReportLogsOf(a.mikanReportSources(), secrets)
}

// mikanReportSources reads the logs: no lock is held over the files.
func (a *App) mikanReportSources() mikanReportSources {
	core := a.ReadServiceLatestLog(mikanReportCoreTail)
	return mikanReportSources{
		head:  a.mikanReportHead(),
		diag:  a.GetRuntimeDiagEvents(),
		debug: mikanReportDebugText(),
		core:  mikanReportFromLineStart(core.Text, core.Truncated),
	}
}

// mikanReportDebugText is the end of the debug log from a line's start; "" when
// there is none.
func mikanReportDebugText() string {
	path := mikanReportDebugLog()
	text := readFileTail(path, mikanReportDebugTail)
	st, err := os.Stat(path)
	return mikanReportFromLineStart(text, err == nil && st.Size() > mikanReportDebugTail)
}

// mikanReportHead says what runs, without the profile's name.
func (a *App) mikanReportHead() string {
	a.mu.RLock()
	core, status, traffic := a.state.Core.Version, a.state.Connection.Status, a.state.Traffic
	a.mu.RUnlock()
	return fmt.Sprintf("Kabosu %s %s/%s, core %s, connection %s, traffic %s",
		AppVersion, runtime.GOOS, runtime.GOARCH, mikanReportWord(core), mikanReportWord(status), mikanReportWord(traffic))
}

// mikanReportWord is v for the head line; "unknown" when it is empty.
func mikanReportWord(v string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return "unknown"
}

// mikanReportFromLineStart drops the first line of a file's end read from its
// middle: that line is a piece of one.
func mikanReportFromLineStart(text string, fromMiddle bool) string {
	if !fromMiddle {
		return text
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		return text[i+1:]
	}
	return ""
}

// mikanReportLogsOf makes a report's logs of src: each part cleaned of secrets,
// then cut to its newest whole lines within its budget, the whole within
// mikanapi.MaxReportLogs and, with the longest text, within
// mikanapi.MaxReportBody.
func mikanReportLogsOf(src mikanReportSources, secrets []string) (string, bool) {
	l := mikanReportParts{head: strings.Join(strings.Fields(redactReport(src.head, secrets)), " ")}
	diag, diagCut := mikanReportPart(mikanReportDiagText(src.diag), secrets, mikanReportDiagBudget)
	debug, debugCut := mikanReportPart(src.debug, secrets, mikanReportAppBudget-mikanReportSize(diag))
	l.app = append(diag, debug...)
	coreBudget := mikanapi.MaxReportLogs - l.markSize() - mikanReportSize(l.app)
	core, coreCut := mikanReportPart(mikanReportCoreText(src.core), secrets, coreBudget)
	l.core = core
	l.cut = diagCut || debugCut || coreCut
	l.fit()
	return l.String(), l.cut
}

// mikanReportDiagText is the diagnostics ring, a line per event: its local
// time, its category and its message.
func mikanReportDiagText(events []RuntimeDiagEvent) string {
	var b strings.Builder
	for _, ev := range events {
		b.WriteString(time.UnixMilli(ev.TsUnixMs).Format(time.RFC3339))
		b.WriteString(" " + ev.Category)
		if ev.Message != "" {
			b.WriteString(" " + ev.Message)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// mikanReportCoreText is the core's log without what tells nothing of a
// failure and says where the user goes: its debug lines and its info line per
// connection. Warnings and errors stay, those of connections too.
func mikanReportCoreText(text string) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		if mikanReportCoreKeeps(line) {
			b.WriteString(line)
		}
	}
	return b.String()
}

// mikanReportCoreKeeps reports whether a line of the core's log goes into a
// report; a line without a level stays.
func mikanReportCoreKeeps(line string) bool {
	m := mikanReportLevelRe.FindStringSubmatch(line)
	if m == nil {
		return true
	}
	switch strings.ToLower(m[1]) {
	case "trace", "debug":
		return false
	case "info":
		return !mikanReportIsConnection(line)
	}
	return true
}

// mikanReportIsConnection reports the core's line of one connection:
// "[TCP] 198.18.0.1:52345 --> example.com:443 match ... using ...".
func mikanReportIsConnection(line string) bool {
	return strings.Contains(line, " --> ") && (strings.Contains(line, "[TCP]") || strings.Contains(line, "[UDP]"))
}

// mikanReportPart cleans a part's text and keeps its newest whole lines within
// budget bytes, each line with its newline; empty lines go.
func mikanReportPart(text string, secrets []string, budget int) ([]string, bool) {
	var lines []string
	for line := range strings.Lines(redactReport(text, secrets)) {
		if line = strings.TrimSuffix(line, "\n"); line != "" {
			lines = append(lines, line)
		}
	}
	return mikanReportNewest(lines, budget)
}

// mikanReportNewest keeps the newest lines (the last ones) within budget bytes
// and reports whether older ones were left out.
func mikanReportNewest(lines []string, budget int) ([]string, bool) {
	size := 0
	for i := len(lines) - 1; i >= 0; i-- {
		size += len(lines[i]) + 1
		if size > budget {
			return lines[i+1:], true
		}
	}
	return lines, false
}

// mikanReportSize is the bytes of lines as written, each with its newline.
func mikanReportSize(lines []string) int {
	n := 0
	for _, line := range lines {
		n += len(line) + 1
	}
	return n
}

// mikanReportDropOldest drops the oldest quarter of lines, at least one.
func mikanReportDropOldest(lines []string) []string {
	if len(lines) == 0 {
		return lines
	}
	return lines[max(1, len(lines)/4):]
}

// markSize is the bytes of the head and the parts' opening lines.
func (l *mikanReportParts) markSize() int {
	return len(l.head) + len(mikanReportAppMark) + len(mikanReportCoreMark) + 3
}

// fit drops the oldest quarter of each part's lines until the report's JSON,
// with the longest text, is within mikanapi.MaxReportBody: quotes and
// backslashes take two bytes there, so logs within MaxReportLogs may not fit.
func (l *mikanReportParts) fit() {
	for len(l.app)+len(l.core) > 0 && (mikanapi.Report{Logs: l.String()}).Size()+mikanReportTextJSON > mikanapi.MaxReportBody {
		l.app = mikanReportDropOldest(l.app)
		l.core = mikanReportDropOldest(l.core)
		l.cut = true
	}
}

func (l *mikanReportParts) String() string {
	var b strings.Builder
	b.Grow(l.markSize() + mikanReportSize(l.app) + mikanReportSize(l.core))
	b.WriteString(l.head + "\n" + mikanReportAppMark + "\n")
	for _, line := range l.app {
		b.WriteString(line + "\n")
	}
	b.WriteString(mikanReportCoreMark + "\n")
	for _, line := range l.core {
		b.WriteString(line + "\n")
	}
	return b.String()
}
