import type {
	AcceptInviteResult,
	AdapterCLIs,
	ApproveTaskRequest,
	ApproveTaskResult,
	ArtifactContent,
	ArtifactView,
	Bee,
	BeeScope,
	BuildView,
	CloseTaskRequest,
	CloseTaskResult,
	CreateSessionRequest,
	CreateTaskRequest,
	CreateTaskResult,
	Cue,
	ColonyConfig,
	ConditionDecisions,
	DashboardSummary,
	DiscardTaskRequest,
	DiscardTaskResult,
	ConfigManifest,
	EnergyAddResult,
	EventFeedPage,
	EventFilters,
	ForkDecision,
	ForkRequest,
	GitActionResult,
	GitView,
	ProposalPatchContent,
	ProposalPatchList,
	Invite,
	MergeDiff,
	RejectTaskRequest,
	RejectTaskResult,
	RetryTaskResult,
	ReviewQueue,
	RunBeeRequest,
	RunBeeResult,
	RunCueResult,
	RunEventsPage,
	RunSummary,
	RuntimeStatus,
	Session,
	SkillApprovalPlan,
	SkillDecisionResult,
	SkillProposalDetail,
	SkillsInventory,
	StartTaskResult,
	StopSessionResult,
	SystemView,
	TaskBoard,
	TaskDetail,
	Topology,
	TrailCollection,
	TrailConfigApplyRequest,
	TrailConfigApplyResult,
	TraceDetail,
	TraceExportFormat,
	TraceExportInclude,
	TraceSummary,
	TranscriptPage,
	UsageReport
} from '$lib/api/types';

/**
 * Every console endpoint is root-relative: the API has no console base, so a
 * frontend prefix must never reach it.
 */
const apiRoot = '/api';

export class ApiError extends Error {
	constructor(
		message: string,
		readonly status: number
	) {
		super(message);
		this.name = 'ApiError';
	}
}

/**
 * Go's `http.Error` writes a plain-text reason, and the domain errors
 * (`honey reserve not configured`, `before must start with an RFC3339
 * timestamp`) are the whole point of a 400 or a 503 — reporting only the status
 * would throw that away.
 */
async function failureMessage(response: Response, status: number): Promise<string> {
	try {
		const body = (await response.text()).trim();
		if (body !== '') return body.split('\n')[0];
	} catch {
		// A body we cannot read must not mask the status.
	}
	return `request failed: ${status}`;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
	const response = await fetch(`${apiRoot}${path}`, init);
	if (!response.ok) throw new ApiError(await failureMessage(response, response.status), response.status);
	if (response.status === 204) return undefined as T;
	return (await response.json()) as T;
}

export function fetchDashboard(): Promise<DashboardSummary> {
	return request<DashboardSummary>('/dashboard');
}

export function startRuntime(): Promise<RuntimeStatus> {
	return request<RuntimeStatus>('/runtime/start', { method: 'POST' });
}

export function stopRuntime(): Promise<RuntimeStatus> {
	return request<RuntimeStatus>('/runtime/stop', { method: 'POST' });
}

export function listCues(): Promise<Cue[]> {
	return request<Cue[]>('/cues');
}

export function runCue(
	cueId: string,
	body: { text: string; traceId?: string }
): Promise<RunCueResult> {
	return request<RunCueResult>(`/cues/${encodeURIComponent(cueId)}/run`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ text: body.text, traceId: body.traceId ?? '', vars: {} })
	});
}

/**
 * One page of the trail history, newest first. `before` is the cursor the client
 * reads off the last row of the page it holds, so the answer is anchored to a
 * trail rather than to a rank — which is what keeps a page stable while the colony
 * keeps producing new ones. The order is total (activity time, trace id breaking
 * ties), so a boundary walked twice cannot skip or repeat a trail.
 */
export function listTraces(page: { limit?: number; before?: string } = {}): Promise<TraceSummary[]> {
	const query = new URLSearchParams();
	if (page.limit !== undefined) query.set('limit', String(page.limit));
	if (page.before) query.set('before', page.before);
	const suffix = query.size > 0 ? `?${query}` : '';
	return request<TraceSummary[]>(`/traces${suffix}`);
}

/** The cursor that resumes strictly after `trace`; mirrors `hiveview.TraceCursorFor`. */
export function traceCursor(trace: TraceSummary): string {
	return `${trace.lastActivityAt}|${trace.traceId}`;
}

