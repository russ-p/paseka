package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/russ-p/paseka/internal/colony"
	"github.com/russ-p/paseka/internal/logging"
	"github.com/russ-p/paseka/internal/protocol"
	"github.com/russ-p/paseka/internal/runs"
	"github.com/russ-p/paseka/internal/taskledger"
	"github.com/russ-p/paseka/internal/worktree"
)

const (
	// conditionOutputCap bounds each captured stream. A noisy predicate cannot
	// fill the disk or the decision record.
	conditionOutputCap = 64 << 10
	// conditionTailBytes bounds the stdout/stderr tails carried inside the
	// decision object.
	conditionTailBytes = 4 << 10
)

// conditionVerdict is the raw process verdict.
type conditionVerdict string

const (
	conditionVerdictRun   conditionVerdict = "run"
	conditionVerdictSkip  conditionVerdict = "skip"
	conditionVerdictError conditionVerdict = "error"
)

// conditionAdmission is the effective admission decision and the durable
// evidence a deferred dispatch must carry so resume never re-runs the script.
type conditionAdmission struct {
	Allowed bool
	Pending *taskledger.PendingCondition
}

// conditionEvaluation carries one predicate run from preparation to its durable
// decision record.
type conditionEvaluation struct {
	reactor     *Reactor
	ev          protocol.Event
	reaction    colony.DirectReaction
	bee         colony.Bee
	execCtx     *trailExecutionContext
	evaluation  string
	evalDir     string
	eventFile   string
	payloadFile string
	argv        []string
	workspace   string
	recordedWS  string
	timeout     time.Duration
	started     time.Time
	exitCode    int
	verdict     conditionVerdict
	timedOut    bool
	signaled    bool
	signal      string
	duration    time.Duration
	stdout      *cappedBuffer
	stderr      *cappedBuffer
	execErr     string
}

// evaluateCondition runs one subscription predicate and reports whether the
// reaction may proceed. Every outcome is recorded before it is acted on, and a
// decision-record write failure applies on_error just like a process error.
//
// The passed context is the reaction's in-flight context, so a trace kill
// cancels the predicate. A killed trace never dispatches regardless of policy;
// the caller rechecks the trace state after this returns.
func (r *Reactor) evaluateCondition(ctx context.Context, ev protocol.Event, reaction colony.DirectReaction, bee colony.Bee, execCtx *trailExecutionContext) conditionAdmission {
	evaluation := r.newConditionEvaluation(ev, reaction, bee, execCtx)
	if err := evaluation.prepare(); err != nil {
		evaluation.execErr = err.Error()
	} else {
		evaluation.run(ctx)
	}
	return evaluation.record()
}

func (r *Reactor) newConditionEvaluation(ev protocol.Event, reaction colony.DirectReaction, bee colony.Bee, execCtx *trailExecutionContext) *conditionEvaluation {
	started := time.Now().UTC()
	id := runs.NewConditionEvaluationID(ev.TraceID, eventIdentity(ev), reaction.Bee, reaction.RuleIndex, started)
	return &conditionEvaluation{
		reactor:     r,
		ev:          ev,
		reaction:    reaction,
		bee:         bee,
		execCtx:     execCtx,
		evaluation:  id,
		evalDir:     runs.ConditionEvaluationDir(r.colony.ColonyRoot, ev.TraceID, id),
		eventFile:   runs.ConditionEventPath(r.colony.ColonyRoot, ev.TraceID, id),
		payloadFile: runs.ConditionPayloadPath(r.colony.ColonyRoot, ev.TraceID, id),
		timeout:     colony.DefaultConditionTimeout,
		started:     started,
		exitCode:    -1,
		verdict:     conditionVerdictError,
		stdout:      &cappedBuffer{max: conditionOutputCap},
		stderr:      &cappedBuffer{max: conditionOutputCap},
	}
}

