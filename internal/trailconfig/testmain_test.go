package trailconfig

import (
	"os"
	"testing"

	"github.com/russ-p/paseka/internal/testenv"
)

// TestMain clears PASEKA_* configuration inherited from the colony runtime so
// this package's tests exercise their own explicit configuration.
func TestMain(m *testing.M) {
	testenv.ScrubInherited()
	os.Exit(m.Run())
}
