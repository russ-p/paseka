package console

import (
	"net/http"
	"time"

	"github.com/russ-p/paseka/internal/runs"
)

// handleTraceConditions serves the same read-only condition decision projection
// `paseka inspect conditions --json` prints. It reads the trail's decision store
// from disk, so it works without NATS and without the runtime being alive.
func (a *api) handleTraceConditions(w http.ResponseWriter, r *http.Request, traceID string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	projection, err := runs.BuildConditionDecisions(a.ctx.ColonyRoot, traceID, time.Now().UTC())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, projection)
}
