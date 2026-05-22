package main

import "fmt"

func formatShortVersion(version, commit string) string {
	return fmt.Sprintf("rproxy version %s, build %s", version, commit)
}

func formatLongVersion(version, commit, buildDate, goVersion, osArch string) string {
	return fmt.Sprintf(
		"rproxy %s\n  Commit:     %s\n  Built:      %s\n  Go version: %s\n  OS/Arch:    %s",
		version, commit, buildDate, goVersion, osArch,
	)
}