export function getTrace(traceId: string): Promise<TraceDetail> {
	return request<TraceDetail>(`/traces/${encodeURIComponent(traceId)}`);
}

/**
 * The read-only condition decision projection for one trail. It is the same
 * document `paseka inspect conditions --json` prints, served from disk, so the
 * Console and the shell cannot disagree about a verdict, exit, or reason.
 */
export function getTraceConditions(traceId: string): Promise<ConditionDecisions> {
	return request<ConditionDecisions>(`/traces/${encodeURIComponent(traceId)}/conditions`);
}

/** The whole trail collection: runnable trails and pending fork requests. */
export function listTrails(): Promise<TrailCollection> {
	return request<TrailCollection>('/trails');
}

/** One trail's immutable configuration binding and its append-only history. */
export function getTrailConfig(traceId: string): Promise<ConfigManifest> {
	return request<ConfigManifest>(`/traces/${encodeURIComponent(traceId)}/config`);
}

/** Preview or apply a configuration version through the CLI's service. */
export function applyTrailConfig(
	traceId: string,
	body: TrailConfigApplyRequest
): Promise<TrailConfigApplyResult> {
	return request<TrailConfigApplyResult>(`/traces/${encodeURIComponent(traceId)}/config/apply`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});
}

/** Cancel the one pending configuration change, leaving the active one in place. */
export function cancelTrailConfig(
	traceId: string,
	body: { changeId?: string; reason?: string } = {}
): Promise<ConfigManifest> {
	return request<ConfigManifest>(`/traces/${encodeURIComponent(traceId)}/config/cancel`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});
}

/** Runnable forks whose source is this trail. */
export function listForksOf(traceId: string): Promise<TraceSummary[]> {
	return request<TraceSummary[]>(`/traces/${encodeURIComponent(traceId)}/forks`);
}

/** Pending fork requests, optionally for one source and optionally including decided ones. */
export function listForkRequests(
	options: { source?: string; all?: boolean } = {}
): Promise<ForkRequest[]> {
	const query = new URLSearchParams();
	if (options.source) query.set('source', options.source);
	if (options.all) query.set('all', '1');
	const suffix = query.size > 0 ? `?${query}` : '';
	return request<ForkRequest[]>(`/fork-requests${suffix}`);
}