// prepare renders the command, resolves its read-only workspace, and writes the
// event files the script may read. Any failure is an error under on_error.
func (c *conditionEvaluation) prepare() error {
	cond := c.reaction.Condition
	c.recordedWS = c.reactor.conditionBaseWorkspace(cond, c.ev, c.execCtx)
	argv, err := cond.Command.RenderCommand(colony.CommandVars{
		Workspace:  c.recordedWS,
		TraceID:    c.ev.TraceID,
		TaskID:     protocol.PayloadTaskID(c.ev.Payload),
		ColonyRoot: c.reactor.colony.ColonyRoot,
		ConfigRoot: c.execCtx.Colony.ConfigRootPath(),
	})
	if err != nil {
		return err
	}
	if len(argv) == 0 {
		return fmt.Errorf("condition.command rendered no argv")
	}
	c.argv = argv
	timeout, err := cond.TimeoutDuration()
	if err != nil {
		return err
	}
	c.timeout = timeout
	workspace, err := c.reactor.conditionWorkspace(cond, c.ev, c.bee, c.execCtx)
	if err != nil {
		return err
	}
	c.workspace = workspace
	c.recordedWS = workspace
	return writeConditionInputs(c.evalDir, c.eventFile, c.payloadFile, c.ev)
}

func (c *conditionEvaluation) run(parent context.Context) {
	runCtx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, c.argv[0], c.argv[1:]...)
	cmd.Dir = c.workspace
	cmd.Env = c.reactor.conditionEnv(c.ev, c.reaction, c.bee, c.execCtx, c.evaluation, c.evalDir, c.eventFile, c.payloadFile, c.workspace)
	cmd.Stdout = c.stdout
	cmd.Stderr = c.stderr
	// Kill the whole process group, not just the leader, so a script that
	// spawned a child cannot keep the predicate alive past its timeout.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	// Bound teardown even when a descendant inherited an output pipe.
	cmd.WaitDelay = 2 * time.Second

	started := time.Now()
	runErr := cmd.Run()
	c.duration = time.Since(started)
	reason := ""
	c.exitCode, reason, c.signal = classifyConditionRun(parent, runCtx, runErr)
	c.applyOutcome(reason, runErr)
}

func (c *conditionEvaluation) applyOutcome(reason string, runErr error) {
	c.timedOut = reason == "timeout"
	c.signaled = reason == "signal"
	c.verdict, c.execErr = conditionOutcome(reason, c.exitCode, c.signal)
	if reason == "exec" && runErr != nil {
		c.execErr += ": " + runErr.Error()
	}
}

func conditionOutcome(reason string, exitCode int, signal string) (conditionVerdict, string) {
	switch reason {
	case "timeout":
		return conditionVerdictError, "condition timed out"
	case "signal":
		return conditionVerdictError, "condition killed by signal " + signal
	case "canceled":
		return conditionVerdictError, "condition canceled"
	case "exec":
		return conditionVerdictError, "condition could not start"
	case "exit":
		return conditionExitOutcome(exitCode)
	default:
		return conditionVerdictRun, ""
	}
}

func conditionExitOutcome(exitCode int) (conditionVerdict, string) {
	switch exitCode {
	case 0:
		return conditionVerdictRun, ""
	case 1:
		return conditionVerdictSkip, ""
	default:
		return conditionVerdictError, fmt.Sprintf("condition exited %d", exitCode)
	}
}

