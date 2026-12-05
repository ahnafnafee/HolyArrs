package main

import (
	"log"
	"os"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
)

// applyArrNames reads HOLYARRS__SERVER__PORT and the other names in the old
// apps' shape, and stops the start when they clash with HolyArrs' own names.
func applyArrNames() {
	notes, err := startup.ApplyArrNames(os.Environ(), os.Getenv, os.Setenv)
	for _, n := range notes {
		log.Printf("holyarrs: %s", n)
	}
	if err != nil {
		log.Printf("holyarrs: %v", err)
		os.Exit(1)
	}
}
