export interface RuntimeStatus {
	status: string;
	alive: boolean;
	slug?: string;
	colonyRoot?: string;
	pid?: number;
	startedAt?: string;
	lastHeartbeatAt?: string;
	subjectPrefix?: string;
}

export interface AgentItem {
	kind: string;
	bee: string;
	pid: number;
	traceId: string;
	agentId: string;
	sessionId?: string;
	startedAt: string;
	runDir: string;
}

export interface AgentsStatus {
	count: number;
	afk: number;
	sessions: number;
	items?: AgentItem[];
}

export interface AttentionStatus {
	reviews: number;
	sessions: number;
}

export interface HostStatus {
	hostname?: string;
	kernel?: string;
	os: string;
	arch: string;
	cpus: number;
	uptimeSeconds?: number;
	consolePid?: number;
	goVersion?: string;
	load1?: number;
	load5?: number;
	load15?: number;
	cpuPercent?: number;
	memUsedBytes?: number;
	memTotalBytes?: number;
	memAvailableBytes?: number;
	diskUsedBytes?: number;
	diskTotalBytes?: number;
	error?: string;
}

/** Mirrors `console.SystemProcess`, one row of the process table. */
export interface SystemProcess {
	pid: number;
	rssBytes: number;
	/** A delta between two samples, so it is absent on the first poll. */
	cpuPercent?: number;
	comm: string;
	cmd: string;
}

/**
 * Mirrors `console.SystemView`. It extends the plaque's `HostStatus` because the
 * server embeds the very same struct in the chrome frame: the System route's
 * snapshot is the Host plaque plus the process list, not a parallel shape.
 */
export interface SystemView extends HostStatus {
	/** Absent off Linux, and when `/proc` could not be read. */
	processes?: SystemProcess[];
}

/**
 * Mirrors `console.AdapterCLIView`, one row of the Agent CLIs table. `binary` is
 * what the colony resolved for the adapter, so a `binary:` in the machine-local
 * adapter config is the name the row reports rather than the loader default.
 */
export interface AdapterCLI {
	name: string;
	binary: string;
	/**
	 * Whether the binary was detected. A false is a state, not a failure: the
	 * row still renders, with no path and no version.
	 */
	found: boolean;
	/** The resolved path, present only when `found`. */
	path?: string;
	/** What `<binary> --version` printed, first line, present only when it answered. */
	version?: string;
	/** Why the version could not be read. Never a credential. */
	error?: string;
}

/**
 * Mirrors `console.AdapterCLIsView`, the probe behind `GET /api/system/adapters`.
 * The server caches the answer until `?refresh=1`, so `probedAt` is when it was
 * measured rather than when it was asked for.
 */
export interface AdapterCLIs {
	adapters: AdapterCLI[];
	probedAt: string;
}

/**
 * The CLI adapters `/api/system/adapters` probes, mirroring `adapterCLINames` in
 * `internal/console/adapters.go`. `script` is absent on both sides: its binary is
 * whatever each bee's `command:` names, so there is no single entry to look for.
 *
 * The block is lazy and reads nothing until it is opened, so this roster is what
 * lets the folded note say what the block holds before a probe has answered. The
 * count is a fact about the colony, not about this box — only the `found` flag
 * in a payload is that.
 */
export const agentCLIAdapterNames = ['cursor', 'pi', 'claude', 'opencode'] as const;

/**
 * Mirrors `console.BuildView`, the build stamp behind `GET /api/version`.
 *
 * `version` is `dev` for a build nothing stamped, which is every build from a
 * plain `go build` on a toolchain old enough not to embed one — the console says
 * so rather than inventing a version. `commit` is absent when unknown, and
 * `released` is what separates a tagged build from a snapshot or a development
 * one, so an operator comparing two consoles can tell whether either is a release
 * at all.
 */
export interface BuildView {
	version: string;
	commit?: string;
	shortCommit?: string;
	date?: string;
	dirty?: boolean;
	released: boolean;
	/** The one line to show: version, commit, and dirty state. */
	display: string;
	/** Where this build's source lives, so a stamp can be a link and not a bare sha. */
	repository: string;
	/** That repository's page for this commit; absent when there is no commit. */
	commitUrl?: string;
	goVersion: string;
}

export interface GitPlaque {
	branch: string;
	headSha: string;
	headShaShort: string;
	dirty: boolean;
	defaultBranch: string;
	originUrl?: string;
	ahead?: number;
	behind?: number;
	lastFetchAgeSeconds?: number;
	note?: string;
}

/** Mirrors `console.GitCommitView`, one commit the default branch has but origin does not. */
export interface GitCommit {
	sha: string;
	subject: string;
}

/** Mirrors `console.GitWorktreeView`, one colony-managed isolated checkout. */
export interface GitWorktree {
	traceId?: string;
	path: string;
	branch?: string;
	baseSha?: string;
	dirty: boolean;
	prUrl?: string;
}

/** Mirrors `console.GitBranchView`, one local branch. */
export interface GitBranch {
	name: string;
	current: boolean;
	default: boolean;
	merged: boolean;
	worktreePath?: string;
	traceId?: string;
	subject?: string;
	/** Merged, prefixed `paseka/`/`feature/`/`hotfix/`/`fix/`, not the default branch, no worktree. */
	leftover: boolean;
}

/**
 * Mirrors `console.GitView` from GET /api/git. The header fields are
 * `console.GitPlaqueView` flattened in, so one payload serves the topbar plaque
 * and this page.
 */
export interface GitView extends GitPlaque {
	unpublished?: GitCommit[];
	worktrees: GitWorktree[];
	branches: GitBranch[];
}

/** Mirrors `console.GitBranchDeleteItem`, the per-name outcome of a branch delete. */
export interface GitBranchDeleteItem {
	name: string;
	ok: boolean;
	error?: string;
}

/**
 * Mirrors `console.GitActionResult`, the answer to every git POST. `message` is
 * whatever git printed and is often empty; a batch delete reports per name in
 * `results` instead.
 */
export interface GitActionResult {
	ok: boolean;
	message?: string;
	results?: GitBranchDeleteItem[];
}

export interface ChromeFrame {
	schemaVersion: number;
	runtime?: RuntimeStatus;
	runtimeError?: string;
	agents?: AgentsStatus;
	agentsError?: string;
	host?: HostStatus;
	hostError?: string;
	git?: GitPlaque;
	gitError?: string;
	attention?: AttentionStatus;
	attentionError?: string;
}

/** Mirrors `protocol.Usage`, the token accounting one adapter run reports. */
export interface Usage {
	inputTokens: number;
	outputTokens: number;
	cacheReadTokens?: number;
	cacheWriteTokens?: number;
	durationMs?: number;
	source?: string;
}