func (c *conditionEvaluation) record() conditionAdmission {
	cond := c.reaction.Condition
	decision := runs.ConditionDecision{
		SchemaVersion:  runs.ConditionSchemaVersion,
		EvaluationID:   c.evaluation,
		EvaluatedAt:    c.started,
		TraceID:        c.ev.TraceID,
		EventID:        eventIdentity(c.ev),
		EventType:      string(c.ev.Type),
		EventKind:      protocol.PayloadKind(c.ev.Payload),
		EventAgentID:   c.ev.AgentID,
		Bee:            c.reaction.Bee,
		RuleIndex:      c.reaction.RuleIndex,
		Command:        c.argv,
		CommandHash:    colony.CommandHash(c.argv),
		ConfigRef:      c.execCtx.Colony.ConfigRef,
		ConfigRevision: c.execCtx.Colony.ConfigRevision,
		Workspace:      c.recordedWS,
		TimeoutMs:      c.timeout.Milliseconds(),
		ExitCode:       c.exitCode,
		Verdict:        string(c.verdict),
		TimedOut:       c.timedOut,
		Signaled:       c.signaled,
		Signal:         c.signal,
		DurationMs:     c.duration.Milliseconds(),
		StdoutTail:     conditionTail(c.stdout.String()),
		StderrTail:     conditionTail(c.stderr.String()),
		Truncated:      c.stdout.truncated || c.stderr.truncated,
		OnError:        strings.TrimSpace(cond.OnError),
		Error:          c.execErr,
	}
	allowed := c.proceed()
	if _, err := runs.WriteConditionDecision(c.reactor.colony.ColonyRoot, decision, []byte(conditionOutput(c.stdout)), []byte(conditionOutput(c.stderr))); err != nil {
		// A verdict nobody can read must not become a silent skip.
		runtimeLog.Warn("condition decision record failed",
			logging.F("trace", c.ev.TraceID),
			logging.F("bee", c.reaction.Bee),
			logging.F("error", err.Error()),
		)
		allowed = c.onErrorRun()
	}
	runtimeLog.Info("condition evaluated",
		logging.F("trace", c.ev.TraceID),
		logging.F("bee", c.reaction.Bee),
		logging.F("kind", protocol.PayloadKind(c.ev.Payload)),
		logging.F("verdict", string(c.verdict)),
		logging.F("exit_code", fmt.Sprintf("%d", c.exitCode)),
		logging.F("workspace", c.recordedWS),
		logging.F("evaluation", c.evaluation),
	)
	return conditionAdmission{
		Allowed: allowed,
		Pending: pendingCondition(decision, allowed),
	}
}

// pendingCondition converts a decision into the durable admission evidence a
// deferred dispatch stores. The verdict is the effective one after on_error, so
// resume can act on it without the script or the policy.
func pendingCondition(decision runs.ConditionDecision, allowed bool) *taskledger.PendingCondition {
	verdict := conditionVerdictSkip
	if allowed {
		verdict = conditionVerdictRun
	}
	return &taskledger.PendingCondition{
		Verdict:        string(verdict),
		RuleIndex:      decision.RuleIndex,
		CommandHash:    decision.CommandHash,
		ConfigRef:      decision.ConfigRef,
		ConfigRevision: decision.ConfigRevision,
	}
}

func (c *conditionEvaluation) proceed() bool {
	switch c.verdict {
	case conditionVerdictRun:
		return true
	case conditionVerdictSkip:
		return false
	default:
		return c.onErrorRun()
	}
}

func (c *conditionEvaluation) onErrorRun() bool {
	return strings.TrimSpace(c.reaction.Condition.OnError) == colony.ConditionOnErrorRun
}

func (r *Reactor) conditionBaseWorkspace(cond *colony.Condition, ev protocol.Event, execCtx *trailExecutionContext) string {
	if cond.ResolvedWorkspace() == colony.ConditionWorkspaceTrace {
		return worktree.Path(r.colony.ColonyRoot, ev.TraceID)
	}
	if execCtx != nil && execCtx.Colony.WorkspaceRoot != "" {
		return execCtx.Colony.WorkspaceRoot
	}
	if execCtx != nil && execCtx.Colony.ColonyRoot != "" {
		return execCtx.Colony.ColonyRoot
	}
	return r.colony.ColonyRoot
}

// conditionWorkspace resolves the read-only workspace and sector path for a
// predicate. `trace` never creates a missing worktree; it is an error instead.
func (r *Reactor) conditionWorkspace(cond *colony.Condition, ev protocol.Event, bee colony.Bee, execCtx *trailExecutionContext) (string, error) {
	base := r.conditionBaseWorkspace(cond, ev, execCtx)
	if cond.ResolvedWorkspace() == colony.ConditionWorkspaceTrace {
		info, err := os.Stat(base)
		if err != nil {
			if os.IsNotExist(err) {
				return "", fmt.Errorf("condition workspace: trace worktree %s does not exist", base)
			}
			return "", fmt.Errorf("condition workspace: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("condition workspace: %s is not a directory", base)
		}
	}
	sector, _ := proposalDispatchFields(ev)
	if strings.TrimSpace(sector) == "" {
		sector = bee.Sector
	}
	sectorRel, err := execCtx.Manifest.SectorRelPath(sector)
	if err != nil {
		return "", err
	}
	return colony.JoinSectorPath(base, sectorRel)
}

func writeConditionInputs(dir, eventFile, payloadFile string, ev protocol.Event) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("condition: create evaluation dir: %w", err)
	}
	envelope, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("condition: encode event: %w", err)
	}
	if err := os.WriteFile(eventFile, envelope, 0o644); err != nil {
		return fmt.Errorf("condition: write event file: %w", err)
	}
	payload := ev.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	if err := os.WriteFile(payloadFile, payload, 0o644); err != nil {
		return fmt.Errorf("condition: write payload file: %w", err)
	}
	return nil
}

