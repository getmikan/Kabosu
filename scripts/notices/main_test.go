package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsLicenseFile(t *testing.T) {
	for _, n := range []string{"LICENSE", "license", "LICENSE.md", "LICENSE.txt", "LICENSE-MIT", "LICENSE_APACHE",
		"LICENSE.gpl", "LICENSE-RESTLS", "LICENSE-BSD", "LICENSE_LUCENE", "LICENCE", "COPYING", "COPYING.LESSER",
		"COPYRIGHT", "NOTICE", "NOTICE.txt", "UNLICENSE", "MIT-LICENSE", "mit-license.txt", "APACHE_LICENSE"} {
		if !isLicenseFile(n) {
			t.Errorf("%s is not taken as a license file", n)
		}
	}
	for _, n := range []string{"license.go", "license_test.go", "licenses.json", "README.md", "AUTHORS",
		"CONTRIBUTORS", "PATENTS", "LICENSE.html", "copyright.go", "notices.go", "licensing.md", "Makefile"} {
		if isLicenseFile(n) {
			t.Errorf("%s is taken as a license file", n)
		}
	}
}

func TestEscapePath(t *testing.T) {
	m := &module{Path: "github.com/Nemu-x/desync", Version: "v0.2.1"}
	if got, want := m.source(), "https://proxy.golang.org/github.com/!nemu-x/desync/@v/v0.2.1.zip"; got != want {
		t.Errorf("source = %s, want %s", got, want)
	}
	m.Replace = &module{Path: "github.com/getmikan/Desync", Version: "v0.3.0"}
	if got, want := m.source(), "https://proxy.golang.org/github.com/getmikan/!desync/@v/v0.3.0.zip"; got != want {
		t.Errorf("source = %s, want %s", got, want)
	}
	if got, want := m.heading(), "github.com/Nemu-x/desync v0.2.1, replaced by github.com/getmikan/Desync v0.3.0"; got != want {
		t.Errorf("heading = %s, want %s", got, want)
	}
	m.Replace = &module{Path: "./desync"}
	if m.source() != "" {
		t.Errorf("a local directory has a download address: %s", m.source())
	}
}