/** Mirrors `runs.UsageAggregate`, the token accounting summed over a trace. */
export interface UsageAggregate {
	inputTokens: number;
	outputTokens: number;
	cacheReadTokens: number;
	cacheWriteTokens: number;
	runCountWithUsage: number;
}

/**
 * The component split of one execution, a day, or a range. Mirrors
 * `runs.UsageTokens`; `totalTokens` is the sum of the components the record
 * reported, never a billable figure.
 */
export interface UsageTokens {
	inputTokens: number;
	outputTokens: number;
	reasoningTokens: number;
	cacheReadTokens: number;
	cacheWriteTokens: number;
	totalTokens: number;
}

/** One zero-filled local calendar day. Mirrors `runs.UsageDay`. */
export interface UsageDay {
	date: string;
	executions: number;
	reportedExecutions: number;
	distinctTrails: number;
	tokens: UsageTokens;
	recordedCostUsd: number;
	costReportedExecutions: number;
	/** The same day split along every axis; each sums to the day's totals. */
	breakdown: UsageAxes;
	/** Executions happened but none reported usage. Distinct from no executions. */
	unmeasured: boolean;
	/** At least one execution on this day is still in flight. */
	incomplete: boolean;
}

/** A period total. Mirrors `runs.UsageTotals`. */
export interface UsageTotals {
	executions: number;
	reportedExecutions: number;
	distinctTrails: number;
	tokens: UsageTokens;
	recordedCostUsd: number;
	costReportedExecutions: number;
}

/**
 * One group of one breakdown axis over a day or the period. Mirrors
 * `runs.UsageAxisEntry`. `label` is a secondary name — an adapter's
 * implementation version or a model's alias — and never the grouping key.
 */
export interface UsageAxisEntry {
	key: string;
	label?: string;
	executions: number;
	tokens: UsageTokens;
	recordedCostUsd: number;
	costReportedExecutions: number;
}

/**
 * The same executions seen four ways. Mirrors `runs.UsageAxes`; every axis sums
 * to the totals beside it, so the page switches axes from one payload.
 */
export interface UsageAxes {
	adapter: UsageAxisEntry[];
	model: UsageAxisEntry[];
	bee: UsageAxisEntry[];
	purpose: UsageAxisEntry[];
}

/**
 * One trail's reported usage over the period. Mirrors `runs.UsageTrailEntry`.
 * Only a trail with a reported execution is ranked; `title` is absent when the
 * trail records none, and the page falls back to `traceId`.
 */
export interface UsageTrailEntry {
	traceId: string;
	title?: string;
	executions: number;
	reportedExecutions: number;
	tokens: UsageTokens;
	recordedCostUsd: number;
	costReportedExecutions: number;
}

/**
 * The period's trails ranked by reported tokens. Mirrors `runs.UsageTrailRanking`;
 * `sum(entries tokens) + outsideTokens` is the period total, and `outsideTrails`
 * is how many measured trails the table leaves out.
 */
export interface UsageTrailRanking {
	entries: UsageTrailEntry[];
	measuredTrails: number;
	outsideTrails: number;
	outsideTokens: number;
}

/** One reason a usage report is partial. Mirrors `runs.UsageWarning`. */
export interface UsageWarning {
	group: string;
	kind: string;
	detail: string;
}

/**
 * The record restriction a usage report was built with and echoes back. Mirrors
 * `runs.UsageFilters`: values within one axis are alternatives, the axes
 * combine, and an empty list is the empty set.
 */
export interface UsageFilters {
	adapter: string[];
	model: string[];
	bee: string[];
	purpose: string[];
}

/** The colony-wide usage report. Mirrors `runs.UsageReport`. */
export interface UsageReport {
	since: string;
	until: string;
	timezone: string;
	/** The filter set the report applied; empty lists mean every record. */
	filters: UsageFilters;
	observedAt: string;
	earliestRetainedAt?: string;
	period: UsageTotals;
	/** The period ranking per axis, derived from the day entries. */
	breakdown: UsageAxes;
	/** The period's top trails, aggregated from the same day records. */
	trails: UsageTrailRanking;
	days: UsageDay[];
	excludedUndated: number;
	warnings: UsageWarning[];
}

/**
 * The honey reserve a trail carries. A standing trail is capped by its stipend;
 * any other trail by whatever top-ups have been added. Mirrors the
 * `Energy*`/`LowEnergy`/`Standing` fields of `hiveview.TraceSummaryView`.
 */
export interface HoneyReserve {
	energyBudget?: number;
	energyRemaining?: number;
	energyAdded?: number;
	energyAllocated?: number;
	lowEnergy?: boolean;
	standing?: boolean;
}

/** Mirrors `trailfork.Delta`, the recorded change a fork carries. */
export interface ForkDelta {
	form: string;
	/** The proposal archive ref this delta was captured from. */
	patch?: string;
	patchTrace?: string;
	patchAgentId?: string;
	proposalId?: string;
	proposalKind?: string;
	publication?: string;
	capturedAt?: string;
	sha256?: string;
	bytes?: number;
	/** The retained patch body inside the fork's own run directory. */
	path?: string;
	rawDiff?: string[];
	effectiveDiff?: string[];
	shadowedDiff?: string[];
}

/** Mirrors `trailfork.Lineage`, the durable evidence behind one experiment. */
export interface ForkLineage {
	version: number;
	requestId?: string;
	forkId: string;
	traceId: string;
	sourceTrace: string;
	sourceTask: string;
	sourceAttempt: string;
	sourceRun?: string;
	sourceBaseSha?: string;
	baseSha: string;
	baseOverridden?: boolean;
	sourceConfigRef: string;
	sourceRevision: number;
	configRef: string;
	policy: string;
	delta: ForkDelta;
	profile?: string;
	budget: number;
	state: string;
	workspace: string;
	branch: string;
	title?: string;
	task: {
		taskId: string;
		sourceTaskId: string;
		title?: string;
		body?: string;
		bee?: string;
		sector?: string;
		intent?: string;
		review?: string;
		sourceTaskDigest: string;
		taskInputDigest?: string;
		attemptId?: string;
	};
	limitations?: string[];
	createdAt: string;
}

/** Mirrors `trailconfig.Snapshot`, one retained immutable configuration version. */
export interface ConfigSnapshot {
	configRef: string;
	path: string;
	source?: string;
	createdAt?: string;
	files: number;
}

/** Mirrors `trailconfig.Change`, one configuration apply or cancellation. */
export interface ConfigChange {
	revision: number;
	initialConfigRef: string;
	activeConfigRef: string;
	source?: string;
	changeId?: string;
	requestId?: string;
	requestFingerprint?: string;
	actor?: string;
	reason?: string;
	expectedRevision?: number;
	oldConfigRef?: string;
	newConfigRef?: string;
	/** `pending`, `applied`, `unchanged`, `rejected`, or `cancelled`. */
	outcome?: string;
	requestedAt?: string;
	appliedAt?: string;
	blockers?: string[];
	detail?: string;
	createdAt: string;
}

