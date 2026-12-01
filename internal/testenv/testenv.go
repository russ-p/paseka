// Package testenv keeps test processes independent of the Paseka environment
// inherited from the colony runtime.
//
// The Queen Shell launches every bee with the run's environment, including any
// PASEKA_* configuration (PASEKA_NATS_URL above all). A `go test` process
// started from inside that environment would otherwise resolve the real bus
// instead of the unconfigured path a unit test intends to exercise. Each test
// package calls ScrubInherited from its TestMain before any test runs, and a
// test that needs real infrastructure opts in explicitly with t.Setenv and a
// PASEKA_TEST_* variable.
package testenv

import (
	"os"
	"strings"
)

// optInPrefix marks variables that survive scrubbing. Integration tests use a
// dedicated PASEKA_TEST_* value to ask for a real bus or service; the ambient
// production names never opt in by accident.
const optInPrefix = "PASEKA_TEST_"

// NATSURLVar is the opt-in variable naming a real NATS server for tests that
// assert against the broker. It is deliberately separate from the production
// PASEKA_NATS_URL so a runtime environment cannot make a test publish to the
// shared bus.
const NATSURLVar = "PASEKA_TEST_NATS_URL"

// ScrubInherited removes every PASEKA_* variable inherited from the process
// environment, preserving the PASEKA_TEST_* opt-ins. Tests that need a
// configuration value set it themselves with t.Setenv after this runs.
func ScrubInherited() {
	for _, entry := range os.Environ() {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || !strings.HasPrefix(name, "PASEKA_") || strings.HasPrefix(name, optInPrefix) {
			continue
		}
		os.Unsetenv(name)
	}
}

// NATSURL returns the explicitly opted-in integration bus URL. A test that
// needs a real broker must skip when opted is false rather than fall back to a
// default address, so an ambient NATS server is never used by accident.
func NATSURL() (url string, opted bool) {
	url = strings.TrimSpace(os.Getenv(NATSURLVar))
	return url, url != ""
}
