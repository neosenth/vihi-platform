// Command vihi-supervisor is the PID-1 process manager for the packed
// "vihi-app" Cloud Run container.
//
// Modes (MODE env var):
//
//	serve   (default) start every process in the pack, prefix their output,
//	                  forward SIGTERM, and exit non-zero as soon as ANY child
//	                  dies so Cloud Run recycles the instance.
//	migrate           run every service's migrations sequentially against the
//	                  configured Postgres (Neon) and exit 0/1. Used by the
//	                  `vihi-migrate` Cloud Run Job before each deploy.
//
// It deliberately has ZERO external dependencies (stdlib only) so the build
// stage is a two-second `go build` with no module downloads.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	mode := strings.TrimSpace(envOr("MODE", "serve"))
	switch mode {
	case "serve":
		os.Exit(runServe())
	case "migrate":
		os.Exit(runMigrate())
	case "list":
		// Debug helper: print the resolved process table and exit.
		for _, p := range Processes() {
			fmt.Printf("%-22s stage=%-5s dir=%-24s cmd=%v\n", p.Name, p.Stage, p.Dir, p.Cmd)
		}
		return
	default:
		fmt.Fprintf(os.Stderr, "supervisor: unknown MODE=%q (want serve|migrate|list)\n", mode)
		os.Exit(2)
	}
}

func envOr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
