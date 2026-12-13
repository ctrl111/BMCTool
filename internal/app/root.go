package app

import (
	"fmt"

	"github.com/bmctool/bmctool/internal/api"
	"github.com/bmctool/bmctool/internal/config"
	"github.com/bmctool/bmctool/internal/desktop"
)

// Version is injected via ldflags at build time.
var Version = "0.0.0-dev"

// Run dispatches CLI subcommands.
// Default (no args) launches the portable desktop window.
func Run(args []string) error {
	// Skip UAC for trivial read-only commands.
	if !isInfoOnly(args) {
		ensureElevated()
	}
	if len(args) == 0 {
		return runDesktop()
	}
	switch args[0] {
	case "version", "-v", "--version":
		fmt.Println(Version)
		return nil
	case "desktop":
		return runDesktop()
	case "serve":
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		openBrowser := false
		for _, a := range args[1:] {
			if a == "--open" || a == "-o" {
				openBrowser = true
			}
		}
		return api.ListenAndServeOpen(cfg, openBrowser)
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command: %s", args[0])
	}
}

func isInfoOnly(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "version", "-v", "--version", "help", "-h", "--help":
		return true
	default:
		return false
	}
}

func runDesktop() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return desktop.Run(cfg)
}

func printUsage() {
	fmt.Println(`BMCTool — portable offline BMC / OOB toolbox

Usage:
  bmctool                 Start desktop window (default)
  bmctool desktop         Start desktop window
  bmctool serve           Local HTTP UI on 127.0.0.1:8080
  bmctool serve --open    Same, and open system browser
  bmctool version         Print version

Portable build:
  scripts/package-desktop.ps1   -> dist/BMCTool.exe`)
}