/** Mirrors `trailconfig.Manifest`, a trail's complete configuration binding. */
export interface ConfigManifest {
	version: number;
	traceId: string;
	initialConfigRef: string;
	activeConfigRef: string;
	configRevision: number;
	policy: string;
	initialCodeBaseSha?: string;
	initialCodeBaseDirty?: boolean;
	initialCodeBaseCapturedAt?: string;
	workspaceRoot?: string;
	createdAt?: string;
	updatedAt?: string;
	snapshots: ConfigSnapshot[];
	pending?: ConfigChange;
	history: ConfigChange[];
}

/** Mirrors `hiveview.TraceSummaryView`. */
export interface TraceSummary extends HoneyReserve {
	traceId: string;
	title?: string;
	summary?: string;
	lastActivityAt: string;
	runCount: number;
	taskCount: number;
	/** Events in the trail's own record — the trail's history, not just its runs. */
	eventCount: number;
	bees?: string[];
	hasFailures: boolean;
	hasActive: boolean;
	/**
	 * The current attention input: tasks whose failed run has no later success.
	 * `hasFailures` is the historical "anything ever failed" flag beside it, so a
	 * healed trail keeps `hasFailures: true` with no open failures. Absent when
	 * nothing is open.
	 */
	openFailures?: number;
	/** Completion instant of the newest open failure; absent when none is open. */
	newestOpenFailureAt?: string;
	/**
	 * A run whose status/result pair is conflicting or incomplete. It is a
	 * record problem that never resolves, kept apart from the open-failure
	 * count, which speaks only about work. Absent when every pair is sound.
	 */
	recordProblem?: boolean;
	usage?: UsageAggregate;

	/**
	 * The trail's energy admission, a trail-level axis that is never a task status.
	 * A paused trail cannot admit a dispatch right now; `pendingCount` is the
	 * deferred work waiting in its queue. Older snapshots read as admitting with an
	 * empty queue.
	 */
	paused: boolean;
	pauseReason?: string;
	pendingCount: number;

	/** Shared trail evidence: configuration binding and fork lineage. */
	configBound?: boolean;
	configRef?: string;
	initialConfigRef?: string;
	activeConfigRef?: string;
	configRevision?: number;
	candidateConfigRef?: string;
	configPolicy?: string;
	forkId?: string;
	forkOf?: string;
	sourceTask?: string;
	sourceAttempt?: string;
	sourceConfigRef?: string;
	sourceConfigRevision?: number;
	sourceBaseSha?: string;
	baseSha?: string;
	delta?: ForkDelta;
	budget?: number;
	branch?: string;
	admissionState?: string;
	pendingConfig?: ConfigChange;
	pendingForkRequests?: number;
	evidence?: string[];
}

/**
 * Mirrors `runs.RunInterruption`: why a run still recorded as in flight was
 * projected as failed. The pid is what was checked; `detail` is the sentence an
 * operator reads.
 */
export interface RunInterruption {
	reason: string;
	pid?: number;
	detail?: string;
}

/** Mirrors `hiveview.RunView`. */
export interface RunSummary {
	traceId: string;
	agentId: string;
	bee: string;
	adapter: string;
	workspace: string;
	taskId?: string;
	/** The literal task text the adapter was handed. */
	body?: string;
	/** Prompt vocabulary the run was launched under. */
	intent?: string;
	/** The model id the launch resolved to, after model_aliases substitution. */
	model?: string;
	/** The config profile that shaped the launch, when one applied. */
	profile?: string;
	state: string;
	summary?: string;
	usage?: Usage;
	/** The upstream session this run continued, when the adapter supports one. */
	providerSessionId?: string;
	runDir: string;
	startedAt: string;
	finishedAt?: string;
	hasEvents: boolean;
	hasSession: boolean;
	/**
	 * Present when an in-flight status record was projected as failed because
	 * its recorded process is gone. The state is `failed` either way; this
	 * field is the reason, so the badge is never a silent failure.
	 */
	interruption?: RunInterruption;
}

/** Mirrors `console.EventsPage`, one page of a run's recorded events. */
export interface RunEventsPage {
	entries: ProtocolEvent[];
	/** An index, not a trace cursor; `0` means the beginning. */
	nextCursor: number;
}

/** Mirrors `hiveview.TaskSummaryView`. */
export interface TaskSummary {
	taskId: string;
	title: string;
	status: string;
	/** The ledger phase — `work`, `closing`, or `merge` — a separate axis from status. */
	phase?: string;
	/** The normalized review policy, so a row can draw its gate without a second read. */
	review?: string;
	bee?: string;
	/**
	 * The task's dispatch waits in the trail's admission queue. It is not a
	 * lifecycle status: `status` stays the true state (usually `ready`), and this
	 * marks the admission axis beside it.
	 */
	pending?: boolean;
}

/** Mirrors `hiveview.TaskRunView`: one adapter run a task produced. */
export interface TaskRun {
	agentId: string;
	bee?: string;
	runDir?: string;
	runStatus?: string;
	startedAt?: string;
	finishedAt?: string;
}

/**
 * Mirrors `hiveview.TaskListItem`, one row on the board.
 *
 * The `can*` flags are the server's answer to "what may the operator do with
 * this row", derived from the ledger's eligibility rules. The page asks the
 * server rather than re-deciding them, because a task's dependencies can change
 * underneath a stale board.
 */
export interface TaskListItem {
	traceId: string;
	taskId: string;
	title: string;
	status: string;
	/**
	 * The ledger phase: `work`, `closing`, or `merge`. Separate from `status` — a
	 * closing card is still planned, running, or failed — and read from the polled
	 * board row like every other badge.
	 */
	phase?: string;
	/** Normalized, so `none` rather than empty. */
	review?: string;
	bee?: string;
	sector?: string;
	/**
	 * The task's dispatch waits in the trail's admission queue. The board group
	 * still comes from `status`, so a deferred task stays in its real column.
	 */
	pendingDispatch?: boolean;
	/** Why the merge gate cannot be approved yet, while a non-merge task is open. */
	approveBlockedReason?: string;
	dependsOn?: string[];
	runCount: number;
	canStart: boolean;
	canRetry: boolean;
	/** The operator may retire this planned or ready task as cancelled or skipped. */
	canCancel: boolean;
	canSkip: boolean;
	canApprove: boolean;
	canReject: boolean;
	canDiscard: boolean;
	canRequestChanges?: boolean;
	reworkTaskId?: string;
	reworkStatus?: string;
	isFinal: boolean;
	/** `isolated` or `root`: where the bee's work is expected to land. */
	proposalWorkspace?: string;
	updatedAt?: string;
	/**
	 * `delivery`, `prTitle`, `prBody`, and `pullRequest` are populated only for a
	 * final task's detail. The board builds rows through the same projection as the
	 * plain trail view, so these never appear on one.
	 */
	delivery?: string;
	prTitle?: string;
	prBody?: string;
	pullRequest?: PullRequest;
}

