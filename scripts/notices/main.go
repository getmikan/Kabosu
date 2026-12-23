// Command notices writes the third-party notices of a Go program: the
// license and notice files of every module its packages are built from, and
// the license of the Go standard library and runtime, which every Go binary
// contains.
//
// The modules are those `go list -deps` reports for each GOOS/GOARCH given
// with -platforms, so a module that only one platform builds is listed too.
// For each package the program uses, the license files are taken from the
// package's directory and every directory above it up to the module root: a
// package that carries code under its own license keeps that license next to
// the module's. A module that is not in the module cache yet is downloaded
// by go list, as a build would download it.
//
// The program's own modules (the main module and those given with -exclude)
// are not listed, but a directory inside them that has license or notice
// files of its own next to its code, as code copied from another project
// has, is: those are terms the program's binaries have to carry too. A
// licenses directory there is the program's own business (the texts of
// assets it handles itself, say) and is left alone.
//
// A module that ships no license file stops the run, so that a new
// dependency without one is noticed before a release goes out without its
// terms. A NOTICE file is passed on but does not count: it is not a license.
//
// Usage:
//
//	notices [-C dir] [-platforms "linux/amd64 windows/arm64"] [-tags t1,t2]
//	    [-cgo 0|1|goos,...] [-exclude mod1,mod2] [-name Program] [-o file] [packages]
//
// The packages default to "." in the -C directory. The -o file's directory
// must exist.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func main() {
	var o options
	flag.StringVar(&o.dir, "C", ".", "directory of the Go module to list")
	flag.StringVar(&o.platforms, "platforms", "", "GOOS/GOARCH pairs, separated by spaces or commas (default: the host's)")
	flag.StringVar(&o.tags, "tags", "", "build tags, comma-separated")
	flag.StringVar(&o.cgo, "cgo", "", "CGO_ENABLED: 0, 1, or the GOOS or GOOS/GOARCH values that build with cgo, comma-separated (default: the environment's, else 0)")
	flag.StringVar(&o.exclude, "exclude", "", "paths of modules that are part of the program itself, comma-separated")
	flag.StringVar(&o.name, "name", "", "name of the program, for the heading")
	flag.StringVar(&o.out, "o", "", "output file (default: standard output)")
	flag.Parse()
	o.packages = flag.Args()
	if err := run(context.Background(), o); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

type options struct {
	dir, platforms, tags, cgo, exclude, name, out string
	packages                                      []string
}

func run(ctx context.Context, o options) error {
	if len(o.packages) == 0 {
		o.packages = []string{"."}
	}
	if o.cgo == "" {
		o.cgo = os.Getenv("CGO_ENABLED")
	}
	if o.cgo == "" {
		o.cgo = "0"
	}
	platforms := split(o.platforms)
	if len(platforms) == 0 {
		host, err := goEnv(ctx, o.dir, "GOOS", "GOARCH")
		if err != nil {
			return err
		}
		platforms = []string{host[0] + "/" + host[1]}
	}
	mods, own, err := collect(ctx, o, platforms)
	if err != nil {
		return err
	}
	list, err := withLicenses(mods)
	if err != nil {
		return err
	}
	inner, err := innerLicenses(own, subject(o.name))
	if err != nil {
		return err
	}
	goroot, err := goEnv(ctx, o.dir, "GOROOT")
	if err != nil {
		return err
	}
	goLicense, err := os.ReadFile(filepath.Join(goroot[0], "LICENSE"))
	if err != nil {
		return fmt.Errorf("the license of Go: %w", err)
	}
	var b bytes.Buffer
	writeNotices(&b, o.name, normalize(goLicense), list, inner)
	if o.out == "" {
		_, err = os.Stdout.Write(b.Bytes())
		return err
	}
	f, err := os.Create(o.out)
	if err != nil {
		return err
	}
	if _, err := f.Write(b.Bytes()); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// split splits a list given with spaces, commas, tabs or new lines.
func split(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' || r == '\t' })
}

// collect lists the packages of every platform and returns the modules
// they come from, by path, with the directories of the packages used: the
// third-party modules, and the program's own.
func collect(ctx context.Context, o options, platforms []string) (mods, own map[string]*module, err error) {
	excluded := map[string]bool{}
	for _, m := range split(o.exclude) {
		excluded[m] = true
	}
	mods, own = map[string]*module{}, map[string]*module{}
	for _, p := range platforms {
		goos, goarch, ok := strings.Cut(p, "/")
		if !ok || goos == "" || goarch == "" {
			return nil, nil, fmt.Errorf("platform %q is not GOOS/GOARCH", p)
		}
		env := []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=" + cgoFor(o.cgo, goos, goarch)}
		pkgs, err := listDeps(ctx, o.dir, env, o.tags, o.packages)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", p, err)
		}
		for _, pk := range pkgs {
			switch m := pk.Module; {
			case pk.Standard || m == nil:
			case m.Main || excluded[m.Path]:
				add(own, m, pk.Dir)
			default:
				add(mods, m, pk.Dir)
			}
		}
	}
	return mods, own, nil
}

