package console

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/russ-p/paseka/internal/adapters"
	"github.com/russ-p/paseka/internal/bus"
	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/hiveview"
	"github.com/russ-p/paseka/internal/invites"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/runtime"
	"github.com/russ-p/paseka/internal/sessions"
)

type createSessionRequest struct {
	Bee          string `json:"bee"`
	Body         string `json:"body"`
	RawPrompt    string `json:"rawPrompt"`
	TraceID      string `json:"traceId"`
	Intent       string `json:"intent"`
	UseRawPrompt bool   `json:"useRawPrompt"`
}

type api struct {
	ctx      colony.Context
	sessions *sessions.Manager
	runtime  *runtime.Supervisor
	sampler  *cpuSampler
	chrome   *chromeHub
	beeRun   BeeRunFunc
	probe    *adapterProber
	// usage reuses a parsed usage report for a short interval, so the history
	// page does not walk every run directory on every read. It persists
	// nothing; an explicit refresh bypasses it.
	usage *runs.UsageReader
	// skillMutations lets one proposal decision run at a time. A second click
	// while one is in flight is refused as busy rather than queued: the decision
	// log is append-only and a queued refusal could land after the first action
	// changed the state under it.
	skillMutations skillMutationGate
}

// skillMutationGate is a try-lock, not a queue. The caller that loses the race
// is told the console is busy and can try again itself.
type skillMutationGate struct {
	mu sync.Mutex
}

// tryBegin takes the gate when it is free. A second decision in flight returns
// false immediately, without waiting for the first to finish.
func (g *skillMutationGate) tryBegin() bool {
	return g.mu.TryLock()
}

func (g *skillMutationGate) end() {
	g.mu.Unlock()
}

func (a *api) handleRuntime(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		view, err := hiveview.GetRuntime(a.ctx, a.runtime)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, view)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *api) handleAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, err := hiveview.GetAgents(a.ctx, a.sessions)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleRuntimeStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, err := StartRuntime(a.ctx, a.runtime)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleRuntimeStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, err := StopRuntime(a.ctx, a.runtime)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleBees(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	scope, err := ParseBeeScope(r.URL.Query().Get("scope"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	bees, err := ListBees(a.ctx, scope)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, bees)
}

func (a *api) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, err := GetConfig(a.ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleColonyTopology(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	topo, err := colony.BuildEffectiveTopology(a.ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, topo)
}

func (a *api) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, err := GetDashboard(a.ctx, a.runtime, a.sessions)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleReviewQueue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, err := ListReviewQueue(a.ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleCues(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	list, err := ListCues(a.ctx.ColonyRoot)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, list)
}

func (a *api) handleCueByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/cues/")
	path = strings.Trim(path, "/")
	if path == "" {
		http.NotFound(w, r)
		return
	}

	parts := strings.Split(path, "/")
	cueID := parts[0]
	if cueID == "" {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 2 && parts[1] == "run" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.runCue(w, r, cueID)
		return
	}
	http.NotFound(w, r)
}

func (a *api) runCue(w http.ResponseWriter, r *http.Request, cueID string) {
	var req RunCueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	res, err := RunCue(r.Context(), a.ctx, cueID, req)
	if err != nil {
		writeCueError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, res)
}

func (a *api) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		view, err := hiveview.ListTaskBoard(a.ctx)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, view)
	case http.MethodPost:
		a.createTask(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *api) createTask(w http.ResponseWriter, r *http.Request) {
	var req CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Title == "" && strings.TrimSpace(req.Body) == "" {
		http.Error(w, "title or body is required", http.StatusBadRequest)
		return
	}

	res, err := CreateTask(r.Context(), a.ctx, req)
	if err != nil {
		writeTaskError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, res)
}

func (a *api) handleTraces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query, err := hiveview.ParseTracePageQuery(r.URL.Query())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	list, err := hiveview.ListTracesPage(a.ctx, query)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, list)
}