/** Mirrors `hiveview.TaskDetailView`: a board row plus what only the task knows. */
export interface TaskDetail extends TaskListItem {
	/** The literal task text the bee is handed. */
	body?: string;
	intent?: string;
	/** The bee's own completion summary. */
	summary?: string;
	/** The trail's prose, on a final gate only. */
	traceSummary?: string;
	commit?: string;
	/**
	 * `null`, not `[]`, for a task no run has touched: Go marshals a nil slice as
	 * `null` and this field carries no `omitempty`, so a task planned by a planner
	 * and never dispatched answers with a null. `TraceDetail` says the same about its
	 * own lists, and every page normalises with `?? []`.
	 */
	runs: TaskRun[] | null;
	/** Where the ledger answered from: `jetstream-kv`, or `filesystem`. */
	source: string;
}

/**
 * Mirrors `hiveview.TaskBoardView`. `groups` arrives in lifecycle order from the
 * server, so the board keeps that order rather than sorting statuses itself.
 */
export interface TaskBoard {
	groups: { status: string; tasks: TaskListItem[] }[];
	/** `null` for a colony with no tasks at all, for the same nil-map reason as above. */
	taskCounts: Record<string, number> | null;
	/**
	 * Deferred dispatches awaiting admission across the scanned trails. A trail-level
	 * count, deliberately not folded into `taskCounts`: a pending task keeps the
	 * status it really has.
	 */
	pendingDispatches: number;
}

/** Mirrors `console.CreateTaskRequest`, the body of `POST /api/tasks`. */
export interface CreateTaskRequest {
	traceId?: string;
	taskId?: string;
	title?: string;
	body?: string;
	bee: string;
	sector?: string;
	intent?: string;
	dependsOn?: string[];
	review?: string;
	/** Publish `task.ready` on create, so the dispatcher picks it up at once. */
	autorun?: boolean;
}

/** Mirrors `console.CreateTaskResponse`. */
export interface CreateTaskResult {
	traceId: string;
	taskId: string;
	bee: string;
	autorun: boolean;
	message?: string;
}

/** Mirrors `console.StartTaskResponse`; `taskIds` is empty when one task was named. */
export interface StartTaskResult {
	traceId: string;
	taskIds: string[];
	message?: string;
}

/** Mirrors `console.RetryTaskResponse`. */
export interface RetryTaskResult {
	traceId: string;
	taskId: string;
	message?: string;
}

/** Mirrors `console.CloseTaskRequest`; the server fills a Console default when omitted. */
export interface CloseTaskRequest {
	reason?: string;
}

/** Mirrors `console.CloseTaskResponse`. */
export interface CloseTaskResult {
	traceId: string;
	taskId: string;
	status: string;
	message?: string;
}

/**
 * Mirrors `console.SessionView`, one interactive session.
 *
 * `active` is a separate field rather than a reading of `state`, because the list is a
 * merge of three sources — the colony registry, this process's own sessions, and a scan
 * of `.paseka/runs` — and only the first two can be running. A session launched by
 * `paseka bee chat` in another shell is `state: "active"` with a live PID and no PTY
 * hub here, which is why `active` is what the console branches on.
 */
export interface Session {
	sessionId: string;
	traceId: string;
	agentId: string;
	bee: string;
	/** Decides whether the session can be resumed; the legacy read it and never showed it. */
	adapter?: string;
	workspace: string;
	/** `.paseka/runs/<traceId>/<agentId>` — where the transcript and artifacts land. */
	runDir: string;
	state: string;
	/** Present only while running. `Process.Kill` locally, `SIGTERM` across processes. */
	pid?: number;
	/** The upstream conversation a resume continues; without it there is nothing to resume. */
	providerSessionId?: string;
	/** The session this one continued, on a resume. */
	resumedFrom?: string;
	profile?: string;
	startedAt: string;
	finishedAt?: string;
	active: boolean;
}

/** Mirrors `runs.TranscriptEntry`, one line of `transcript.ndjson`. */
export interface TranscriptEntry {
	at: string;
	/** `user`, `agent`, or `system`. The session path only ever writes `agent` and `system`. */
	role: string;
	content: string;
}

/**
 * Mirrors `console.TranscriptPage`. `nextCursor` is an *entry index*, not a byte offset
 * or an opaque token, so it can be sent straight back as `after`.
 */
export interface TranscriptPage {
	entries: TranscriptEntry[];
	nextCursor: number;
}

/** Mirrors `hiveview.InviteView`, a task waiting for a human to start it. */
export interface Invite {
	inviteId: string;
	traceId: string;
	bee: string;
	intent?: string;
	task: string;
	status: string;
	artifactRef?: string;
	/** Set once an invite has been accepted into a session. */
	sessionId?: string;
	createdAt: string;
	updatedAt: string;
}

/** Mirrors `console.createSessionRequest`. */
export interface CreateSessionRequest {
	bee: string;
	/** The task, templated by the intent. Ignored when `useRawPrompt` is set. */
	body?: string;
	rawPrompt?: string;
	/** Omitted rather than sent blank: the server generates one. */
	traceId?: string;
	intent?: string;
	useRawPrompt?: boolean;
}

/**
 * What a stop actually did, which the two endpoints are not: a session in this process
 * is `Process.Kill`ed, a session in another is `SIGTERM`ed from the colony registry.
 * The legacy discarded this and the operator could not tell a hard kill from a request
 * to exit.
 */
export interface StopSessionResult {
	status: 'stopped' | 'signalled';
}

/** Mirrors the accept response: the invite, and the session it started when it started one. */
export interface AcceptInviteResult {
	inviteId: string;
	traceId: string;
	/** Absent when the invite is accepted but dispatched rather than launched. */
	sessionId?: string;
	session?: Session;
}

/** Mirrors `console.ReviewQueueItem`, one task waiting on a human. */
export interface ReviewQueueItem {
	traceId: string;
	taskId: string;
	title: string;
	/**
	 * The task's lifecycle status. A queue row is always `waiting_review`, but a
	 * finished review read through the task detail carries its real status so the
	 * page can render it read-only instead of guessing.
	 */
	status: string;
	/** The ledger phase; `merge` is the final gate, not `review: final` read as one. */
	phase?: string;
	review: string;
	/** The task body the gate was planned with — the configured merge copy. */
	body?: string;
	summary?: string;
	/** The trail's prose, on a final gate only; also the merge commit body. */
	traceSummary?: string;
	bee?: string;
	sector?: string;
	runCount: number;
	updatedAt?: string;
	isFinal: boolean;
	/** Why approve is disabled: a non-merge task is still incomplete. */
	approveBlockedReason?: string;
	proposalWorkspace?: string;
	/** `local_merge` or `pull_request`; decides whether approving merges or publishes. */
	delivery?: string;
	prTitle?: string;
	prBody?: string;
	pullRequest?: PullRequest;
	canApprove: boolean;
	canReject: boolean;
	canDiscard: boolean;
	/** False while a rework task from an earlier rejection is still in flight. */
	canRequestChanges?: boolean;
	reworkTaskId?: string;
	reworkStatus?: string;
}