// add records that a package in dir of module m is used.
func add(mods map[string]*module, m *module, dir string) {
	e := mods[m.Path]
	if e == nil {
		e = &module{Path: m.Path, Version: m.Version, Dir: m.Dir, Replace: m.Replace, pkgDirs: map[string]bool{}}
		if e.Dir == "" && m.Replace != nil {
			e.Dir = m.Replace.Dir
		}
		mods[m.Path] = e
	}
	if dir != "" {
		e.pkgDirs[dir] = true
	}
}

// withLicenses reads the license files of the modules and returns them
// sorted by path; a module without any is an error.
func withLicenses(mods map[string]*module) ([]*module, error) {
	list := make([]*module, 0, len(mods))
	var missing []string
	for _, m := range mods {
		files, err := licenseFiles(m.Dir, m.pkgDirs)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Path, err)
		}
		if !hasLicense(files) {
			missing = append(missing, m.heading())
			continue
		}
		m.files = files
		list = append(list, m)
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("no license file in:\n  %s", strings.Join(missing, "\n  "))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	return list, nil
}

// innerLicenses returns, for the program's own modules, the directories
// below a module's root that have license or notice files in them and that
// a package used is in or under, each as an entry of its own named by its
// import path, sorted by it. The files of a module's root are the program's
// own terms and are left out.
func innerLicenses(own map[string]*module, program string) ([]*module, error) {
	var list []*module
	for _, m := range own {
		dirs, err := innerDirs(m, program)
		if err != nil {
			return nil, err
		}
		list = append(list, dirs...)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	return list, nil
}

// innerDirs returns the entries of innerLicenses for one module.
func innerDirs(m *module, program string) ([]*module, error) {
	if m.Dir == "" {
		return nil, fmt.Errorf("%s: the module has no directory", m.Path)
	}
	root := filepath.Clean(m.Dir)
	var list []*module
	for _, d := range searchDirs(root, m.pkgDirs) {
		if d == root {
			continue
		}
		files, err := readLicenses(d, d, false)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			continue
		}
		rel, err := filepath.Rel(root, d)
		if err != nil {
			return nil, err
		}
		list = append(list, &module{Path: m.Path + "/" + filepath.ToSlash(rel), inside: program, files: files})
	}
	return list, nil
}

// subject is how the text names the program.
func subject(name string) string {
	if name == "" {
		return "this program"
	}
	return name
}

// cgoFor is CGO_ENABLED for a platform: the -cgo value when it is 0 or 1,
// else 1 for the GOOS or GOOS/GOARCH values it lists and 0 for the rest.
func cgoFor(spec, goos, goarch string) string {
	if spec == "0" || spec == "1" {
		return spec
	}
	for _, p := range split(spec) {
		if p == goos || p == goos+"/"+goarch {
			return "1"
		}
	}
	return "0"
}

// module is a module as `go list -json` describes it, and what is kept of it.
type module struct {
	Path    string
	Version string
	Replace *module
	Dir     string
	Main    bool

	pkgDirs map[string]bool
	files   []licenseFile
	inside  string // for a directory of the program's own source: the program
}

// heading names the module as go.mod requires it, and what it is built from
// when go.mod replaces it.
func (m *module) heading() string {
	if m.inside != "" {
		return m.Path + ", in the source of " + m.inside
	}
	s := m.Path
	if m.Version != "" {
		s += " " + m.Version
	}
	if r := m.Replace; r != nil {
		if r.Version == "" {
			return s + ", built from the local directory " + r.Path
		}
		return s + ", replaced by " + r.Path + " " + r.Version
	}
	return s
}

// source is where the source of the module can be downloaded, or "" when it
// is built from a local directory, which is part of the program's own source.
func (m *module) source() string {
	p, v := m.Path, m.Version
	if r := m.Replace; r != nil {
		p, v = r.Path, r.Version
	}
	if v == "" {
		return ""
	}
	return "https://proxy.golang.org/" + escapePath(p) + "/@v/" + escapePath(v) + ".zip"
}