// conditionEnv builds the predicate environment. Run-only variables are absent
// by design; the producing Bee's declared environment and credential are only
// inherited when the rule opts in with inherit_env: bee.
func (r *Reactor) conditionEnv(ev protocol.Event, reaction colony.DirectReaction, bee colony.Bee, execCtx *trailExecutionContext, evaluationID, evalDir, eventFile, payloadFile, workspace string) []string {
	env := conditionBaseEnv()
	env = append(env, conditionIdentityEnv(ev, reaction, execCtx, evaluationID, evalDir, workspace)...)
	env = append(env, conditionEventEnv(ev, eventFile, payloadFile)...)
	env = append(env, r.conditionDeclaredEnv(reaction, bee, execCtx)...)
	return env
}

// conditionBaseEnv keeps the runtime environment but drops runtime-owned
// PASEKA_* values: the condition contract rebuilds them, so run-only variables
// (PASEKA_AGENT_ID, PASEKA_RUN_DIR, …) stay absent even if the reactor process
// happens to carry them.
func conditionBaseEnv() []string {
	environ := os.Environ()
	env := make([]string, 0, len(environ)+16)
	for _, entry := range environ {
		if strings.HasPrefix(entry, "PASEKA_") {
			continue
		}
		env = append(env, entry)
	}
	return env
}

func conditionIdentityEnv(ev protocol.Event, reaction colony.DirectReaction, execCtx *trailExecutionContext, evaluationID, evalDir, workspace string) []string {
	var env []string
	add := func(key, value string) {
		if value != "" {
			env = append(env, key+"="+value)
		}
	}
	add("PASEKA_TRACE_ID", ev.TraceID)
	add("PASEKA_TASK_ID", protocol.PayloadTaskID(ev.Payload))
	add("PASEKA_BEE", reaction.Bee)
	add("PASEKA_COLONY_ROOT", execCtx.Colony.ColonyRoot)
	add("PASEKA_CONFIG_ROOT", execCtx.Colony.ConfigRootPath())
	add("PASEKA_CONFIG_REF", execCtx.Colony.ConfigRef)
	if execCtx.Colony.ConfigRevision > 0 {
		add("PASEKA_CONFIG_REVISION", fmt.Sprintf("%d", execCtx.Colony.ConfigRevision))
	}
	add("PASEKA_WORKSPACE", workspace)
	add("PASEKA_CONDITION_ID", evaluationID)
	add("PASEKA_CONDITION_DIR", evalDir)
	return env
}

func conditionEventEnv(ev protocol.Event, eventFile, payloadFile string) []string {
	var env []string
	add := func(key, value string) {
		if value != "" {
			env = append(env, key+"="+value)
		}
	}
	add("PASEKA_EVENT_ID", eventIdentity(ev))
	add("PASEKA_EVENT_TYPE", string(ev.Type))
	add("PASEKA_EVENT_KIND", protocol.PayloadKind(ev.Payload))
	add("PASEKA_EVENT_AGENT_ID", ev.AgentID)
	if ev.Seq > 0 {
		add("PASEKA_EVENT_SEQ", fmt.Sprintf("%d", ev.Seq))
	}
	add("PASEKA_EVENT_FILE", eventFile)
	add("PASEKA_EVENT_PAYLOAD_FILE", payloadFile)
	return env
}