/** Mirrors `console.ReviewQueueView`. */
export interface ReviewQueue {
	items: ReviewQueueItem[] | null;
	count: number;
}

/** Mirrors `console.MergeDiffView`: the worktree diff for a trace's final gate. */
export interface MergeDiff {
	traceId: string;
	defaultBranch: string;
	branch: string;
	baseSha: string;
	/** Pins a review to the commit it was read against; a moved head voids it. */
	headSha: string;
	/** Raw `git diff --stat`, parsed for the per-file counts. */
	stat?: string;
	/** Raw `git diff`, cut at the server's byte cap when `truncated` is set. */
	diff?: string;
	truncated?: boolean;
	empty?: boolean;
	/** The trace branch is not on this machine, so there is nothing to show. */
	missingWorktree?: boolean;
	/** Commits the local default branch is behind origin by; merging may conflict. */
	originBehindCount?: number;
	delivery?: string;
	prTitle?: string;
	prBody?: string;
	pullRequest?: PullRequest;
}

/**
 * One line-anchored review note, as `console.ReviewCommentInput` reads it. A
 * single-line comment omits `endLine` and an empty one omits `snippet`, because
 * the bee's rework prompt quotes the range and a zero-width range reads as a typo.
 */
export interface ReviewComment {
	path: string;
	side: 'old' | 'new';
	startLine: number;
	endLine?: number;
	snippet?: string;
	body: string;
}

/** Mirrors `console.ApproveTaskRequest`; only the delivery fields are sent when set. */
export interface ApproveTaskRequest {
	summary?: string;
	mergeMessage?: string;
	prTitle?: string;
	prBody?: string;
	draft?: boolean;
	runHooks?: boolean;
}

/** Mirrors `console.ApproveTaskResponse`. */
export interface ApproveTaskResult {
	traceId: string;
	taskId: string;
	commitSha?: string;
	prUrl?: string;
	prState?: string;
	published?: boolean;
	message?: string;
}

/**
 * Mirrors `console.RejectTaskRequest`. `headSha` pins the rejection to the commit
 * the reviewer read, and `comments` carries the annotated packet the bee is
 * reworked from; a plain rejection sends only the feedback.
 */
export interface RejectTaskRequest {
	feedback: string;
	headSha?: string;
	comments?: ReviewComment[];
}

/** Mirrors `console.RejectTaskResponse`; a rework task is created for the bee. */
export interface RejectTaskResult {
	traceId: string;
	taskId: string;
	reworkTaskId?: string;
	message?: string;
}

/** Mirrors `console.DiscardTaskRequest`. */
export interface DiscardTaskRequest {
	reason?: string;
}

/**
 * Mirrors `console.DiscardTaskResponse`. A discard is terminal: nothing merges,
 * no pull request is published, and no rework task is created.
 */
export interface DiscardTaskResult {
	traceId: string;
	taskId: string;
	message?: string;
}

/**
 * The `scope` query `GET /api/bees` understands. `launchable` is the server's
 * default and the launch picker's shape; `colony` is every bee, script bees
 * included, and is the only scope that carries a last run.
 */
export type BeeScope = 'launchable' | 'colony';

/** Mirrors `console.BeeRunRef`, a bee's most recent headless run. */
export interface BeeRunRef {
	traceId: string;
	agentId: string;
	intent?: string;
	state: string;
	startedAt: string;
	finishedAt?: string;
}

/**
 * Mirrors `console.BeeView`. `GET /api/bees` returns the launchable bees by
 * default — the forms offer only what can be started — and the whole roster
 * under `?scope=colony`, which is what the Bees route reads.
 */
export interface Bee {
	role: string;
	adapter: string;
	promptTemplate: string;
	/** From bee YAML; absent when the bee declares no default sector. */
	sector?: string;
	worktree: boolean;
	/**
	 * `null`, not `[]`, for a bee whose prompt templates yield no intents:
	 * `console.BeeView.Intents` carries no `omitempty`, so Go marshals the nil slice
	 * that `prompts.DiscoverIntents` returns as `null`. Read it through
	 * `beeIntents`, which is the one place that knows.
	 */
	intents: string[] | null;
	defaultIntent?: string;
	/**
	 * Whether the effective adapter supports an interactive session. Absent from
	 * the launch picker, where every row is `true` by construction.
	 */
	interactive?: boolean;
	/**
	 * The newest run this bee ever had, or absent when it has never run one. Only
	 * the colony scope fills it, and it is server-derived on purpose: a client
	 * grouping a recent-run page would report a quiet bee as never-run.
	 */
	lastRun?: BeeRunRef;
}

/** Mirrors `hiveview.WorktreeView`. */
export interface Worktree {
	traceId: string;
	path: string;
	baseSha: string;
	branch?: string;
	createdAt: string;
}

/** Mirrors `hiveview.PullRequestView`. */
export interface PullRequest {
	url?: string;
	number?: number;
	head?: string;
	state?: string;
	draft?: boolean;
}

/** Fields `SignalCard` needs from any SIGNAL/INSIGHT/MUTATION/VERIFICATION feed row. */
export interface SignalSummary {
	createdAt: string;
	traceId: string;
	agentId: string;
	bee?: string;
	/**
	 * Who produced the event when no bee run did: the beekeeper, or the runtime
	 * on a bee's behalf. Without it an operator action reads as an unknown bee.
	 */
	producer?: string;
	payloadKind?: string;
	/** Event type, set on feed rows; absent on the dashboard's insight projection. */
	type?: string;
	summary: string;
	severity?: string;
}

/** Any JSON value; an event payload is author-supplied, so nothing narrower is true. */
export type JsonValue = string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue };

/** Mirrors `protocol.Event`, the raw envelope the feed carries beside its projection. */
export interface ProtocolEvent {
	protocolVersion: string;
	/**
	 * The event's stable identity, minted by the colony where the event was
	 * created. Absent on records written before identities existed, and on the
	 * agent-facing input shape, so a bee never sets it.
	 */
	id?: string;
	traceId: string;
	agentId: string;
	seq: number;
	type: string;
	createdAt: string;
	payload?: JsonValue;
}