// escapePath spells a module path or version as the module proxy protocol
// does: an upper-case letter becomes "!" and the lower-case letter.
func escapePath(s string) string {
	var b strings.Builder
	for _, r := range s {
		if 'A' <= r && r <= 'Z' {
			b.WriteByte('!')
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

type pkg struct {
	Dir      string
	Standard bool
	Module   *module
}

func listDeps(ctx context.Context, dir string, env []string, tags string, patterns []string) ([]pkg, error) {
	args := []string{"list", "-deps", "-json=Dir,Standard,Module"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, patterns...)
	out, err := goCmd(ctx, dir, env, args...)
	if err != nil {
		return nil, err
	}
	var pkgs []pkg
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		pkgs = append(pkgs, p)
	}
}

func goEnv(ctx context.Context, dir string, vars ...string) ([]string, error) {
	out, err := goCmd(ctx, dir, nil, append([]string{"env"}, vars...)...)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if len(lines) != len(vars) {
		return nil, fmt.Errorf("go env %s: unexpected output %q", strings.Join(vars, " "), out)
	}
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines, nil
}

func goCmd(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	// G204: the command is always go, with the flags and packages of whoever runs this tool.
	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, stderr.Bytes())
	}
	return out, nil
}

// licenseName matches the names of license and notice files: LICENSE,
// LICENSE.md, LICENSE-MIT, MIT-LICENSE, COPYING.LESSER, COPYRIGHT, NOTICE
// and the like. AUTHORS, CONTRIBUTORS and PATENTS are not terms a copy has
// to carry, so they are left out.
var licenseName = regexp.MustCompile(`(?i)^(?:(?:un)?licen[cs]e|copying|copyright|notice)(?:[-_. ].*)?$|^[a-z0-9]+[-_]licen[cs]e(?:\.[a-z0-9]+)?$`)

// codeExt are extensions of files that are named like license files but hold
// code or data (license.go, licenses.json), not the terms.
var codeExt = map[string]bool{
	".go": true, ".s": true, ".c": true, ".h": true, ".cc": true, ".cpp": true, ".hpp": true,
	".m": true, ".mm": true, ".py": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true,
	".tsx": true, ".jsx": true, ".json": true, ".yaml": true, ".yml": true, ".toml": true,
	".xml": true, ".html": true, ".htm": true, ".css": true, ".sh": true, ".bash": true,
	".ps1": true, ".bat": true, ".proto": true, ".rs": true, ".java": true, ".kt": true,
	".tmpl": true, ".tpl": true, ".png": true, ".jpg": true, ".svg": true, ".gz": true,
	".zip": true, ".bin": true, ".exe": true, ".dll": true, ".so": true, ".a": true, ".o": true,
}

// licenseDir matches a directory that holds license texts, one file each.
var licenseDir = regexp.MustCompile(`(?i)^licen[cs]es?$`)

func isLicenseFile(name string) bool {
	return licenseName.MatchString(name) && !codeExt[strings.ToLower(filepath.Ext(name))]
}

// noticeName matches NOTICE files. Apache-2.0 asks for them to go with every
// copy, but they credit authors and do not grant the terms, so they alone
// are not a module's license.
var noticeName = regexp.MustCompile(`(?i)^notice(?:[-_. ].*)?$`)

// hasLicense reports whether files hold a license, not only notices.
func hasLicense(files []licenseFile) bool {
	for _, f := range files {
		if !noticeName.MatchString(path.Base(f.rel)) {
			return true
		}
	}
	return false
}

type licenseFile struct {
	rel  string // slash-separated, relative to the module root
	text string
}

// licenseFiles returns the license files that apply to the packages in
// pkgDirs: those in each package directory and in every directory above it,
// up to and including root, and the files of a licenses directory there.
// The module's own files come first, then those of its directories.
func licenseFiles(root string, pkgDirs map[string]bool) ([]licenseFile, error) {
	if root == "" {
		return nil, errors.New("the module has no directory; is it downloaded")
	}
	root = filepath.Clean(root)
	var files []licenseFile
	for _, d := range searchDirs(root, pkgDirs) {
		f, err := readLicenses(root, d, true)
		if err != nil {
			return nil, err
		}
		files = append(files, f...)
	}
	sort.Slice(files, func(i, j int) bool {
		di, dj := strings.Count(files[i].rel, "/"), strings.Count(files[j].rel, "/")
		if di != dj {
			return di < dj
		}
		return files[i].rel < files[j].rel
	})
	return files, nil
}