func (a *api) handleTraceByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/traces/")
	path = strings.Trim(path, "/")
	if path == "" {
		http.NotFound(w, r)
		return
	}

	parts := strings.Split(path, "/")
	traceID := parts[0]
	suffix := ""
	if len(parts) > 1 {
		suffix = parts[1]
	}

	if suffix == "events" {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.handleTraceEvents(w, r, traceID)
		return
	}
	if suffix == "conditions" {
		a.handleTraceConditions(w, r, traceID)
		return
	}
	if suffix == "merge-diff" {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		view, err := GetMergeDiff(r.Context(), a.ctx, traceID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, view)
		return
	}
	if suffix == "artifacts" {
		if len(parts) > 2 {
			if parts[2] == "download" && len(parts) == 3 {
				a.handleTraceArtifactDownload(w, r, traceID)
				return
			}
			http.NotFound(w, r)
			return
		}
		a.handleTraceArtifacts(w, r, traceID)
		return
	}
	if suffix == "proposal-patches" {
		a.handleTraceProposalPatches(w, r, traceID)
		return
	}
	if suffix == "export" {
		a.handleTraceExport(w, r, traceID)
		return
	}
	if suffix == "config" {
		action := "read"
		if len(parts) == 3 {
			action = parts[2]
		}
		if len(parts) > 3 {
			http.NotFound(w, r)
			return
		}
		a.handleTrailConfig(w, r, traceID, action)
		return
	}
	if suffix == "forks" && len(parts) == 2 {
		a.handleTrailForks(w, r, traceID)
		return
	}
	if suffix == "fork-requests" && len(parts) == 2 {
		a.handleTrailForkRequests(w, r, traceID)
		return
	}
	if len(parts) >= 3 && parts[1] == "energy" && parts[2] == "add" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.handleTraceEnergyAdd(w, r, traceID)
		return
	}
	if suffix == "tasks" || (len(parts) > 1 && parts[1] == "tasks") {
		a.handleTraceTasks(w, r, traceID, parts[1:])
		return
	}
	if suffix != "" {
		http.NotFound(w, r)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, ok, err := hiveview.GetTrace(a.ctx, traceID)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleTraceEnergyAdd(w http.ResponseWriter, r *http.Request, traceID string) {
	var req EnergyAddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	res, err := AddTraceEnergy(r.Context(), a.ctx, traceID, req.Amount)
	if err != nil {
		writeEnergyError(w, err)
		return
	}
	writeJSON(w, res)
}

func (a *api) handleTraceEvents(w http.ResponseWriter, r *http.Request, traceID string) {
	filter := hiveview.ParseEventFilter(r.URL.Query())
	filter.TraceID = traceID
	page, err := hiveview.ListEventFeed(a.ctx, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, page)
}

func (a *api) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	filter := hiveview.ParseEventFilter(r.URL.Query())
	page, err := hiveview.ListEventFeed(a.ctx, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, page)
}

func (a *api) handleRuns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	list, err := hiveview.ListRuns(a.ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, list)
}

func (a *api) handleRunByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/runs/")
	path = strings.Trim(path, "/")
	if path == "" {
		http.NotFound(w, r)
		return
	}

	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	traceID := parts[0]
	agentID := parts[1]
	suffix := ""
	if len(parts) > 2 {
		suffix = parts[2]
	}

	if suffix == "events" {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.handleRunEvents(w, r, traceID, agentID)
		return
	}
	if suffix != "" {
		http.NotFound(w, r)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, ok, err := hiveview.GetRun(a.ctx, traceID, agentID)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleRunEvents(w http.ResponseWriter, r *http.Request, traceID, agentID string) {
	view, ok, err := hiveview.GetRun(a.ctx, traceID, agentID)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}

	after := 0
	if raw := r.URL.Query().Get("after"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			http.Error(w, "invalid after cursor", http.StatusBadRequest)
			return
		}
		after = n
	}

	d := runs.Dir{
		ColonyRoot: a.ctx.ColonyRoot,
		TraceID:    view.TraceID,
		AgentID:    view.AgentID,
	}
	entries, next, err := d.ReadEventsAfter(after)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, EventsPage{Entries: entries, NextCursor: next})
}