func TestCgoFor(t *testing.T) {
	for _, c := range []struct{ spec, goos, goarch, want string }{
		{"0", "android", "arm64", "0"},
		{"1", "linux", "amd64", "1"},
		{"android", "android", "386", "1"},
		{"android", "linux", "386", "0"},
		{"darwin,linux/arm64", "linux", "arm64", "1"},
		{"darwin,linux/arm64", "linux", "amd64", "0"},
	} {
		if got := cgoFor(c.spec, c.goos, c.goarch); got != c.want {
			t.Errorf("cgoFor(%q, %s/%s) = %s, want %s", c.spec, c.goos, c.goarch, got, c.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	if got, want := normalize([]byte("\r\nCopyright  \r\n\r\nterms\t\r\n\r\n")), "Copyright\n\nterms"; got != want {
		t.Errorf("normalize = %q, want %q", got, want)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// program writes a main module that uses example.com/dep (a local
// directory with a package under a license of its own) and example.com/own
// (excluded as part of the program), and returns its directory. Both of the
// program's own modules have a directory with code under a license of its
// own.
func program(t *testing.T, depLicense string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), `module example.com/prog

go 1.21

require (
	example.com/dep v0.0.0
	example.com/own v0.0.0
)

replace example.com/dep => ./dep

replace example.com/own => ./own
`)
	write(t, filepath.Join(dir, "main.go"), `package main

import (
	_ "example.com/dep/sub"
	_ "example.com/own"
	_ "example.com/prog/internal/copied"
)

func main() {}
`)
	write(t, filepath.Join(dir, "dep", "go.mod"), "module example.com/dep\n\ngo 1.21\n")
	write(t, filepath.Join(dir, "dep", "dep.go"), "package dep\n")
	write(t, filepath.Join(dir, "dep", "sub", "sub.go"), "package sub\n\nimport _ \"example.com/dep\"\n")
	write(t, filepath.Join(dir, "dep", "sub", "LICENSE-BSD"), "Copyright sub\r\n")
	write(t, filepath.Join(dir, "dep", "other", "LICENSE"), "not used by the program\n")
	write(t, filepath.Join(dir, "dep", "licenses", "extra.txt"), "Extra terms of dep\n")
	write(t, filepath.Join(dir, "dep", "license.go"), "package dep\n")
	if depLicense != "" {
		write(t, filepath.Join(dir, "dep", "LICENSE"), depLicense)
	}
	write(t, filepath.Join(dir, "own", "go.mod"), "module example.com/own\n\ngo 1.21\n")
	write(t, filepath.Join(dir, "own", "own.go"), "package own\n\nimport _ \"example.com/own/sub\"\n")
	write(t, filepath.Join(dir, "own", "LICENSE"), "the program's own license\n")
	write(t, filepath.Join(dir, "own", "sub", "sub.go"), "package sub\n")
	write(t, filepath.Join(dir, "own", "sub", "NOTICE"), "Notice of sub\n")
	write(t, filepath.Join(dir, "LICENSE"), "the program's own license\n")
	write(t, filepath.Join(dir, "internal", "copied", "copied.go"), "package copied\n")
	write(t, filepath.Join(dir, "internal", "copied", "LICENSE.md"), "Copyright copied\n")
	write(t, filepath.Join(dir, "internal", "copied", "licenses", "asset.txt"), "terms the program handles itself\n")
	write(t, filepath.Join(dir, "internal", "unused", "unused.go"), "package unused\n")
	write(t, filepath.Join(dir, "internal", "unused", "LICENSE"), "not used by the program\n")
	return dir
}

func TestRun(t *testing.T) {
	dir := program(t, "Copyright dep\n\nPermission granted.\n")
	out := filepath.Join(t.TempDir(), "THIRD-PARTY-NOTICES.txt")
	err := run(context.Background(), options{dir: dir, platforms: "linux/amd64, windows/arm64", exclude: "example.com/own", name: "Prog", out: out})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		"Third-party notices: Prog, Go modules\n",
		"Prog is built with the Go standard library",
		"\nGo standard library and runtime\n",
		"\nexample.com/dep v0.0.0, built from the local directory ./dep\n",
		"Redistribution and use in source and binary forms", // the Go license
		"\n--- LICENSE ---\n\nCopyright dep\n\nPermission granted.\n",
		"\n--- sub/LICENSE-BSD ---\n\nCopyright sub\n",
		"\n--- licenses/extra.txt ---\n\nExtra terms of dep\n",
		"\nThese directories of the source of Prog come with license or notice\nfiles of their own, which follow too:\n\n" +
			"example.com/own/sub\nexample.com/prog/internal/copied\n",
		"\nexample.com/own/sub, in the source of Prog\n" + rule + "\n\n--- NOTICE ---\n\nNotice of sub\n",
		"\nexample.com/prog/internal/copied, in the source of Prog\n" + rule + "\n\n--- LICENSE.md ---\n\nCopyright copied\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the notices lack %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"example.com/own v", "example.com/prog v", "the program's own license", "terms the program handles itself", "not used by the program", "package dep", "Source: ", "\r"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("the notices have %q:\n%s", unwanted, got)
		}
	}
}

func TestRunWithoutLicense(t *testing.T) {
	dir := program(t, "")
	// sub/LICENSE-BSD covers the package that is used and licenses/ the
	// whole module; without them, no directory on the way to a package used
	// has a license, so the module has none.
	if err := os.Remove(filepath.Join(dir, "dep", "sub", "LICENSE-BSD")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "dep", "licenses")); err != nil {
		t.Fatal(err)
	}
	// A NOTICE is not a license: the module still has none.
	write(t, filepath.Join(dir, "dep", "NOTICE"), "dep includes code by Someone\n")
	err := run(context.Background(), options{dir: dir, exclude: "example.com/own", out: filepath.Join(t.TempDir(), "n.txt")})
	if err == nil || !strings.Contains(err.Error(), "no license file in:\n  example.com/dep v0.0.0") {
		t.Fatalf("err = %v, want a module without a license file", err)
	}
}
