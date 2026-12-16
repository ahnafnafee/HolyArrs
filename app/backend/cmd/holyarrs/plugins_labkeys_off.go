//go:build !labkeys

package main

import "net/http"

// labPluginKeys is empty in normal and release builds: only the pinned
// keys are trusted, whatever the environment says.
func labPluginKeys() []string { return nil }

// labTransport is nil (the default transport) in normal and release builds.
func labTransport() http.RoundTripper { return nil }