func (a *api) handleSessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := ListSessions(a.ctx, a.sessions)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, list)
	case http.MethodPost:
		a.createSession(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *api) createSession(w http.ResponseWriter, r *http.Request) {
	var req createSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Bee == "" {
		http.Error(w, "bee is required", http.StatusBadRequest)
		return
	}

	runReq := sessions.RunRequest{
		StartDir: a.ctx.ColonyRoot,
		Bee:      req.Bee,
		TraceID:  req.TraceID,
		Intent:   req.Intent,
	}
	if req.UseRawPrompt {
		runReq.InlinePrompt = req.RawPrompt
	} else {
		runReq.Task = req.Body
	}
	if runReq.Task == "" && runReq.InlinePrompt == "" {
		http.Error(w, "body or raw prompt is required", http.StatusBadRequest)
		return
	}

	res, err := a.sessions.StartDetached(r.Context(), runReq)
	if err != nil {
		writeError(w, err)
		return
	}
	view, ok, err := GetSession(a.ctx, a.sessions, res.SessionID)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		view = SessionView{
			SessionID: res.SessionID,
			TraceID:   res.TraceID,
			AgentID:   res.AgentID,
			Bee:       req.Bee,
			Workspace: res.Workspace,
			RunDir:    res.RunDir,
			State:     string(res.State),
			Active:    true,
		}
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, view)
}

func (a *api) handleInvites(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	status := r.URL.Query().Get("status")
	list, err := hiveview.ListInvites(a.ctx, protocol.InviteStatus(status))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, list)
}

func (a *api) handleInviteByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/invites/")
	path = strings.Trim(path, "/")
	if path == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(path, "/")
	inviteID := parts[0]
	if inviteID == "" {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 1 {
		http.NotFound(w, r)
		return
	}
	action := parts[1]
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	switch action {
	case "accept":
		a.acceptInvite(w, r, inviteID)
	case "reject":
		a.rejectInvite(w, r, inviteID)
	default:
		http.NotFound(w, r)
	}
}

func (a *api) acceptInvite(w http.ResponseWriter, r *http.Request, inviteID string) {
	client, err := bus.ConnectColony(a.ctx, false)
	if err != nil {
		writeError(w, err)
		return
	}
	if client == nil {
		http.Error(w, "nats url not configured", http.StatusServiceUnavailable)
		return
	}
	defer client.Close()

	svc := &invites.Service{
		Colony:    a.ctx,
		Publisher: client,
		Sessions:  a.sessions,
	}
	res, err := svc.Accept(r.Context(), inviteID, false)
	if err != nil {
		writeError(w, err)
		return
	}
	view, ok, err := GetSession(a.ctx, a.sessions, res.SessionID)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		view = SessionView{
			SessionID: res.SessionID,
			TraceID:   res.TraceID,
			Bee:       res.Invite.Bee,
			State:     string(adapters.SessionActive),
			Active:    true,
		}
	}
	writeJSON(w, map[string]any{
		"inviteId":  res.Invite.InviteID,
		"traceId":   res.TraceID,
		"sessionId": res.SessionID,
		"session":   view,
	})
}

func (a *api) rejectInvite(w http.ResponseWriter, r *http.Request, inviteID string) {
	client, err := bus.ConnectColony(a.ctx, false)
	if err != nil {
		writeError(w, err)
		return
	}
	if client == nil {
		http.Error(w, "nats url not configured", http.StatusServiceUnavailable)
		return
	}
	defer client.Close()

	svc := &invites.Service{Colony: a.ctx, Publisher: client}
	invite, err := svc.Reject(r.Context(), inviteID, false)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, hiveview.InviteView{
		InviteID:    invite.InviteID,
		TraceID:     invite.TraceID,
		Bee:         invite.Bee,
		Intent:      invite.Intent,
		Task:        invite.Task,
		Status:      string(invite.Status),
		ArtifactRef: invite.ArtifactRef,
		SessionID:   invite.SessionID,
		CreatedAt:   invite.CreatedAt,
		UpdatedAt:   invite.UpdatedAt,
	})
}

func (a *api) handleSessionByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	path = strings.Trim(path, "/")
	if path == "" {
		http.NotFound(w, r)
		return
	}

	if strings.HasSuffix(path, "/transcript") {
		sessionID := strings.TrimSuffix(path, "/transcript")
		sessionID = strings.Trim(sessionID, "/")
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.handleTranscript(w, r, sessionID)
		return
	}
	if sessionID, ok := parseSessionPTYPath(path); ok {
		a.handleSessionPTY(w, r, sessionID)
		return
	}
	if strings.HasSuffix(path, "/stop") {
		sessionID := strings.TrimSuffix(path, "/stop")
		sessionID = strings.Trim(sessionID, "/")
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.handleStop(w, r, sessionID)
		return
	}
	if strings.HasSuffix(path, "/resume") {
		sessionID := strings.TrimSuffix(path, "/resume")
		sessionID = strings.Trim(sessionID, "/")
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.handleResume(w, r, sessionID)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view, ok, err := GetSession(a.ctx, a.sessions, path)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, view)
}

