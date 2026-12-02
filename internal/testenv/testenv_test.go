package testenv_test

import (
	"os"
	"testing"

	"github.com/russ-p/paseka/internal/testenv"
)

func TestScrubInheritedRemovesColonyConfigAndKeepsOptIns(t *testing.T) {
	t.Setenv("PASEKA_NATS_URL", "nats://ambient:4222")
	t.Setenv("PASEKA_PROFILE", "opencode-go")
	t.Setenv(testenv.NATSURLVar, "nats://opt-in:4222")

	testenv.ScrubInherited()

	for _, name := range []string{"PASEKA_NATS_URL", "PASEKA_PROFILE"} {
		if value, ok := os.LookupEnv(name); ok {
			t.Fatalf("%s = %q, want it removed from the inherited environment", name, value)
		}
	}
	if got := os.Getenv(testenv.NATSURLVar); got != "nats://opt-in:4222" {
		t.Fatalf("%s = %q, want the explicit opt-in preserved", testenv.NATSURLVar, got)
	}
}

func TestNATSURLRequiresAnOptIn(t *testing.T) {
	t.Setenv(testenv.NATSURLVar, "  nats://opt-in:4222  ")
	url, ok := testenv.NATSURL()
	if !ok || url != "nats://opt-in:4222" {
		t.Fatalf("NATSURL() = %q, %v; want trimmed opt-in URL", url, ok)
	}

	t.Setenv(testenv.NATSURLVar, "")
	if _, ok := testenv.NATSURL(); ok {
		t.Fatal("NATSURL() opted in without PASEKA_TEST_NATS_URL set")
	}
}