func (r *Reactor) conditionDeclaredEnv(reaction colony.DirectReaction, bee colony.Bee, execCtx *trailExecutionContext) []string {
	host := conditionHostEnv(os.Environ())
	var env []string
	set := func(name, value string) {
		env = append(env, name+"="+value)
	}
	for name, value := range reaction.Condition.Env {
		set(name, expandConditionHostRef(value, host))
	}
	if reaction.Condition.ResolvedInheritEnv() != colony.ConditionInheritEnvBee {
		return env
	}
	for name, value := range bee.DeclaredEnv() {
		set(name, expandConditionHostRef(value, host))
	}
	if adapterName, err := bee.ResolveAdapter(); err == nil {
		if envName, credential := conditionCredential(execCtx.Colony, adapterName); envName != "" && credential != "" {
			set(envName, credential)
		}
	}
	return env
}

// expandConditionHostRef resolves a `$HOST_VAR` / `${HOST_VAR}` reference from
// the runtime environment; anything else is a literal.
func expandConditionHostRef(value string, host map[string]string) string {
	v := strings.TrimSpace(value)
	if !strings.HasPrefix(v, "$") {
		return value
	}
	ref := strings.TrimPrefix(v, "$")
	if strings.HasPrefix(ref, "{") && strings.HasSuffix(ref, "}") {
		ref = ref[1 : len(ref)-1]
	}
	if ref == "" {
		return value
	}
	return host[ref]
}

func conditionHostEnv(environ []string) map[string]string {
	out := make(map[string]string, len(environ))
	for _, entry := range environ {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		out[name] = value
	}
	return out
}

// conditionCredential resolves the variable name and value of the producing
// Bee's adapter credential. Cursor and Claude use a fixed variable; Pi names
// its own with api_key_env, so a Pi adapter that configures none contributes
// nothing. OpenCode has no credential mechanism and contributes nothing.
func conditionCredential(ctx colony.Context, adapterName string) (string, string) {
	switch adapterName {
	case "cursor":
		return conditionCredentialValue("CURSOR_API_KEY", ctx.Cursor.APIKey())
	case "claude":
		return conditionCredentialValue("ANTHROPIC_API_KEY", ctx.Claude.APIKey())
	case "pi":
		envName := strings.TrimSpace(ctx.Pi.APIKeyEnv)
		if envName == "" {
			return "", ""
		}
		return conditionCredentialValue(envName, ctx.Pi.APIKey())
	default:
		return "", ""
	}
}

// conditionCredentialValue prefers the adapter's resolved credential and falls
// back to the host environment for a bare context (tests, a fixture without a
// home adapter file) that still carries the adapter's default variable.
func conditionCredentialValue(envName, credential string) (string, string) {
	if credential == "" {
		credential = os.Getenv(envName)
	}
	return envName, credential
}

func classifyConditionRun(parent, runCtx context.Context, runErr error) (exitCode int, reason, signal string) {
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return -1, "timeout", ""
	}
	if errors.Is(parent.Err(), context.Canceled) || errors.Is(runCtx.Err(), context.Canceled) {
		_, _, signal := classifyConditionExit(runErr)
		return -1, "canceled", signal
	}
	if runErr == nil {
		return 0, "", ""
	}
	return classifyConditionExit(runErr)
}

func classifyConditionExit(runErr error) (exitCode int, reason, signal string) {
	if runErr == nil {
		return 0, "", ""
	}
	var exitErr *exec.ExitError
	if !errors.As(runErr, &exitErr) {
		return -1, "exec", ""
	}
	exitCode = exitErr.ExitCode()
	if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return -1, "signal", status.Signal().String()
	}
	if exitCode == 0 {
		exitCode = -1
	}
	return exitCode, "exit", ""
}

func conditionTail(s string) string {
	if len(s) <= conditionTailBytes {
		return s
	}
	return s[len(s)-conditionTailBytes:]
}

func conditionOutput(b *cappedBuffer) string {
	output := b.String()
	if b.truncated {
		output += fmt.Sprintf("\n…(condition output truncated at %d bytes)\n", conditionOutputCap)
	}
	return output
}