/** Approve, reject, or cancel one fork request. */
export function decideForkRequest(
	requestId: string,
	action: 'approve' | 'reject' | 'cancel',
	reason = ''
): Promise<ForkDecision> {
	return request<ForkDecision>(`/fork-requests/${encodeURIComponent(requestId)}/${action}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ reason })
	});
}

export function listTraceArtifacts(traceId: string): Promise<ArtifactView[]> {
	return request<ArtifactView[]>(`/traces/${encodeURIComponent(traceId)}/artifacts`);
}

/** `ref` selects the content mode of the artifacts endpoint; the list is the no-`ref` form. */
export function getTraceArtifactContent(traceId: string, ref: string): Promise<ArtifactContent> {
	const query = new URLSearchParams({ ref });
	return request<ArtifactContent>(`/traces/${encodeURIComponent(traceId)}/artifacts?${query}`);
}

/** The artifact bytes and the name the server gave the attachment. */
export interface ArtifactDownload {
	blob: Blob;
	filename: string;
}

/**
 * The raw download endpoint answers with the file itself, including the binary
 * and oversized bodies the inline preview omits. It does not go through
 * `request` for the same reason `exportTrace` does not: the body is bytes, not
 * JSON, and the server's `Content-Disposition` names the saved file.
 */
export async function downloadTraceArtifact(
	traceId: string,
	ref: string
): Promise<ArtifactDownload> {
	const query = new URLSearchParams({ ref });
	const response = await fetch(
		`${apiRoot}/traces/${encodeURIComponent(traceId)}/artifacts/download?${query.toString()}`
	);
	if (!response.ok) throw new ApiError(await failureMessage(response, response.status), response.status);
	return {
		blob: await response.blob(),
		filename: attachmentFilename(
			response.headers.get('Content-Disposition'),
			refBasename(ref)
		)
	};
}

/** The last path segment of a comb ref, for a shapeless disposition fallback. */
function refBasename(ref: string): string {
	const parts = ref.split('/').filter(Boolean);
	return parts[parts.length - 1] ?? 'artifact';
}

export function listTraceProposalPatches(traceId: string): Promise<ProposalPatchList> {
	return request<ProposalPatchList>(`/traces/${encodeURIComponent(traceId)}/proposal-patches`);
}

/** `agentId` selects the bounded content read of the proposal-patches endpoint. */
export function getTraceProposalPatchContent(
	traceId: string,
	agentId: string
): Promise<ProposalPatchContent> {
	const query = new URLSearchParams({ agentId });
	return request<ProposalPatchContent>(
		`/traces/${encodeURIComponent(traceId)}/proposal-patches?${query}`
	);
}

export function addTraceEnergy(traceId: string, amount: number): Promise<EnergyAddResult> {
	return request<EnergyAddResult>(`/traces/${encodeURIComponent(traceId)}/energy/add`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ amount })
	});
}

/** The report bytes and the name the server gave them. */
export interface TraceExportDownload {
	blob: Blob;
	filename: string;
}

/**
 * The export endpoint answers with a file, not JSON, so it does not go through
 * `request`. The include list is appended one value at a time — the server parses
 * the repeated form the CLI's `--include` flag also offers — and the name comes
 * from the response's `Content-Disposition`, which is the same
 * `paseka-export-<slug>-<traceId>.<ext>` `paseka export` writes.
 */
export async function exportTrace(
	traceId: string,
	options: { format: TraceExportFormat; include?: TraceExportInclude[] }
): Promise<TraceExportDownload> {
	const query = new URLSearchParams({ format: options.format });
	for (const include of options.include ?? []) query.append('include', include);
	const response = await fetch(
		`${apiRoot}/traces/${encodeURIComponent(traceId)}/export?${query.toString()}`
	);
	if (!response.ok) throw new ApiError(await failureMessage(response, response.status), response.status);
	return {
		blob: await response.blob(),
		filename: attachmentFilename(
			response.headers.get('Content-Disposition'),
			`paseka-export-${traceId}.${options.format}`
		)
	};
}

/**
 * Reads `filename="…"` out of a `Content-Disposition`. The server quotes the
 * name, so a plain RFC 5987 `filename*=UTF-8''…` is not expected here; when the
 * header is absent or shapeless the caller's fallback stands.
 */
export function attachmentFilename(disposition: string | null, fallback: string): string {
	if (!disposition) return fallback;
	const match = /filename="([^"]+)"/.exec(disposition);
	return match?.[1] ?? fallback;
}

/**
 * The colony clone against origin, without contacting the remote: the checked
 * out branch, its divergence from the last fetch, the unpublished commits, the
 * colony-managed worktrees, and the local branches.
 */
export function getGit(): Promise<GitView> {
	return request<GitView>('/git');
}

/** Updates remote-tracking refs only; the working tree is untouched. */
export function gitFetch(): Promise<GitActionResult> {
	return request<GitActionResult>('/git/fetch', { method: 'POST' });
}

/** Publishes the default branch. The server never passes `--force`. */
export function gitPush(runHooks: boolean): Promise<GitActionResult> {
	return request<GitActionResult>('/git/push', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ runHooks })
	});
}

/**
 * Fast-forward only, and a backup for when the inbound webhook sidecar did not
 * update this clone. The server refuses it while live bees sit on the colony
 * root, so a refusal is a 409 carrying the reason.
 */
export function gitPull(): Promise<GitActionResult> {
	return request<GitActionResult>('/git/pull', { method: 'POST' });
}

/** One request for every name; the answer reports each name separately. */
export function gitDeleteBranches(names: string[]): Promise<GitActionResult> {
	return request<GitActionResult>('/git/branches/delete', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ names })
	});
}

/** Drops checkouts under `.paseka/worktrees` that no trail claims any more. */
export function gitPruneWorktrees(): Promise<GitActionResult> {
	return request<GitActionResult>('/git/worktrees/prune', { method: 'POST' });
}

/**
 * Which Paseka is answering. It is a build fact rather than a colony one, so it
 * changes only when the binary does — the console fetches it once and reads the
 * store, and a report that has to name a build takes it from here.
 */
export function getVersion(): Promise<BuildView> {
	return request<BuildView>('/version');
}

/**
 * The observe-only host snapshot behind `GET /api/system`: the same identity
 * and metrics the topbar's Host plaque carries, plus the capped process list
 * the plaque leaves out. The server answers 200 with an `error` string when
 * part of the snapshot failed, so the page shows what it got and says what it
 * did not get.
 */
export function getSystem(): Promise<SystemView> {
	return request<SystemView>('/system');
}

/**
 * The Agent CLIs block: whether each CLI adapter's binary is on this box, where
 * it resolved, and what version it reports.
 *
 * The server caches the probe and re-runs it only when asked, so the ordinary
 * read costs nothing after the first one — which is why the block's accordion
 * can fetch it lazily and a Refresh has to be explicit. `refresh` drops that
 * cache, so a CLI installed since the first read is picked up.
 */
export function getAdapterCLIs(refresh = false): Promise<AdapterCLIs> {
	return request<AdapterCLIs>(`/system/adapters${refresh ? '?refresh=1' : ''}`);
}

/** One page of the event feed. The server defaults to 50 rows and caps at 200. */
const eventFeedPageLimit = 50;

/**
 * The colony-wide event feed, or one trail's when `filters.traceId` is set. An
 * `after` cursor pages strictly older, so `loadMore` appends without repeating
 * or skipping an event.
 */
export function listEvents(filters: EventFilters = {}, after?: string): Promise<EventFeedPage> {
	const query = new URLSearchParams();
	// An empty filter is not a filter: the server matches a blank field against
	// everything, but sending it would make the request say something it does not mean.
	if (filters.traceId) query.set('traceId', filters.traceId);
	if (filters.taskId) query.set('taskId', filters.taskId);
	if (filters.bee) query.set('bee', filters.bee);
	if (filters.type) query.set('type', filters.type);
	if (filters.kind) query.set('kind', filters.kind);
	if (filters.severity) query.set('severity', filters.severity);
	query.set('limit', String(eventFeedPageLimit));
	if (after) query.set('after', after);
	return request<EventFeedPage>(`/events?${query.toString()}`);
}

/**
 * The colony's effective configuration: NATS, the profile, every adapter's
 * machine-local settings, the Telegram gate's push modes, and the attach
 * terminal — each value carrying the source that decides it.
 *
 * Credentials are references, not values: an adapter arrives as the name of the
 * variable it reads plus whether that variable resolves, and the gate as
 * `botTokenSet`. The key itself is never sent, because the credential model
 * stores a reference and reads the environment at call time.
 *
 * This is configuration, not liveness. Whether NATS is connected belongs to the
 * topbar's chrome stream and the one dashboard poll, so this page reads that
 * store rather than asking the server a second time.
 */
export function getConfig(): Promise<ColonyConfig> {
	return request<ColonyConfig>('/config');
}

/**
 * The config-derived EDA topology: bees, the event kinds their rules reference,
 * the edges between them, and the same graph as Mermaid. Built from bee YAML and
 * colony `auto_invites` on the filesystem, so it answers with NATS and the hive
 * runtime down.
 */
export function getTopology(): Promise<Topology> {
	return request<Topology>('/colony/topology');
}

/** Recent headless adapter runs, newest first. Each row carries the whole run view. */
export function listRuns(): Promise<RunSummary[]> {
	return request<RunSummary[]>('/runs');
}

/** One run by its trail and agent ids, for a run too old to be in the recent list. */
export function getRun(traceId: string, agentId: string): Promise<RunSummary> {
	return request<RunSummary>(`/runs/${encodeURIComponent(traceId)}/${encodeURIComponent(agentId)}`);
}

/**
 * The colony-wide usage report for one local date range.
 *
 * `since` is inclusive and `until` exclusive, both local midnights in
 * `timezone`; the server caps the range and answers an invalid one with a
 * plain-text 400. Each filter axis is appended one value at a time, which is the
 * repeated form the endpoint parses; an empty list sends nothing. This is a
 * history read, not a live stream: callers refresh it explicitly rather than
 * polling it.
 */
export function fetchUsage(query: {
	since: string;
	until: string;
	timezone: string;
	/**
	 * Bypass the server's short-lived scan cache. The Usage page's refresh
	 * control sends this; a range or filter read does not, so a history view
	 * does not walk every run directory on every change.
	 */
	refresh?: boolean;
	adapter?: string[];
	model?: string[];
	bee?: string[];
	purpose?: string[];
}): Promise<UsageReport> {
	const params = new URLSearchParams({
		since: query.since,
		until: query.until,
		timezone: query.timezone
	});
	if (query.refresh) params.set('refresh', '1');
	for (const axis of ['adapter', 'model', 'bee', 'purpose'] as const) {
		for (const value of query[axis] ?? []) params.append(axis, value);
	}
	return request<UsageReport>(`/usage?${params.toString()}`);
}

/**
 * The events a run recorded, oldest first. `after` is an index into that sequence
 * rather than a trace cursor, so paging is append-only and cannot skip a repeat.
 */
export function listRunEvents(
	traceId: string,
	agentId: string,
	after?: number
): Promise<RunEventsPage> {
	const suffix = after === undefined ? '' : `?after=${after}`;
	return request<RunEventsPage>(
		`/runs/${encodeURIComponent(traceId)}/${encodeURIComponent(agentId)}/events${suffix}`
	);
}

/**
 * The colony-wide task board. One bodiless read, grouped by status in lifecycle
 * order by the server: the order encodes the pipeline, so the client does not
 * re-sort it.
 */
export function listTasks(): Promise<TaskBoard> {
	return request<TaskBoard>('/tasks');
}

/** A task is addressed by both ids, so a task id alone is not a URL. */
export function getTask(traceId: string, taskId: string): Promise<TaskDetail> {
	return request<TaskDetail>(`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}`);
}

function post<T>(path: string, body?: unknown): Promise<T> {
	return request<T>(path, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body ?? {})
	});
}

export function createTask(task: CreateTaskRequest): Promise<CreateTaskResult> {
	return post<CreateTaskResult>('/tasks', task);
}

export function startTask(traceId: string, taskId: string): Promise<StartTaskResult> {
	return post<StartTaskResult>(
		`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}/start`
	);
}

export function retryTask(traceId: string, taskId: string): Promise<RetryTaskResult> {
	return post<RetryTaskResult>(
		`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}/retry`
	);
}

/** Retire a planned or ready task the operator decided not to run. */
export function cancelTask(
	traceId: string,
	taskId: string,
	close: CloseTaskRequest = {}
): Promise<CloseTaskResult> {
	return post<CloseTaskResult>(
		`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}/cancel`,
		close
	);
}

/** Retire a planned or ready task that another allocation deliberately supersedes. */
export function skipTask(
	traceId: string,
	taskId: string,
	close: CloseTaskRequest = {}
): Promise<CloseTaskResult> {
	return post<CloseTaskResult>(
		`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}/skip`,
		close
	);
}

export function approveTask(
	traceId: string,
	taskId: string,
	review: ApproveTaskRequest
): Promise<ApproveTaskResult> {
	return post<ApproveTaskResult>(
		`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}/approve`,
		review
	);
}

export function rejectTask(
	traceId: string,
	taskId: string,
	review: RejectTaskRequest
): Promise<RejectTaskResult> {
	return post<RejectTaskResult>(
		`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}/reject`,
		review
	);
}

/**
 * Close a review-gated task without merging and without requesting rework —
 * the terminal, "not doing this" outcome. The worktree is left in place.
 */
export function discardTask(
	traceId: string,
	taskId: string,
	review: DiscardTaskRequest
): Promise<DiscardTaskResult> {
	return post<DiscardTaskResult>(
		`/traces/${encodeURIComponent(traceId)}/tasks/${encodeURIComponent(taskId)}/discard`,
		review
	);
}

/**
 * The tasks waiting on a human, colony-wide. `count` is the server's own figure
 * and can exceed the items it chose to send, so it is what a tab badge shows.
 */
export function listReviews(): Promise<ReviewQueue> {
	return request<ReviewQueue>('/review-queue');
}

/**
 * The accumulated worktree diff for a trail's merge gate. Trace-scoped rather than
 * task-scoped: the branch is the trail's, and several final-gate tasks can look at
 * the same one.
 */
export function getMergeDiff(traceId: string): Promise<MergeDiff> {
	return request<MergeDiff>(`/traces/${encodeURIComponent(traceId)}/merge-diff`);
}

/**
 * The interactive bees: role, adapter, and the intents its prompt templates
 * declare. The launch and create forms build their intent list from this, so a
 * bee that adds an intent needs no console change.
 *
 * The default scope is the launch picker, which is why a script bee never
 * appears here: it cannot be started as a session, so offering it would be a
 * dead end in a form. `colony` is the whole roster, script bees included, and is
 * what the Bees route reads.
 */
export function listBees(scope?: BeeScope): Promise<Bee[]> {
	if (scope === undefined) return request<Bee[]>('/bees');
	return request<Bee[]>(`/bees?scope=${encodeURIComponent(scope)}`);
}

/**
 * One headless run of one bee, the way `paseka bee run` does it: the console
 * dispatches the adapter itself rather than publishing a signal for a runtime
 * that may not be running. The answer is the trail the run joins, not its output
 * — a run lasts as long as the agent takes, and the Runs list is where it is
 * watched. Only the fields the form filled are sent, because a present-but-empty
 * trace id is not the same as an absent one, where absent means "generate one".
 */
export function runBee(role: string, body: RunBeeRequest): Promise<RunBeeResult> {
	return post<RunBeeResult>(`/bees/${encodeURIComponent(role)}/run`, body);
}

/**
 * Every session the colony knows about, newest activity first: the live registry,
 * this process's own sessions, and a scan of `.paseka/runs`. One request rather
 * than a list plus a detail per row, because a run's identity is already on it.
 */
export function listSessions(): Promise<Session[]> {
	return request<Session[]>('/sessions');
}

export function getSession(sessionId: string): Promise<Session> {
	return request<Session>(`/sessions/${encodeURIComponent(sessionId)}`);
}

/** A slice of the transcript from `after`, which is an entry index. */
export function getSessionTranscript(sessionId: string, after: number): Promise<TranscriptPage> {
	return request<TranscriptPage>(
		`/sessions/${encodeURIComponent(sessionId)}/transcript?after=${after}`
	);
}

/**
 * Start a session. The form sends only the fields the operator filled: the server
 * treats a present-but-blank trace id differently from an absent one, where absent
 * means "generate one".
 */
export function createSession(session: CreateSessionRequest): Promise<Session> {
	return post<Session>('/sessions', session);
}

export function stopSession(sessionId: string): Promise<StopSessionResult> {
	return post<StopSessionResult>(`/sessions/${encodeURIComponent(sessionId)}/stop`, {});
}

/** Continue a finished session in a *new* one; the result is the new session. */
export function resumeSession(sessionId: string, body: string): Promise<Session> {
	return post<Session>(`/sessions/${encodeURIComponent(sessionId)}/resume`, { body });
}

/** Pending invites, which are tasks waiting for a human to start them. */
export function listInvites(): Promise<Invite[]> {
	return request<Invite[]>('/invites');
}

/** Starts a session when the invite names one, so the caller can go straight to it. */
export function acceptInvite(inviteId: string): Promise<AcceptInviteResult> {
	return post<AcceptInviteResult>(`/invites/${encodeURIComponent(inviteId)}/accept`, {});
}

export function rejectInvite(inviteId: string): Promise<Invite> {
	return post<Invite>(`/invites/${encodeURIComponent(inviteId)}/reject`, {});
}

/**
 * The colony skill store and every proposal the trails hold, read together.
 *
 * The inventory half is the server's shared `skills.BuildInventory` — the same
 * read `paseka skills list` makes — so the console cannot disagree with the
 * shell about a skill's state, the roles that carry it, or its provenance. The
 * proposals half is the trails' discovery and decision data; an unreadable trail
 * arrives on `proposalIssues` rather than vanishing.
 */
export function getSkills(): Promise<SkillsInventory> {
	return request<SkillsInventory>('/skills');
}

/**
 * One proposal opened read-only: its row, the `SKILL.md` body, and — when the
 * bundle cannot be read — the reason it could not be. A missing bundle is a
 * proposal state, so it arrives on `bodyError` rather than as a failed request.
 */
export function getSkillProposal(trail: string, name: string): Promise<SkillProposalDetail> {
	return request<SkillProposalDetail>(
		`/skills/proposals/${encodeURIComponent(trail)}/${encodeURIComponent(name)}`
	);
}

function skillProposalPath(trail: string, name: string, action: string): string {
	return `/skills/proposals/${encodeURIComponent(trail)}/${encodeURIComponent(name)}/${action}`;
}

/**
 * The install plan for one proposal. It is the server's dry run of the same
 * validated batch the shell command uses, so what the confirmation shows is what
 * the real action would write.
 */
export function getSkillApprovalPlan(trail: string, name: string): Promise<SkillApprovalPlan> {
	return request<SkillApprovalPlan>(skillProposalPath(trail, name, 'plan'));
}

/** Install one proposal into the store; the request carries no skill body. */
export function approveSkillProposal(
	trail: string,
	name: string
): Promise<SkillDecisionResult> {
	return post<SkillDecisionResult>(skillProposalPath(trail, name, 'approve'));
}

/** Record a refusal for one proposal, with the optional reason. */
export function rejectSkillProposal(
	trail: string,
	name: string,
	reason: string
): Promise<SkillDecisionResult> {
	return post<SkillDecisionResult>(skillProposalPath(trail, name, 'reject'), { reason });
}
