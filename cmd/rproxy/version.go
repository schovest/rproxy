package main

import "fmt"

func formatShortVersion(version, commit string) string {
	return fmt.Sprintf("rproxy version %s, build %s", version, commit)
}
