package main

import (
	"os"
	"path/filepath"
	"strings"
)

// macAppBundle is the fixed name of the macOS app bundle shipped next to the
// launcher. Double-clicking the bundle keeps Finder/Dock behaviour intact.
const macAppBundle = "rproxy.app"

// target is what the launcher starts.
type target struct {
	path   string // absolute path to the desktop binary or .app bundle
	bundle bool   // true when path is a macOS .app bundle (start via `open`)
}

// desktopNames lists the candidate desktop program names for goos/goarch in
// preference order. The first entry is the fixed name used inside release
// archives; the platform-suffixed entries keep the launcher useful for local
// `make` builds and older distributions, matching the running architecture
// first.
func desktopNames(goos, goarch string) []string {
	ext := ""
	if goos == "windows" {
		ext = ".exe"
	}
	other := "arm64"
	if goarch == "arm64" {
		other = "amd64"
	}
	names := []string{"rproxy-desktop" + ext}
	if goarch != "" {
		names = append(names, "rproxy-desktop-"+goos+"-"+goarch+ext)
	}
	return append(names, "rproxy-desktop-"+goos+"-"+other+ext, "rproxy-app"+ext)
}

// expectedTarget names the program users should keep next to the launcher in
// error messages: the .app bundle on macOS, the fixed desktop binary elsewhere.
func expectedTarget(goos string) string {
	if goos == "darwin" {
		return macAppBundle
	}
	if goos == "windows" {
		return "rproxy-desktop.exe"
	}
	return "rproxy-desktop"
}

// pickTarget resolves the desktop program living next to the launcher.
func pickTarget(dir, self, goos, goarch string) (target, bool) {
	if goos == "darwin" {
		p := filepath.Join(dir, macAppBundle)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return target{path: p, bundle: true}, true
		}
	}
	if p, ok := findDesktopBinary(dir, self, goos, goarch); ok {
		return target{path: p}, true
	}
	return target{}, false
}

// findDesktopBinary looks for the desktop program in dir. It first tries the
// well-known names, then falls back to any rproxy-desktop* file so renamed or
// custom builds remain launchable.
func findDesktopBinary(dir, self, goos, goarch string) (string, bool) {
	for _, name := range desktopNames(goos, goarch) {
		p := filepath.Join(dir, name)
		st, err := os.Stat(p)
		if err != nil || st.IsDir() || samePath(p, self, goos) {
			continue
		}
		return p, true
	}

	matches, err := filepath.Glob(filepath.Join(dir, "rproxy-desktop*"))
	if err != nil {
		return "", false
	}
	for _, m := range matches {
		st, err := os.Stat(m)
		if err != nil || st.IsDir() || samePath(m, self, goos) {
			continue
		}
		return m, true
	}
	return "", false
}

// samePath reports whether a and b point at the same path. Windows paths are
// compared case-insensitively.
func samePath(a, b, goos string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if goos == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