/** How a subscription triggers a bee: a dispatched run, or a direct call. */
export type DispatchMode = 'task' | 'direct';

/** Mirrors `colony.TopologyBee`: one bee node with its prompt vocabulary. */
export interface TopologyBee {
	role: string;
	adapter: string;
	intents?: string[];
	defaultIntent?: string;
}

/** Mirrors `colony.TopologyEvent`: one bus event kind an edge references. */
export interface TopologyEvent {
	type: string;
	kind?: string;
	id: string;
}

/** Mirrors `colony.TopologyCondition`: the predicate behind a conditional edge. */
export interface TopologyCondition {
	/** The winning rule's index in the bee's `subscribes` list. */
	ruleIndex: number;
	/** Hash of the declared command, never the command itself. */
	commandHash: string;
	/** `colony` or `trace`; where the predicate reads. */
	workspace: string;
}

/** Mirrors `colony.TopologyEdge`: a subscribe, publish, or invite rule. */
export interface TopologyEdge {
	kind: 'subscribe' | 'publish' | 'invite';
	from: string;
	to?: string;
	dispatch?: DispatchMode;
	/** The bee declared no `subscribes`, so any `task.ready` reaches it. */
	implicit?: boolean;
	/** Prompt vocabulary the invite hands the invited bee. */
	intent?: string;
	match?: Record<string, string>;
	/** An invite chained off another bee's output rather than a fixed role. */
	beeFrom?: string;
	/** The rule declares a condition, so the drawn reaction may be a runtime no-op. */
	conditional?: boolean;
	/** The predicate identity, present exactly when the edge is conditional. */
	condition?: TopologyCondition;
}

/** Mirrors `colony.Topology`, the config-derived EDA projection. */
export interface Topology {
	bees: TopologyBee[];
	events: TopologyEvent[];
	edges: TopologyEdge[];
	/** The same graph as Mermaid, identical to `paseka colony topology`. */
	mermaid?: string;
}

/** Mirrors `hiveview.EventLink`: the resource an event points at, when it names one. */
export interface EventLink {
	kind: string;
	traceId?: string;
	agentId?: string;
	taskId?: string;
	sessionId?: string;
}

/** Mirrors `hiveview.EventFeedItem`. */
export interface EventFeedItem extends SignalSummary {
	id: string;
	type: string;
	taskId?: string;
	/** Present on every feed row; the per-event raw view is this, not a second request. */
	raw: ProtocolEvent;
	/** Unused by the feed today: it names a related resource whose route is still a placeholder. */
	link?: EventLink;
}

/** Mirrors `hiveview.EventFeedPage`, one cursor-paginated page of the feed. */
export interface EventFeedPage {
	items: EventFeedItem[];
	nextCursor?: string;
	hasMore: boolean;
}

/** The four choreographed contracts, in the order the reference documents them. */
export const eventTypes = ['SIGNAL', 'INSIGHT', 'MUTATION', 'VERIFICATION'] as const;
export type EventType = (typeof eventTypes)[number];

/** A feed filter. Every field is optional because the colony-wide feed sets none. */
export interface EventFilters {
	traceId?: string;
	taskId?: string;
	bee?: string;
	type?: string;
	kind?: string;
	severity?: string;
}

/**
 * Mirrors `hiveview.TraceDetailView`; the embedded `TraceSummaryView` fields
 * are flattened into the same object. `tasks`, `runs`, and `recentEvents` are
 * `null` for an empty projection.
 */
export interface TraceDetail extends TraceSummary {
	tasks: TaskSummary[] | null;
	/**
	 * The ledger's phase machine projected onto the trail: `work`, `closing`,
	 * `gate`, or `delivered`. Computed on the server — the browser cannot read the
	 * ledger — and shown beside the run-derived attention flags.
	 */
	stage: string;
	runs: RunSummary[] | null;
	worktree?: Worktree;
	pullRequest?: PullRequest;
	recentEvents: EventFeedItem[] | null;
	config?: ConfigManifest;
	lineage?: ForkLineage;
}

/** Mirrors `runs.ConditionEvaluationSummary`, the aggregate over one trail's condition verdicts. */
export interface ConditionEvaluationSummary {
	total: number;
	run: number;
	skip: number;
	error: number;
	other?: number;
	durationMs: number;
	averageDurationMs: number;
	minDurationMs: number;
	maxDurationMs: number;
	/** `all-skip` or `all-error` when every evaluation reached that verdict. */
	pattern?: string;
}

/** Mirrors `runs.ConditionDecision`, one durable subscription-condition admission decision. */
export interface ConditionDecision {
	schemaVersion: number;
	evaluationId: string;
	evaluatedAt: string;
	traceId: string;
	eventId?: string;
	eventType: string;
	eventKind?: string;
	eventAgentId?: string;
	bee: string;
	ruleIndex: number;
	command: string[];
	commandHash: string;
	configRef?: string;
	configRevision?: number;
	workspace: string;
	timeoutMs: number;
	exitCode: number;
	verdict: string;
	timedOut?: boolean;
	signaled?: boolean;
	signal?: string;
	durationMs: number;
	stdoutTail?: string;
	stderrTail?: string;
	truncated?: boolean;
	onError?: string;
	error?: string;
}

/** Mirrors `runs.MetricsWarning`, the reason a projection is partial. */
export interface ConditionWarning {
	group: string;
	kind: string;
	detail: string;
}

/**
 * Mirrors `runs.ConditionDecisions`, the exact document
 * `paseka inspect conditions --json` prints. The Console reads it directly rather
 * than re-deriving verdicts, so the two surfaces cannot disagree.
 */
export interface ConditionDecisions {
	schemaVersion: number;
	traceId: string;
	observedAt: string;
	summary: ConditionEvaluationSummary;
	decisions: ConditionDecision[];
	coverage: string;
	warnings: ConditionWarning[];
}

/** Mirrors `trailview.Collection`: runnable trails plus pending fork requests. */
export interface TrailCollection {
	trails: TraceSummary[];
	pendingForkRequests: ForkRequest[];
}

/** Mirrors `trailfork.Request`, one durable pending or decided fork request. */
export interface ForkRequest {
	version: number;
	requestId: string;
	state: string;
	origin: string;
	sender?: { traceId?: string; agentId?: string; bee?: string };
	evidence: ForkLineage;
	contentDigest: string;
	validation?: string;
	reason?: string;
	lastError?: string;
	createdAt: string;
	updatedAt: string;
	expiresAt?: string;
	decidedAt?: string;
	decidedBy?: string;
	forkId?: string;
	traceId?: string;
	taskId?: string;
	lineage?: ForkLineage;
}

/** Mirrors `console.TrailConfigApplyRequest`. */
export interface TrailConfigApplyRequest {
	source: string;
	snapshotRef?: string;
	overrides?: { role: string; key: string; value: string }[];
	reason?: string;
	requestId?: string;
	expectedRevision?: number;
	dryRun?: boolean;
}