func (a *api) handleTranscript(w http.ResponseWriter, r *http.Request, sessionID string) {
	view, ok, err := GetSession(a.ctx, a.sessions, sessionID)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}

	after := 0
	if raw := r.URL.Query().Get("after"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			http.Error(w, "invalid after cursor", http.StatusBadRequest)
			return
		}
		after = n
	}

	d := runs.Dir{
		ColonyRoot: a.ctx.ColonyRoot,
		TraceID:    view.TraceID,
		AgentID:    view.AgentID,
	}
	entries, next, err := d.ReadTranscriptAfter(after)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, TranscriptPage{Entries: entries, NextCursor: next})
}

func (a *api) handleStop(w http.ResponseWriter, r *http.Request, sessionID string) {
	if err := a.sessions.Stop(sessionID); err == nil {
		writeJSON(w, map[string]string{"status": "stopped"})
		return
	}
	if err := sessions.StopRemote(a.ctx.Slug, sessionID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, map[string]string{"status": "signalled"})
}

type resumeSessionRequest struct {
	Body string `json:"body"`
}

func (a *api) handleResume(w http.ResponseWriter, r *http.Request, sessionID string) {
	var req resumeSessionRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeResumeError(w, &sessions.ResumeError{Status: http.StatusBadRequest, Message: "invalid json"})
			return
		}
	}
	res, err := a.sessions.ResumeDetached(r.Context(), sessions.ResumeRequest{
		StartDir:  a.ctx.ColonyRoot,
		SessionID: sessionID,
		Continue:  req.Body,
	})
	if err != nil {
		writeResumeError(w, err)
		return
	}
	view, ok, err := GetSession(a.ctx, a.sessions, res.SessionID)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		view = SessionView{
			SessionID: res.SessionID,
			TraceID:   res.TraceID,
			AgentID:   res.AgentID,
			Workspace: res.Workspace,
			RunDir:    res.RunDir,
			State:     string(res.State),
			Active:    true,
		}
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, view)
}

func writeResumeError(w http.ResponseWriter, err error) {
	re, ok := sessions.AsResumeError(err)
	if !ok {
		writeError(w, err)
		return
	}
	status := re.Status
	if status == 0 {
		status = http.StatusBadRequest
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":   re.Code,
		"message": re.Message,
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func (a *api) handleTraceTasks(w http.ResponseWriter, r *http.Request, traceID string, parts []string) {
	// parts[0] is always "tasks"
	if len(parts) == 1 {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		list, err := hiveview.ListTraceTasks(a.ctx, traceID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, list)
		return
	}

	if len(parts) == 2 && parts[1] == "start" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		res, err := StartTask(r.Context(), a.ctx, traceID, "")
		if err != nil {
			writeTaskError(w, err)
			return
		}
		writeJSON(w, res)
		return
	}

	taskID := parts[1]
	if len(parts) == 2 {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		view, ok, err := hiveview.GetTask(a.ctx, traceID, taskID)
		if err != nil {
			writeError(w, err)
			return
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, view)
		return
	}

	if len(parts) == 3 && parts[2] == "start" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		res, err := StartTask(r.Context(), a.ctx, traceID, taskID)
		if err != nil {
			writeTaskError(w, err)
			return
		}
		writeJSON(w, res)
		return
	}

	if len(parts) == 3 && parts[2] == "retry" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		res, err := RetryTask(r.Context(), a.ctx, traceID, taskID)
		if err != nil {
			writeTaskError(w, err)
			return
		}
		writeJSON(w, res)
		return
	}

	if len(parts) == 3 && parts[2] == "approve" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.approveTask(w, r, traceID, taskID)
		return
	}

	if len(parts) == 3 && parts[2] == "reject" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.rejectTask(w, r, traceID, taskID)
		return
	}

	if len(parts) == 3 && parts[2] == "discard" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.discardTask(w, r, traceID, taskID)
		return
	}

	if len(parts) == 3 && parts[2] == "cancel" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.closeTask(w, r, traceID, taskID, CancelTask)
		return
	}

	if len(parts) == 3 && parts[2] == "skip" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.closeTask(w, r, traceID, taskID, SkipTask)
		return
	}

	http.NotFound(w, r)
}

