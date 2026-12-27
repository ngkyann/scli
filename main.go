package main

import (
	_ "embed"
	"os"
	"strings"

	"scli/internal/cli"
)

//go:embed Version
var embeddedVersion string

// appVersion defaults to the embedded Version file and can be overridden at
// build time via -ldflags "-X main.appVersion=...".
var appVersion string
var appRepository = "https://github.com/ngkyann/scli"

func init() {
	if strings.TrimSpace(appVersion) == "" {
		appVersion = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(embeddedVersion), "v"), "V")
	}
}

func main() {
	os.Exit(cli.Run(os.Args[1:], appVersion, appRepository))
}