// searchDirs is root and every directory from root down to a package
// directory under it.
func searchDirs(root string, pkgDirs map[string]bool) []string {
	dirs := map[string]bool{root: true}
	for d := range pkgDirs {
		d = filepath.Clean(d)
		rel, err := filepath.Rel(root, d)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		for ; len(d) > len(root); d = filepath.Dir(d) {
			dirs[d] = true
		}
	}
	list := make([]string, 0, len(dirs))
	for d := range dirs {
		list = append(list, d)
	}
	sort.Strings(list)
	return list
}

// licensePaths lists the license files in dir and, with licensesDir, in a
// licenses directory in it.
func licensePaths(dir string, licensesDir bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		switch {
		case e.Type().IsRegular() && isLicenseFile(e.Name()):
			paths = append(paths, p)
		case licensesDir && e.IsDir() && licenseDir.MatchString(e.Name()):
			inner, err := os.ReadDir(p)
			if err != nil {
				return nil, err
			}
			for _, f := range inner {
				if f.Type().IsRegular() {
					paths = append(paths, filepath.Join(p, f.Name()))
				}
			}
		}
	}
	return paths, nil
}

// readLicenses reads the license files of dir that licensePaths lists,
// named by their paths relative to root, and leaves out empty ones.
func readLicenses(root, dir string, licensesDir bool) ([]licenseFile, error) {
	paths, err := licensePaths(dir, licensesDir)
	if err != nil {
		return nil, err
	}
	var files []licenseFile
	for _, p := range paths {
		f, err := readLicense(root, p)
		if err != nil {
			return nil, err
		}
		if f.text != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

func readLicense(root, path string) (licenseFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return licenseFile{}, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return licenseFile{}, err
	}
	return licenseFile{rel: filepath.ToSlash(rel), text: normalize(data)}, nil
}

// normalize makes line ends LF and drops blank space at the ends of lines and
// blank lines at the ends of the text, so that the same text is the same
// bytes whichever system it was written on.
func normalize(b []byte) string {
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// group is the modules that come with the same license and notice files:
// the text of a license many modules share is written once.
type group struct {
	mods  []*module
	files []licenseFile
}

func groupModules(mods []*module) []*group {
	var groups []*group
	byKey := map[string]*group{}
	for _, m := range mods {
		var k strings.Builder
		for _, f := range m.files {
			k.WriteString(f.rel)
			k.WriteByte(0)
			k.WriteString(f.text)
			k.WriteByte(0)
		}
		g := byKey[k.String()]
		if g == nil {
			g = &group{files: m.files}
			byKey[k.String()] = g
			groups = append(groups, g)
		}
		g.mods = append(g.mods, m)
	}
	return groups
}

const rule = "================================================================================"

func writeNotices(w io.Writer, name, goLicense string, mods, inner []*module) {
	program := subject(name)
	if name == "" {
		name = "This program"
	}
	fmt.Fprintf(w, "Third-party notices: %s, Go modules\n%s\n\n", name, rule)
	fmt.Fprintf(w, "%s is built with the Go standard library and runtime and with the Go\n", name)
	fmt.Fprint(w, "modules listed below. The license and notice files that come with each\n"+
		"module follow the list; modules that come with the same files share one\n"+
		"copy of them. The source of each module can be downloaded from the\n"+
		"address given with it.\n\n"+
		"Go standard library and runtime\n")
	for _, m := range mods {
		fmt.Fprintln(w, m.heading())
	}
	if len(inner) > 0 {
		fmt.Fprintf(w, "\nThese directories of the source of %s come with license or notice\n"+
			"files of their own, which follow too:\n\n", program)
		for _, m := range inner {
			fmt.Fprintln(w, m.Path)
		}
	}

	fmt.Fprintf(w, "\n\n%s\nGo standard library and runtime\n%s\n\n%s\n", rule, rule, goLicense)
	for _, g := range groupModules(append(append([]*module(nil), mods...), inner...)) {
		fmt.Fprintf(w, "\n\n%s\n", rule)
		for _, m := range g.mods {
			fmt.Fprintln(w, m.heading())
			if s := m.source(); s != "" {
				fmt.Fprintf(w, "    Source: %s\n", s)
			}
		}
		fmt.Fprintln(w, rule)
		for _, f := range g.files {
			if len(g.files) > 1 || !strings.EqualFold(f.rel, "LICENSE") {
				fmt.Fprintf(w, "\n--- %s ---\n", f.rel)
			}
			fmt.Fprintf(w, "\n%s\n", f.text)
		}
	}
}