func (a *api) closeTask(w http.ResponseWriter, r *http.Request, traceID, taskID string, closeFn func(context.Context, colony.Context, string, string, CloseTaskRequest) (CloseTaskResponse, error)) {
	var req CloseTaskRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
	}
	res, err := closeFn(r.Context(), a.ctx, traceID, taskID, req)
	if err != nil {
		writeTaskError(w, err)
		return
	}
	writeJSON(w, res)
}

func (a *api) approveTask(w http.ResponseWriter, r *http.Request, traceID, taskID string) {
	var req ApproveTaskRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
	}
	res, err := ApproveTask(r.Context(), a.ctx, traceID, taskID, req)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, res)
}

func (a *api) rejectTask(w http.ResponseWriter, r *http.Request, traceID, taskID string) {
	var req RejectTaskRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
	}
	res, err := RejectTask(r.Context(), a.ctx, traceID, taskID, req)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, res)
}

func (a *api) discardTask(w http.ResponseWriter, r *http.Request, traceID, taskID string) {
	var req DiscardTaskRequest
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
	}
	res, err := DiscardTask(r.Context(), a.ctx, traceID, taskID, req)
	if err != nil {
		writeReviewError(w, err)
		return
	}
	writeJSON(w, res)
}

func writeEnergyError(w http.ResponseWriter, err error) {
	msg := err.Error()
	status := http.StatusInternalServerError
	if strings.Contains(strings.ToLower(msg), "not configured") {
		status = http.StatusServiceUnavailable
	} else if strings.Contains(msg, "required") || strings.Contains(msg, "positive") || strings.Contains(msg, "invalid") {
		status = http.StatusBadRequest
	}
	http.Error(w, msg, status)
}

func writeReviewError(w http.ResponseWriter, err error) {
	msg := err.Error()
	status := http.StatusInternalServerError
	if strings.Contains(strings.ToLower(msg), "not configured") {
		status = http.StatusServiceUnavailable
	} else if strings.Contains(msg, "not found") {
		status = http.StatusNotFound
	} else if strings.Contains(msg, "cannot approve") {
		// The merge gate is closed while another task is unfinished; the
		// request is valid but the trail is not ready for it.
		status = http.StatusConflict
	} else if strings.Contains(msg, "required") || strings.Contains(msg, "expected") || strings.Contains(msg, "not a review") {
		status = http.StatusBadRequest
	}
	http.Error(w, msg, status)
}

func writeError(w http.ResponseWriter, err error) {
	msg := err.Error()
	status := http.StatusInternalServerError
	if strings.Contains(msg, "not found") {
		status = http.StatusNotFound
	} else if strings.Contains(msg, "required") || strings.Contains(msg, "invalid") ||
		strings.Contains(msg, "escapes") || strings.Contains(msg, "is a directory") ||
		strings.Contains(msg, "not a regular file") {
		status = http.StatusBadRequest
	}
	http.Error(w, msg, status)
}

func writeTaskError(w http.ResponseWriter, err error) {
	msg := mapTaskError(err)
	if msg == "" {
		msg = err.Error()
	}
	status := http.StatusInternalServerError
	if strings.Contains(strings.ToLower(msg), "not configured") {
		status = http.StatusServiceUnavailable
	} else if isTaskClientError(err) {
		status = http.StatusBadRequest
	}
	http.Error(w, msg, status)
}

func writeCueError(w http.ResponseWriter, err error) {
	msg := err.Error()
	status := http.StatusInternalServerError
	if strings.Contains(strings.ToLower(msg), "not configured") {
		status = http.StatusServiceUnavailable
	} else if strings.Contains(msg, "not found") {
		status = http.StatusNotFound
	} else if isCueClientError(msg) {
		status = http.StatusBadRequest
	}
	http.Error(w, msg, status)
}

func isCueClientError(msg string) bool {
	msg = strings.ToLower(msg)
	for _, needle := range []string{
		"required",
		"invalid",
		"empty",
		"does not match",
		"forbidden",
		"must be",
		"already declared",
		"not a legal",
		"system.kill",
		"is killed",
		"is busy",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}
