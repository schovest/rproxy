package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version information",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println(formatLongVersion(
			version, commit, buildDate,
			runtime.Version(),
			runtime.GOOS+"/"+runtime.GOARCH,
		))
	},
}

func formatShortVersion(version, commit string) string {
	return fmt.Sprintf("rproxy version %s, build %s", version, commit)
}

func formatLongVersion(version, commit, buildDate, goVersion, osArch string) string {
	return fmt.Sprintf(
		"rproxy %s\n  Commit:     %s\n  Built:      %s\n  Go version: %s\n  OS/Arch:    %s",
		version, commit, buildDate, goVersion, osArch,
	)
}