/** Mirrors `console.TrailConfigApplyResponse`, including the preview diff. */
export interface TrailConfigApplyResult {
	manifest: ConfigManifest;
	change: ConfigChange;
	newConfigRef?: string;
	diff?: string[];
	effectiveDiff?: string[];
	shadowedDiff?: string[];
	remainingWork: { evaluated: boolean; compatible: boolean; checked?: string[]; problems?: string[] };
	dryRun: boolean;
}

/** Mirrors `console.ForkDecision`. */
export interface ForkDecision {
	request: ForkRequest;
	lineage?: ForkLineage;
	created?: boolean;
}

/** Mirrors `hiveview.ArtifactView`, one trail comb file. */
export interface ArtifactView {
	ref: string;
	artifactKind: string;
	title?: string;
	updated?: number;
	producer?: string;
	announced: boolean;
	staged: boolean;
	/** Size on disk. The preview refuses an oversized file, so this makes it legible first. */
	bytes?: number;
	/**
	 * Set on a folded skill-proposal row: the proposed skill's name, and how many
	 * files the bundle holds. One comb row for one proposal, not one per file.
	 */
	skill?: string;
	files?: number;
}

/**
 * Mirrors `hiveview.ArtifactContentView`. The server refuses to inline binary
 * or oversized bodies, so `omitted` replaces both content fields instead of
 * truncating them.
 */
export interface ArtifactContent {
	ref: string;
	content?: string;
	contentHtml?: string;
	omitted?: string;
	/** Size on disk, so an omitted body can say how large it was rather than only that it was too large. */
	bytes?: number;
}

/**
 * Mirrors `hiveview.ProposalPatchView`, one archived proposal record.
 *
 * The archive is what the diff collector returned when a run finished. It is not a
 * strict per-run delta, not a workspace backup, and not proof of the code a Guard
 * approved — which is why the field is `publication` and not `approved`.
 */
export interface ProposalPatchView {
	ref: string;
	traceId: string;
	agentId: string;
	bee?: string;
	mode?: string;
	taskId?: string;
	kind?: string;
	workspace?: string;
	worktreePath?: string;
	baseSha?: string;
	summary?: string;
	sector?: string;
	capturedAt: string;
	/** Body size on disk, so a patch the preview will refuse is legible before opening it. */
	bytes: number;
	/** Best effort: a diff the collector reformatted may not carry every file header. */
	fileCount?: number;
	publication: string;
	publishError?: string;
	hasBody: boolean;
}

/** A record on disk that is not an ordinary listing entry. */
export interface ProposalPatchDiagnostic {
	agentId: string;
	reason: string;
}

export interface ProposalPatchList {
	patches: ProposalPatchView[] | null;
	diagnostics: ProposalPatchDiagnostic[] | null;
}

/** Mirrors `hiveview.ProposalPatchContentView`. */
export interface ProposalPatchContent {
	ref: string;
	agentId: string;
	content?: string;
	/** A truncated preview is never presented as the original patch. */
	truncated?: boolean;
	omitted?: string;
	bytes: number;
	publication?: string;
}

/** Mirrors `hiveview.InsightHighlight`. */
export interface InsightHighlight extends SignalSummary {
	payloadKind: string;
}

export interface NATSStatusView {
	configured: boolean;
	connected: boolean;
	ok: boolean;
	url?: string;
	errors?: string[];
}

/** Mirrors `console.DashboardView` from GET /api/dashboard. `runtime` is `hiveview.RuntimeView`, the same shape as the chrome stream. */
export interface DashboardSummary {
	runtime?: RuntimeStatus;
	nats?: NATSStatusView;
	activeSessions: number;
	activeWorktrees: number;
	taskCounts: Record<string, number>;
	recentTraces: TraceSummary[];
	failedRuns: RunSummary[];
	recentInsights: InsightHighlight[];
}

/** Mirrors `console.CueView` from GET /api/cues. */
export interface Cue {
	id: string;
	description?: string;
	standingTrace?: string;
}

/** Mirrors `console.RunCueResponse` from POST /api/cues/:id/run. */
export interface RunCueResult {
	traceId: string;
	taskId?: string;
	eventType?: string;
	kind?: string;
}

/** Mirrors `console.RunBeeRequest` for POST /api/bees/:role/run. */
export interface RunBeeRequest {
	/** The task, templated by the intent. Ignored when `inlinePrompt` is set. */
	body?: string;
	/** Omitted rather than sent blank: the server generates one. */
	traceId?: string;
	intent?: string;
	/** Exactly what the agent is launched with, skipping the template. */
	inlinePrompt?: string;
}

/**
 * Mirrors `console.RunBeeResponse`. There is no agent id and no output here: the
 * console answers as soon as the run is under way, so `traceId` is the trail the
 * run joins and the run itself is found under Runs.
 */
export interface RunBeeResult {
	traceId: string;
	bee: string;
	message?: string;
}

/** Mirrors `console.EnergyAddResponse` from POST /api/traces/:id/energy/add. */
export interface EnergyAddResult {
	traceId: string;
	amount: number;
	energyBudget: number;
	energyRemaining: number;
	energyAdded: number;
	energyAllocated: number;
	lowEnergy: boolean;
}

/** The export renderers, mirroring `export.Format`. `md` is the CLI's accepted alias for the Markdown renderer. */
export type TraceExportFormat = 'md' | 'html';

/**
 * One optional report slice, mirroring `export.IncludeKind`. The export dialog's
 * checkbox list and the query builder both read from this list, so the console
 * presents exactly what `internal/export` can render.
 */
export type TraceExportInclude =
	| 'usage'
	| 'durations'
	| 'bees'
	| 'colony'
	| 'cues'
	| 'artifacts'
	| 'agent-logs'
	| 'transcript'
	| 'reasoning'
	| 'patches'
	| 'config'
	| 'skills';

export interface TraceExportIncludeOption {
	value: TraceExportInclude;
	label: string;
	description: string;
}

export const traceExportFormats: { value: TraceExportFormat; label: string }[] = [
	{ value: 'html', label: 'HTML' },
	{ value: 'md', label: 'Markdown' }
];

