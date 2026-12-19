package main

import (
	"errors"
	"log"
	"os"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
)

func main() {
	plugins.RunSandboxHelper()
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		os.Exit(healthcheckCmd())
	}
	if len(os.Args) > 1 && (os.Args[1] == "help" || os.Args[1] == "--help" || os.Args[1] == "-h") {
		printHelp(os.Stdout)
		return
	}
	// FILE__, UMASK and PUID/PGID come first, for the server and for every
	// command that opens the database, so a root docker exec never leaves
	// root-owned files. Started as root on Linux this restarts as PUID:PGID.
	if err := startup.StartRunAs(configDirArg(os.Args[1:])); err != nil {
		log.Printf("holyarrs: %v", err)
		os.Exit(1)
	}
	// After FILE__ so FILE__HOLYARRS__AUTH__APIKEY works too.
	applyArrNames()
	if code, ok := subcommand(os.Args[1:]); ok {
		os.Exit(code)
	}
	c, err := parseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		os.Exit(2)
	}
	launchUpdate(c)
	var ex errAppExit
	if err := run(c); errors.Is(err, errRestart) {
		log.Printf("holyarrs: stopping so the restore is put in place on the next start")
		os.Exit(exitRestart)
	} else if errors.Is(err, errSwitch) {
		switchVersion()
	} else if errors.As(err, &ex) {
		log.Printf("holyarrs: stopped as asked for from the controls (exit %d)", ex.code)
		os.Exit(ex.code)
	} else if err != nil {
		log.Fatalf("holyarrs: %v", err)
	}
}