export const traceExportIncludes: TraceExportIncludeOption[] = [
	{ value: 'usage', label: 'LLM usage', description: 'Per-run token counts and their source' },
	{ value: 'durations', label: 'Run durations', description: 'How long each run took' },
	{ value: 'bees', label: 'Bee configs', description: 'The bee role YAML' },
	{ value: 'colony', label: 'Colony config', description: 'The colony.yaml manifest' },
	{ value: 'cues', label: 'Cue definitions', description: 'The signal cues' },
	{ value: 'artifacts', label: 'Trail artifacts', description: 'The reported artifact files' },
	{ value: 'agent-logs', label: 'Agent logs', description: 'The raw event log for each run' },
	{
		value: 'transcript',
		label: 'Conversation',
		description: 'Per-run user and assistant turns with tool calls collapsed to one line'
	},
	{
		value: 'reasoning',
		label: 'Conversation with thinking',
		description: 'The same turns with thinking blocks; implies the Conversation slice'
	},
	{
		value: 'patches',
		label: 'Proposal patches',
		description: 'Archived diff each run proposed, with publication state'
	},
	{
		value: 'config',
		label: 'Trail configuration',
		description: 'Retained configuration versions; private inputs are listed but never inlined'
	},
	{
		value: 'skills',
		label: 'Skills offered',
		description: 'Per-run skills resolved from that run\'s own pinned configuration'
	}
];

/**
 * One setting's effective value and the source that decides it, mirroring
 * `console.ConfigValue`.
 *
 * The source is the whole point of the type. `NATSConfig.EffectiveURL` prefers
 * `PASEKA_NATS_URL` over the home config, so a view showing only the value would
 * report a URL the process does not use, and a form that wrote the file would
 * look successful while changing nothing.
 */
export interface ConfigValue {
	value: string;
	/** Display-ready: `config.yaml`, `colony.yaml`, `default`, `unset`, `env:NAME`, or `flag`. */
	source: string;
}

/** Mirrors `console.ConfigAdapterView`. */
export interface ConfigAdapter {
	name: string;
	binary: ConfigValue;
	apiKeyEnv: ConfigValue;
	/** Whether `apiKeyEnv` resolves right now. The key itself is never sent. */
	apiKeySet: boolean;
	/** Whether `adapters/<name>.yaml` exists, as opposed to every value being a loader default. */
	configured: boolean;
}

/** Mirrors `console.ConfigNotifyView`. */
export interface ConfigNotify {
	category: string;
	mode: string;
}

/**
 * Mirrors `console.ConfigTelegramView`.
 *
 * `present` is separate from `enabled` because `telegram.Load` treats a missing
 * file and `enabled: false` as errors: a settings page has to be able to say the
 * gate is off, which reading it through `Load` would render as a failed read.
 */
export interface ConfigTelegram {
	present: boolean;
	enabled: boolean;
	mode: ConfigValue;
	botTokenSet: boolean;
	botTokenEnv: string;
	allowFrom: number[];
	chatIds: number[];
	consoleBaseUrl?: string;
	/** Empty for an absent gate, so the page does not report modes nobody chose. */
	notify: ConfigNotify[];
}

/** Mirrors `console.ConfigTerminalView`. */
export interface ConfigTerminal {
	terminal: string;
	ghosttyBinary: string;
	configured: boolean;
}

/** Mirrors `console.ConfigProfileView`. */
export interface ConfigProfile {
	selected: ConfigValue;
	colony: string[];
	home: string[];
	layers: { colony: boolean; home: boolean };
}

/** Mirrors `console.ConfigNATSView`. */
export interface ConfigNATS {
	url: ConfigValue;
	/** Committed config, so it stays read-only in the console even though the URL beside it is not. */
	subjectPrefix: ConfigValue;
}

/** Mirrors `console.ConfigView` from GET /api/config. */
export interface ColonyConfig {
	slug: string;
	colonyRoot: string;
	profile: ConfigProfile;
	nats: ConfigNATS;
	adapters: ConfigAdapter[];
	telegram: ConfigTelegram;
	terminal: ConfigTerminal;
}

/**
 * Mirrors `console.SkillRowView`: one skill in the colony store.
 *
 * `state` is the listing's verdict (`ok`, `invalid`, `disabled`) and `reason`
 * carries the verdict's own explanation — the broken rule for an invalid skill,
 * the Beekeeper's decision for a disabled one. `roles` is already resolved by
 * the server: a wildcard or pattern role is named for every skill it actually
 * receives, never as `*`.
 */
export interface SkillRow {
	name: string;
	state: string;
	reason?: string;
	roles: string[];
	description: string;
	/** `hand`, `proposal`, or `nuc`, read from the skill's own metadata. */
	provenance: string;
}

/**
 * Mirrors `console.SkillProposalView`: one `skill.proposed` discovery with the
 * decision its trail records. `reason` is the decision's reason, while
 * `proposedReason` is the evidence the Archivist gave for proposing the skill.
 */
export interface SkillProposal {
	trail: string;
	name: string;
	description?: string;
	proposedReason?: string;
	/** RFC 3339, or empty when the trail record carries no time. */
	proposedAt: string;
	/** `pending`, `installed`, `refused`, `trialled`, or `missing`. */
	state: string;
	reason?: string;
	/** The trail a trial was applied to; `store` for an install. */
	destination?: string;
	decidedAt?: string;
	bundle: string;
	bundleMissing: boolean;
	valid: boolean;
	validation: string[];
}

/** Mirrors `console.SkillProposalDetailView`: the row plus the procedure body. */
export interface SkillProposalDetail extends SkillProposal {
	body: string;
	/** Why the bundle body could not be read; a missing bundle is reported here. */
	bodyError?: string;
}

/**
 * Mirrors `console.SkillsInventoryView` from GET /api/skills. Every list is
 * always an array, so a client can range over it without a nil check.
 */
export interface SkillsInventory {
	store: string;
	skills: SkillRow[];
	/** Store-wide findings that have no row of their own. */
	issues: string[];
	proposals: SkillProposal[];
	/** Unreadable trails and proposal records, reported beside the rows. */
	proposalIssues: string[];
}

/**
 * Mirrors `console.SkillApprovalPlanView` from
 * GET /api/skills/proposals/:trail/:name/plan. The plan comes from the same
 * validated batch path as `paseka skills approve --dry-run`, so the dialog can
 * name the destination, every file, and the working-tree consequence before a
 * human confirms it.
 */
export interface SkillApprovalPlan {
	trail: string;
	name: string;
	/** `store` for an install. */
	destination: string;
	/** The store root, repository-relative. */
	store: string;
	/** The directory the install writes, repository-relative. */
	target: string;
	/** Every path the install would create or replace, repository-relative. */
	files: string[];
	procedureHash: string;
	provenance: Record<string, string>;
	replaced: boolean;
	disabled: boolean;
	disableReason?: string;
	/** What this action does to the working tree, in the server's words. */
	workingTree: string;
}

/** Mirrors `console.SkillDecisionResultView`: the receipt and the refreshed inventory. */
export interface SkillDecisionResult {
	/** The inventory after the action, so the page updates without a second read. */
	inventory: SkillsInventory;
	/** The decided row in its new state. */
	proposal: SkillProposal;
	/** The sentence the console shows as the receipt. */
	message: string;
}
