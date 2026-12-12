import type {
	AdapterCLI,
	AdapterCLIs,
	ArtifactView,
	Bee,
	BuildView,
	ColonyConfig,
	ConfigAdapter,
	ConfigManifest,
	ConditionDecision,
	ConditionDecisions,
	DashboardSummary,
	EventFeedItem,
	EventFeedPage,
	ForkLineage,
	ForkRequest,
	GitBranch,
	GitCommit,
	GitView,
	GitWorktree,
	InsightHighlight,
	ProposalPatchList,
	ProposalPatchView,
	ProtocolEvent,
	MergeDiff,
	ReviewQueue,
	ReviewQueueItem,
	RunSummary,
	SystemProcess,
	SystemView,
	TaskBoard,
	TaskDetail,
	TaskListItem,
	Topology,
	TraceDetail,
	Invite,
	Session,
	SkillApprovalPlan,
	SkillDecisionResult,
	SkillProposal,
	SkillRow,
	SkillsInventory,
	TrailCollection,
	TrailConfigApplyResult,
	TraceSummary,
	TranscriptEntry,
	UsageAxisEntry,
	UsageAxes,
	UsageDay,
	UsageReport,
	UsageTokens,
	UsageTrailEntry,
	UsageTrailRanking
} from '$lib/api/types';

export function traceSummary(overrides: Partial<TraceSummary> = {}): TraceSummary {
	return {
		traceId: 'trace-01a0bd6963faa14f',
		title: 'Refactor the adapter seam',
		summary: 'Move adapter construction behind one interface.',
		lastActivityAt: '2026-09-25T18:04:22Z',
		runCount: 4,
		taskCount: 2,
		eventCount: 17,
		bees: ['builder'],
		hasFailures: false,
		hasActive: true,
		// The current attention input: no open failure by default, so a fixture that
		// sets `hasFailures` is a healed trail until it also sets this.
		openFailures: 0,
		// The record-integrity axis is quiet by default; a fixture opts into a
		// conflicting or incomplete pair explicitly.
		recordProblem: false,
		// A trail that is admitting work with an empty queue: the defaults every
		// fixture starts from, so a test opts into a pause explicitly.
		paused: false,
		pendingCount: 0,
		...overrides
	};
}

export function runSummary(overrides: Partial<RunSummary> = {}): RunSummary {
	return {
		traceId: 'trace-01a0bd6963faa14f',
		agentId: 'run-01',
		bee: 'builder',
		adapter: 'opencode',
		model: 'opencode/space-bunny-free',
		profile: 'opencode',
		workspace: '.paseka/worktrees/trace-01a0bd6963faa14f',
		taskId: 'task-01',
		state: 'failed',
		runDir: '.paseka/runs/trace-01a0bd6963faa14f/run-01',
		startedAt: '2026-09-25T18:00:00Z',
		finishedAt: '2026-09-25T18:02:00Z',
		hasEvents: true,
		hasSession: false,
		...overrides
	};
}

export function insightHighlight(overrides: Partial<InsightHighlight> = {}): InsightHighlight {
	return {
		createdAt: '2026-09-25T18:03:00Z',
		traceId: 'trace-01a0bd6963faa14f',
		agentId: 'run-01',
		bee: 'builder',
		payloadKind: 'INSIGHT',
		summary: 'The seam is now the only place that knows about providers.',
		...overrides
	};
}

export function dashboardSummary(overrides: Partial<DashboardSummary> = {}): DashboardSummary {
	return {
		runtime: { status: 'running', alive: true, slug: 'paseka' },
		nats: { configured: true, connected: true, ok: true, url: 'nats://127.0.0.1:4222' },
		activeSessions: 1,
		activeWorktrees: 2,
		taskCounts: { done: 3, running: 1 },
		recentTraces: [traceSummary()],
		failedRuns: [runSummary()],
		recentInsights: [insightHighlight()],
		...overrides
	};
}

export function artifactView(overrides: Partial<ArtifactView> = {}): ArtifactView {
	return {
		ref: '.paseka/runs/trace-01a0bd6963faa14f/artifacts/notes.md',
		artifactKind: 'note',
		title: 'Adapter seam notes',
		producer: 'run-01',
		announced: true,
		staged: false,
		// A real comb file in this colony is a few KiB; the size is what the trail's
		// artifact list now prints and what makes an omitted body legible.
		bytes: 3381,
		...overrides
	};
}

export function proposalPatch(overrides: Partial<ProposalPatchView> = {}): ProposalPatchView {
	return {
		ref: '.paseka/runs/trace-01a0bd6963faa14f/proposals/01a0bd6963faa150.patch',
		traceId: 'trace-01a0bd6963faa14f',
		agentId: '01a0bd6963faa150',
		bee: 'builder',
		mode: 'afk',
		taskId: 'task-1',
		kind: 'code.proposal.isolated',
		workspace: 'isolated',
		baseSha: '9f2c1ab',
		summary: 'add the export flag',
		capturedAt: '2026-01-09T10:15:00Z',
		bytes: 4213,
		fileCount: 2,
		publication: 'published',
		hasBody: true,
		...overrides
	};
}

export function proposalPatchList(overrides: Partial<ProposalPatchList> = {}): ProposalPatchList {
	return {
		patches: [proposalPatch()],
		diagnostics: [],
		...overrides
	};
}

export function traceDetail(overrides: Partial<TraceDetail> = {}): TraceDetail {
	return {
		...traceSummary({
			energyBudget: 12,
			energyRemaining: 8,
			energyAllocated: 12
		}),
		stage: 'work',
		tasks: [
			{ taskId: 'task-a1', title: 'Introduce the Adapter interface', status: 'completed', phase: 'work', bee: 'builder' },
			{ taskId: 'task-b2', title: 'Guard the seam', status: 'waiting_review', phase: 'work', bee: 'guard' }
		],
		runs: [
			runSummary({ agentId: 'run-04', bee: 'builder', state: 'running' }),
			runSummary({
				agentId: 'run-03',
				bee: 'guard',
				state: 'failed',
				finishedAt: '2026-09-25T18:02:00Z',
				usage: { inputTokens: 1200, outputTokens: 340, cacheReadTokens: 800 }
			})
		],
		worktree: {
			traceId: 'trace-01a0bd6963faa14f',
			path: '.paseka/worktrees/trace-01a0bd6963faa14f',
			baseSha: '03cd2afb188522ea31ae662dc9d7300883a7f531',
			branch: 'paseka/trace-01a0bd6963faa14f',
			createdAt: '2026-09-25T17:38:00Z'
		},
		recentEvents: Array.from({ length: 12 }, (_, index) =>
			eventFeedItem({
				id: `event-${index}`,
				summary: `Event number ${index}`,
				createdAt: '2026-09-25T18:04:22Z'
			})
		),
		...overrides
	};
}

export function conditionDecision(overrides: Partial<ConditionDecision> = {}): ConditionDecision {
	return {
		schemaVersion: 1,
		evaluationId: 'cond-skip-1',
		evaluatedAt: '2026-09-25T18:03:30Z',
		traceId: 'trace-01a0bd6963faa14f',
		eventId: 'evt-01',
		eventType: 'MUTATION',
		eventKind: 'code.proposal.isolated',
		eventAgentId: 'run-03',
		bee: 'presenter',
		ruleIndex: 1,
		command: ['sh', '.paseka/conditions/diff-large.sh'],
		commandHash: 'sha256:abc123',
		configRef: 'sha256:active',
		configRevision: 2,
		workspace: 'trace',
		timeoutMs: 10000,
		exitCode: 1,
		verdict: 'skip',
		durationMs: 42,
		stderrTail: 'diff is 120 lines, below the 20000-line threshold\n',
		onError: 'run',
		...overrides
	};
}

export function conditionDecisions(overrides: Partial<ConditionDecisions> = {}): ConditionDecisions {
	const decisions = overrides.decisions ?? [];
	return {
		schemaVersion: 1,
		traceId: 'trace-01a0bd6963faa14f',
		observedAt: '2026-09-25T18:05:00Z',
		summary: {
			total: decisions.length,
			run: decisions.filter((decision) => decision.verdict === 'run').length,
			skip: decisions.filter((decision) => decision.verdict === 'skip').length,
			error: decisions.filter((decision) => decision.verdict === 'error').length,
			durationMs: decisions.reduce((total, decision) => total + decision.durationMs, 0),
			averageDurationMs:
				decisions.length === 0
					? 0
					: decisions.reduce((total, decision) => total + decision.durationMs, 0) /
						decisions.length,
			minDurationMs: decisions.length === 0 ? 0 : Math.min(...decisions.map((d) => d.durationMs)),
			maxDurationMs: decisions.length === 0 ? 0 : Math.max(...decisions.map((d) => d.durationMs))
		},
		decisions,
		coverage: decisions.length === 0 ? 'absent' : 'complete',
		warnings: [],
		...overrides
	};
}

export function configManifest(overrides: Partial<ConfigManifest> = {}): ConfigManifest {
	return {
		version: 1,
		traceId: 'trace-01a0bd6963faa14f',
		initialConfigRef: 'sha256:initial',
		activeConfigRef: 'sha256:active',
		configRevision: 2,
		policy: 'editable',
		createdAt: '2026-09-25T17:38:00Z',
		updatedAt: '2026-09-25T18:04:00Z',
		snapshots: [
			{ configRef: 'sha256:initial', path: 'snapshots/sha256:initial', source: 'colony', files: 4 },
			{ configRef: 'sha256:active', path: 'snapshots/sha256:active', source: 'colony', files: 5 }
		],
		history: [
			{
				revision: 1,
				initialConfigRef: 'sha256:initial',
				activeConfigRef: 'sha256:initial',
				source: 'colony',
				changeId: 'change-initial',
				actor: 'runtime',
				outcome: 'applied',
				createdAt: '2026-09-25T17:38:00Z'
			},
			{
				revision: 2,
				initialConfigRef: 'sha256:initial',
				activeConfigRef: 'sha256:active',
				source: 'colony',
				changeId: 'change-second',
				actor: 'console',
				reason: 'adopt the new colony config',
				expectedRevision: 1,
				outcome: 'applied',
				createdAt: '2026-09-25T18:04:00Z'
			}
		],
		...overrides
	};
}

export function trailConfigApplyResult(
	overrides: Partial<TrailConfigApplyResult> = {}
): TrailConfigApplyResult {
	return {
		manifest: configManifest({ configRevision: 3, activeConfigRef: 'sha256:candidate' }),
		change: {
			revision: 3,
			initialConfigRef: 'sha256:initial',
			activeConfigRef: 'sha256:candidate',
			source: 'colony',
			changeId: 'change-preview',
			actor: 'console',
			reason: 'preview',
			expectedRevision: 2,
			outcome: 'applied',
			createdAt: '2026-09-25T18:10:00Z'
		},
		newConfigRef: 'sha256:candidate',
		diff: ['M .paseka/bees/scout.yaml'],
		effectiveDiff: ['scout.model: old -> new'],
		shadowedDiff: [],
		remainingWork: { evaluated: true, compatible: true },
		dryRun: false,
		...overrides
	};
}

export function forkLineage(overrides: Partial<ForkLineage> = {}): ForkLineage {
	return {
		version: 1,
		forkId: 'fork-01a0bd6963faa150',
		traceId: 'trace-fork-01a0bd6963faa150',
		sourceTrace: 'trace-01a0bd6963faa14f',
		sourceTask: 'task-b2',
		sourceAttempt: 'attempt-1',
		sourceBaseSha: 'aaaa1111',
		baseSha: 'aaaa1111',
		sourceConfigRef: 'sha256:source',
		sourceRevision: 2,
		configRef: 'sha256:candidate',
		policy: 'pinned',
		delta: {
			form: 'patch',
			patch: '.paseka/runs/trace-01a0bd6963faa14f/proposals/run-01.patch',
			proposalKind: 'code.proposal.isolated',
			publication: 'published',
			effectiveDiff: ['guard.model: old -> new'],
			rawDiff: ['M .paseka/bees/guard.yaml']
		},
		budget: 6,
		state: 'runnable',
		workspace: '/colony/.paseka/worktrees/trace-fork-01a0bd6963faa150',
		branch: 'paseka/trace-fork-01a0bd6963faa150',
		task: {
			taskId: 'task-fork-1',
			sourceTaskId: 'task-b2',
			sourceTaskDigest: 'sha256:task',
			title: 'Try the stricter guard'
		},
		limitations: ['colony configuration is frozen at the source revision'],
		createdAt: '2026-09-25T18:20:00Z',
		...overrides
	};
}

export function forkRequest(overrides: Partial<ForkRequest> = {}): ForkRequest {
	const evidence = forkLineage();
	return {
		version: 1,
		requestId: 'req-01a0bd6963faa160',
		state: 'pending',
		origin: 'agent',
		sender: { traceId: evidence.sourceTrace, agentId: 'run-01', bee: 'builder' },
		evidence,
		contentDigest: 'digest-1',
		validation: 'ok',
		createdAt: '2026-09-25T18:20:00Z',
		updatedAt: '2026-09-25T18:20:00Z',
		expiresAt: '2026-09-26T18:20:00Z',
		...overrides
	};
}

export function trailCollection(overrides: Partial<TrailCollection> = {}): TrailCollection {
	return {
		trails: [
			traceSummary({
				traceId: 'trace-fork-01a0bd6963faa150',
				title: 'Try the stricter guard',
				forkOf: 'trace-01a0bd6963faa14f',
				forkId: 'fork-01a0bd6963faa150',
				configPolicy: 'pinned',
				admissionState: 'runnable',
				sourceTask: 'task-b2',
				delta: { form: 'patch' },
				budget: 6
			})
		],
		pendingForkRequests: [forkRequest()],
		...overrides
	};
}

export function eventFeedItem(overrides: Partial<EventFeedItem> = {}): EventFeedItem {
	const item: EventFeedItem = {
		id: '2026-09-25T18:04:22Z|trace-01a0bd6963faa14f|run-01|7',
		createdAt: '2026-09-25T18:04:22Z',
		traceId: 'trace-01a0bd6963faa14f',
		agentId: 'run-01',
		bee: 'builder',
		type: 'INSIGHT',
		payloadKind: 'seam.note',
		taskId: 'task-b2',
		severity: 'warning',
		summary: 'The cursor adapter still reaches for the provider registry directly.',
		raw: {
			protocolVersion: '1',
			traceId: 'trace-01a0bd6963faa14f',
			agentId: 'run-01',
			seq: 7,
			type: 'INSIGHT',
			createdAt: '2026-09-25T18:04:22Z',
			payload: { kind: 'seam.note', severity: 'warning' }
		},
		...overrides
	};
	return item;
}

export function eventFeedPage(
	items: EventFeedItem[] = [eventFeedItem()],
	overrides: Partial<EventFeedPage> = {}
): EventFeedPage {
	return { items, hasMore: false, ...overrides };
}

export function gitCommit(overrides: Partial<GitCommit> = {}): GitCommit {
	return {
		sha: '02453e88445ce591e01200c507bce35bc5071656',
		subject: 'feat(console): migrate the traces list and trail detail to /next',
		...overrides
	};
}

export function gitWorktree(overrides: Partial<GitWorktree> = {}): GitWorktree {
	return {
		traceId: 'trace-01a0bd6963faa14f',
		path: '/colony/.paseka/worktrees/trace-01a0bd6963faa14f',
		branch: 'paseka/trace-01a0bd6963faa14f',
		baseSha: '03cd2afb188522ea31ae662dc9d7300883a7f531',
		dirty: false,
		...overrides
	};
}

export function gitBranch(overrides: Partial<GitBranch> = {}): GitBranch {
	return {
		name: 'main',
		current: true,
		default: true,
		merged: false,
		subject: 'Merge the console redesign',
		leftover: false,
		...overrides
	};
}

/** The full `GET /api/git` payload: compared against origin, three commits to publish. */
export function gitView(overrides: Partial<GitView> = {}): GitView {
	return {
		branch: 'main',
		headSha: '02453e88445ce591e01200c507bce35bc5071656',
		headShaShort: '02453e8',
		dirty: true,
		defaultBranch: 'main',
		originUrl: 'git@github.com:russ-p/paseka.git',
		ahead: 3,
		behind: 0,
		lastFetchAgeSeconds: 524_156,
		unpublished: [
			gitCommit(),
			gitCommit({
				sha: '70b7bedf3fb1f645f3082f3fe0f5d459e7bd9d11',
				subject: 'docs: record the dashboard grid contract'
			})
		],
		worktrees: [
			gitWorktree(),
			gitWorktree({
				traceId: 'trace-01a09966fdbe6771',
				path: '/colony/.paseka/worktrees/trace-01a09966fdbe6771',
				branch: 'paseka/trace-01a09966fdbe6771',
				dirty: true,
				prUrl: 'https://github.com/russ-p/paseka/pull/42'
			})
		],
		branches: [
			gitBranch(),
			gitBranch({
				name: 'paseka/trace-019f76d17ca323c8',
				current: false,
				default: false,
				merged: true,
				leftover: true,
				subject: 'Add a prune cleanup command'
			}),
			gitBranch({
				name: 'paseka/trace-01a09966fdbe6771',
				current: false,
				default: false,
				worktreePath: '/colony/.paseka/worktrees/trace-01a09966fdbe6771',
				traceId: 'trace-01a09966fdbe6771',
				subject: 'Wire the export format flag'
			})
		],
		...overrides
	};
}

export function systemProcess(overrides: Partial<SystemProcess> = {}): SystemProcess {
	return {
		pid: 4242,
		rssBytes: 214_958_080,
		cpuPercent: 12.4,
		comm: 'agent',
		cmd: 'cursor-agent --print --output-format stream-json',
		...overrides
	};
}

export function systemView(overrides: Partial<SystemView> = {}): SystemView {
	return {
		hostname: 'apiary',
		kernel: '6.11.0-21-generic',
		os: 'linux',
		arch: 'amd64',
		cpus: 8,
		uptimeSeconds: 604_800,
		consolePid: 1,
		goVersion: 'go1.25.1',
		load1: 1.42,
		load5: 0.98,
		load15: 0.61,
		cpuPercent: 18,
		memUsedBytes: 6_442_450_944,
		memTotalBytes: 17_179_869_184,
		memAvailableBytes: 10_737_418_240,
		diskUsedBytes: 42_949_672_960,
		diskTotalBytes: 214_748_364_800,
		processes: [
			systemProcess(),
			systemProcess({
				pid: 1187,
				rssBytes: 1_073_741_824,
				cpuPercent: 41.8,
				comm: 'java',
				cmd: 'java -jar node_modules/.bin/jest --runInBand'
			}),
			systemProcess({
				pid: 909,
				rssBytes: 3_145_728,
				comm: 'paseka',
				cmd: 'paseka console --addr :8787'
			})
		],
		...overrides
	};
}

export function adapterCLI(overrides: Partial<AdapterCLI> = {}): AdapterCLI {
	return {
		name: 'cursor',
		binary: 'agent',
		found: true,
		path: '/usr/local/bin/agent',
		version: '0.48.4',
		...overrides
	};
}

/** Two of the four found: the shape an operator most often sees. */
export function adapterCLIs(overrides: Partial<AdapterCLIs> = {}): AdapterCLIs {
	return {
		probedAt: '2026-10-05T09:41:07Z',
		adapters: [
			adapterCLI(),
			adapterCLI({ name: 'pi', binary: 'pi', path: '/usr/local/bin/pi', version: '1.0.0' }),
			adapterCLI({ name: 'claude', binary: 'claude', found: false, path: undefined, version: undefined }),
			adapterCLI({
				name: 'opencode',
				binary: 'opencode',
				found: false,
				path: undefined,
				version: undefined
			})
		],
		...overrides
	};
}

export function buildView(overrides: Partial<BuildView> = {}): BuildView {
	return {
		version: '0.5.0',
		commit: '67730c4da70fbd912a575fe614e5e248c402fdf0',
		shortCommit: '67730c4',
		date: '2026-10-01T05:43:51Z',
		released: true,
		display: '0.5.0+67730c4',
		repository: 'https://github.com/russ-p/paseka',
		commitUrl: 'https://github.com/russ-p/paseka/commit/67730c4da70fbd912a575fe614e5e248c402fdf0',
		goVersion: 'go1.25.1',
		...overrides
	};
}

/** The common case in development: no tag, but the commit the toolchain stamped. */
export function buildViewDev(overrides: Partial<BuildView> = {}): BuildView {
	return buildView({
		version: 'dev',
		released: false,
		display: 'dev+67730c4',
		...overrides
	});
}

export function topology(overrides: Partial<Topology> = {}): Topology {
	return {
		bees: [
			{ role: 'scout', adapter: 'cursor-agent', intents: ['discovery', 'triage'] },
			{ role: 'builder', adapter: 'claude-code', intents: ['implementation'] },
			{ role: 'drone', adapter: 'pi', defaultIntent: 'grilling' }
		],
		events: [
			{ id: 'SIGNAL/task.ready', type: 'SIGNAL', kind: 'task.ready' },
			{ id: 'SIGNAL/feature.classified', type: 'SIGNAL', kind: 'feature.classified' },
			{ id: 'INSIGHT/review.note', type: 'INSIGHT', kind: 'review.note' },
			{ id: 'MUTATION/code.proposal.isolated', type: 'MUTATION', kind: 'code.proposal.isolated' },
			{ id: 'VERIFICATION/verification.success', type: 'VERIFICATION', kind: 'verification.success' }
		],
		edges: [
			// No `subscribes` declared, so the projection synthesises this implicit rule.
			{ kind: 'subscribe', from: 'SIGNAL/task.ready', to: 'scout', dispatch: 'task', implicit: true },
			{
				kind: 'subscribe',
				from: 'INSIGHT/review.note',
				to: 'builder',
				dispatch: 'direct',
				conditional: true,
				condition: {
					ruleIndex: 0,
					commandHash: 'sha256:fixture-review-relevant',
					workspace: 'colony'
				}
			},
			{
				kind: 'invite',
				from: 'SIGNAL/feature.classified',
				to: 'drone',
				intent: 'grilling',
				match: { decision: 'grill' }
			},
			{ kind: 'publish', from: 'builder', to: 'MUTATION/code.proposal.isolated' },
			{ kind: 'publish', from: 'guard', to: 'VERIFICATION/verification.success' }
		],
		mermaid: 'flowchart LR\n  bee:scout --> event:task.ready\n',
		...overrides
	};
}

/** A raw `protocol.Event` as the run events endpoint returns it. */
export function protocolEvent(overrides: Partial<ProtocolEvent> = {}): ProtocolEvent {
	return {
		protocolVersion: '1',
		traceId: 'trace-01a0bd6963faa14f',
		agentId: 'run-01',
		seq: 1,
		type: 'INSIGHT',
		createdAt: '2026-09-25T18:00:30Z',
		payload: { kind: 'run.summary', summary: 'Committed the prune cleanup command.' },
		...overrides
	};
}

/** Three runs of one trail, newest first, plus a run from another trail. */
export function runList(): RunSummary[] {
	return [
		runSummary({
			agentId: 'run-03',
			state: 'running',
			startedAt: '2026-09-25T18:06:00Z',
			finishedAt: undefined,
			summary: undefined,
			hasEvents: false
		}),
		runSummary({
			agentId: 'run-02',
			state: 'completed',
			startedAt: '2026-09-25T18:03:00Z',
			finishedAt: '2026-09-25T18:05:00Z',
			summary: 'Wired the export format flag.'
		}),
		runSummary({
			agentId: 'run-01',
			adapter: 'claude-code',
			// A different model from its siblings, so a filter that claims to search
			// models has something to actually separate.
			model: 'anthropic/claude-sonnet-4.5',
			profile: 'claude',
			intent: 'debugging',
			state: 'failed',
			startedAt: '2026-09-25T18:00:00Z',
			finishedAt: '2026-09-25T18:02:00Z',
			body: 'Fix the flaky retry test.',
			usage: { inputTokens: 12_000, outputTokens: 900, cacheReadTokens: 40_000 }
		}),
		runSummary({
			traceId: 'trace-01a09966fdbe6771',
			agentId: 'run-09',
			state: 'completed',
			startedAt: '2026-09-25T17:00:00Z',
			finishedAt: '2026-09-25T17:01:00Z'
		})
	];
}

/** A board row. The `can*` flags are the server's eligibility answer. */
export function taskListItem(overrides: Partial<TaskListItem> = {}): TaskListItem {
	return {
		traceId: 'trace-01a0bd6963faa14f',
		taskId: 'task-01',
		title: 'Wire the export format flag',
		status: 'ready',
		phase: 'work',
		review: 'none',
		bee: 'builder',
		sector: 'api',
		runCount: 0,
		canStart: true,
		canRetry: false,
		canCancel: false,
		canSkip: false,
		canApprove: false,
		canReject: false,
		canDiscard: false,
		isFinal: false,
		proposalWorkspace: 'isolated',
		updatedAt: '2026-09-25T18:00:00Z',
		...overrides
	};
}

/**
 * A board in server order: `ready` and `waiting_review` first, because the server
 * orders groups by the pipeline rather than alphabetically and a test that
 * reshuffled them would be testing the wrong thing.
 */
export function taskBoard(overrides: Partial<TaskBoard> = {}): TaskBoard {
	return {
		groups: [
			{
				status: 'ready',
				tasks: [taskListItem()]
			},
			{
				status: 'waiting_review',
				tasks: [
					taskListItem({
						taskId: 'task-02',
						title: 'Add the retry backoff',
						status: 'waiting_review',
						phase: 'merge',
						review: 'final',
						canStart: false,
						canApprove: true,
						canReject: true,
						canDiscard: true,
						runCount: 2,
						updatedAt: '2026-09-25T18:04:00Z'
					})
				]
			},
			{
				status: 'failed',
				tasks: [
					taskListItem({
						taskId: 'task-03',
						title: 'Fix the flaky retry test',
						status: 'failed',
						canStart: false,
						canRetry: true,
						dependsOn: ['task-01'],
						runCount: 3,
						updatedAt: '2026-09-25T17:30:00Z'
					})
				]
			}
		],
		taskCounts: { ready: 1, waiting_review: 1, failed: 1 },
		pendingDispatches: 0,
		...overrides
	};
}

/** A detail: the board row plus body, summary, and the runs the task produced. */
export function taskDetail(overrides: Partial<TaskDetail> = {}): TaskDetail {
	const detail: TaskDetail = {
		...taskListItem(),
		body: 'Add an --format flag to `paseka export`.',
		intent: 'implementation',
		source: 'jetstream-kv',
		runs: [
			{
				agentId: 'run-02',
				bee: 'builder',
				runStatus: 'completed',
				runDir: '.paseka/runs/trace-01a0bd6963faa14f/run-02',
				startedAt: '2026-09-25T18:01:00Z',
				finishedAt: '2026-09-25T18:03:00Z'
			}
		],
		...overrides
	};
	// The server derives `merge` from `review: final`; a fixture that hard-codes one
	// must derive the other, or a final gate is drawn as a mid-trail review.
	if (overrides.phase === undefined && detail.isFinal) detail.phase = 'merge';
	return detail;
}

/** The interactive bees, which is what `GET /api/bees` returns without a scope. */
export function beeList(overrides: Partial<Bee> = {}): Bee[] {
	return [
		{
			role: 'builder',
			adapter: 'cursor',
			promptTemplate: 'implementation',
			worktree: true,
			intents: ['implementation', 'debugging']
		},
		{
			role: 'drone',
			adapter: 'pi',
			promptTemplate: 'grilling',
			worktree: false,
			intents: ['grilling'],
			defaultIntent: 'grilling',
			...overrides
		}
	];
}

/** One colony-scoped bee, which is what `?scope=colony` returns. */
export function bee(overrides: Partial<Bee> = {}): Bee {
	return {
		role: 'builder',
		adapter: 'cursor',
		promptTemplate: 'implementation',
		sector: 'api',
		worktree: true,
		intents: ['feature', 'refactor', 'test-fix'],
		interactive: true,
		lastRun: {
			traceId: 'trace-01a0bd6963faa14f',
			agentId: 'builder-1',
			intent: 'feature',
			state: 'completed',
			startedAt: '2026-09-27T09:12:03Z',
			finishedAt: '2026-09-27T09:19:41Z'
		},
		...overrides
	};
}

/**
 * A roster with one row of each kind the page has to tell apart: a worktree bee
 * that has run, a colony-root bee whose run failed, and a script bee that cannot
 * be launched and has never run.
 */
export function beeRoster(): Bee[] {
	return [
		bee(),
		bee({
			role: 'hivewright',
			adapter: 'claude',
			promptTemplate: '',
			sector: undefined,
			worktree: false,
			intents: null,
			lastRun: {
				traceId: 'trace-02b1ce7074bb25ef',
				agentId: 'hivewright-1',
				state: 'failed',
				startedAt: '2026-09-26T18:02:11Z'
			}
		}),
		bee({
			role: 'sweeper',
			adapter: 'script',
			promptTemplate: '',
			sector: undefined,
			worktree: false,
			intents: null,
			interactive: false,
			lastRun: undefined
		})
	];
}

/** One row of the review queue. */
export function reviewQueueItem(overrides: Partial<ReviewQueueItem> = {}): ReviewQueueItem {
	const item: ReviewQueueItem = {
		traceId: 'trace-01a0bd6963faa14f',
		taskId: '002-merge-body-compose',
		title: 'Merge body compose + approve preview',
		status: 'waiting_review',
		phase: 'work',
		review: 'required',
		summary: 'Composed the merge body from the trail summary.',
		bee: 'builder',
		sector: 'api',
		runCount: 1,
		updatedAt: '2026-09-25T18:00:00Z',
		isFinal: false,
		canApprove: true,
		canReject: true,
		canDiscard: true,
		...overrides
	};
	// Same derivation as the server: a final review task is the merge phase.
	if (overrides.phase === undefined && item.isFinal) item.phase = 'merge';
	return item;
}

/** A queue with a mid-trail review and a final gate, which are the two shapes. */
export function reviewQueue(overrides: Partial<ReviewQueue> = {}): ReviewQueue {
	return {
		items: [
			reviewQueueItem(),
			reviewQueueItem({
				taskId: '_review',
				title: 'Human review and merge',
				phase: 'merge',
				review: 'final',
				summary: 'Ready for a human to merge the trail.',
				isFinal: true,
				delivery: 'local_merge',
				proposalWorkspace: 'isolated',
				prTitle: 'Add paseka export --format',
				updatedAt: '2026-09-25T18:04:00Z'
			})
		],
		count: 2,
		...overrides
	};
}

/** A worktree diff as `GetMergeDiff` returns it. */
export function mergeDiff(overrides: Partial<MergeDiff> = {}): MergeDiff {
	return {
		traceId: 'trace-01a0bd6963faa14f',
		defaultBranch: 'main',
		branch: 'paseka/trace-01a0bd6963faa14f',
		baseSha: 'a'.repeat(40),
		headSha: 'b'.repeat(40),
		stat: ' web/src/lib/diff.ts | 3 +++\n 1 file changed, 3 insertions(+)\n',
		diff: [
			'diff --git a/web/src/lib/diff.ts b/web/src/lib/diff.ts',
			'index 1111111..2222222 100644',
			'--- a/web/src/lib/diff.ts',
			'+++ b/web/src/lib/diff.ts',
			'@@ -1,2 +1,3 @@',
			' export const first = 1;',
			' export const second = 2;',
			'+export const third = 3;',
			''
		].join('\n'),
		delivery: 'local_merge',
		...overrides
	};
}

/** One interactive session, running or finished. */
export function session(overrides: Partial<Session> = {}): Session {
	return {
		sessionId: 'agent-01a0bd743c33d82c',
		traceId: 'trace-01a0bd6963faa14f',
		agentId: '01a0bd743c33d82c',
		bee: 'builder',
		adapter: 'cursor',
		workspace: 'isolated',
		runDir: '.paseka/runs/trace-01a0bd6963faa14f/01a0bd743c33d82c',
		state: 'active',
		pid: 48213,
		providerSessionId: 'prov-9f2c',
		startedAt: '2026-09-25T18:01:00Z',
		active: true,
		...overrides
	};
}

export function transcriptEntry(overrides: Partial<TranscriptEntry> = {}): TranscriptEntry {
	return {
		at: '2026-09-25T18:01:05Z',
		role: 'agent',
		content: 'Looking at the gate now.',
		...overrides
	};
}

export function invite(overrides: Partial<Invite> = {}): Invite {
	return {
		inviteId: 'invite-01',
		traceId: 'trace-01a0bd6963faa14f',
		bee: 'builder',
		intent: 'feature',
		task: 'Add the --format flag to paseka export.',
		status: 'pending',
		createdAt: '2026-09-25T17:58:00Z',
		updatedAt: '2026-09-25T17:58:00Z',
		...overrides
	};
}

/** One adapter's machine-local settings, as GET /api/config reports them. */
export function configAdapter(overrides: Partial<ConfigAdapter> = {}): ConfigAdapter {
	return {
		name: 'cursor',
		binary: { value: 'agent', source: 'default' },
		apiKeyEnv: { value: 'CURSOR_API_KEY', source: 'default' },
		apiKeySet: false,
		configured: false,
		...overrides
	};
}

/** The four adapters a colony always carries, one of them with no key at all. */
export function configAdapters(): ConfigAdapter[] {
	return [
		configAdapter(),
		configAdapter({
			name: 'pi',
			binary: { value: 'pi', source: 'config.yaml' },
			apiKeyEnv: { value: 'GEMINI_API_KEY', source: 'config.yaml' },
			apiKeySet: true,
			configured: true
		}),
		configAdapter({
			name: 'claude',
			binary: { value: 'claude', source: 'default' },
			apiKeyEnv: { value: 'ANTHROPIC_API_KEY', source: 'default' },
			apiKeySet: true
		}),
		configAdapter({ name: 'opencode', apiKeyEnv: { value: '', source: 'unset' } })
	];
}

/** The eight canonical push categories, in the order the config file declares them. */
export function configNotify(): ColonyConfig['telegram']['notify'] {
	return [
		{ category: 'invites', mode: 'sound' },
		{ category: 'blocked', mode: 'sound' },
		{ category: 'energy', mode: 'sound' },
		{ category: 'failed', mode: 'sound' },
		{ category: 'review_required', mode: 'silent' },
		{ category: 'review_final', mode: 'silent' },
		{ category: 'commit_gate', mode: 'off' },
		{ category: 'completed', mode: 'silent' }
	];
}

export function colonyConfig(overrides: Partial<ColonyConfig> = {}): ColonyConfig {
	return {
		slug: 'paseka',
		colonyRoot: '/colony',
		profile: {
			selected: { value: '', source: 'unset' },
			colony: [],
			home: [],
			layers: { colony: false, home: false }
		},
		nats: {
			url: { value: 'nats://127.0.0.1:4222', source: 'config.yaml' },
			subjectPrefix: { value: 'paseka.paseka', source: 'default' }
		},
		adapters: configAdapters(),
		telegram: {
			present: true,
			enabled: true,
			mode: { value: 'longpoll', source: 'config.yaml' },
			botTokenSet: true,
			botTokenEnv: 'PASEKA_TELEGRAM_BOT_TOKEN',
			allowFrom: [7],
			chatIds: [7],
			notify: configNotify()
		},
		terminal: { terminal: 'default', ghosttyBinary: 'ghostty', configured: false },
		...overrides
	};
}

export function skillRow(overrides: Partial<SkillRow> = {}): SkillRow {
	return {
		name: 'paseka-release',
		state: 'ok',
		roles: ['builder', 'docs'],
		description: 'Run the release procedure.',
		provenance: 'proposal',
		...overrides
	};
}

export function skillProposal(overrides: Partial<SkillProposal> = {}): SkillProposal {
	return {
		trail: 'trace-01a0bd6963faa14f',
		name: 'paseka-release',
		description: 'Run the release procedure.',
		proposedReason: 'Two runs repeated this by hand; see task 002.',
		proposedAt: '2026-11-07T10:00:00Z',
		state: 'pending',
		bundle: 'skill-proposals/paseka-release',
		bundleMissing: false,
		valid: true,
		validation: [],
		...overrides
	};
}

/**
 * One of each state the skills page has to tell apart: a servable proposed
 * skill, a disabled hand-written one, and a pending proposal from a trail.
 */
export function skillsInventory(overrides: Partial<SkillsInventory> = {}): SkillsInventory {
	return {
		store: '/colony/.paseka/skills',
		skills: [
			skillRow(),
			skillRow({
				name: 'paseka-ship',
				state: 'disabled',
				reason: 'wrong step',
				roles: ['docs'],
				description: 'Ship a version.',
				provenance: 'hand'
			})
		],
		issues: [],
		proposals: [skillProposal()],
		proposalIssues: [],
		...overrides
	};
}

/** The server's validated install plan, as the confirmation dialog receives it. */
export function skillApprovalPlan(overrides: Partial<SkillApprovalPlan> = {}): SkillApprovalPlan {
	return {
		trail: 'trace-01a0bd6963faa14f',
		name: 'paseka-release',
		destination: 'store',
		store: '.paseka/skills',
		target: '.paseka/skills/paseka-release',
		files: ['.paseka/skills/paseka-release/SKILL.md'],
		procedureHash: 'abc123',
		provenance: { source: 'proposal' },
		replaced: false,
		disabled: false,
		workingTree:
			'Writes 1 new untracked file path(s) under .paseka/skills/paseka-release in the working tree. Committing is yours; this action never commits.',
		...overrides
	};
}

/** The receipt and refreshed inventory a completed decision returns. */
export function skillDecisionResult(
	overrides: Partial<SkillDecisionResult> = {}
): SkillDecisionResult {
	return {
		inventory: skillsInventory(),
		proposal: skillProposal({ state: 'installed', destination: 'store' }),
		message: 'Installed trace-01a0bd6963faa14f/paseka-release into the store. Nothing was committed.',
		...overrides
	};
}

/** One group of one axis; the defaults are one adapter's whole volume. */
export function usageAxisEntry(overrides: Partial<UsageAxisEntry> = {}): UsageAxisEntry {
	return {
		key: 'opencode',
		executions: 2,
		tokens: {
			inputTokens: 1200,
			outputTokens: 300,
			reasoningTokens: 40,
			cacheReadTokens: 500,
			cacheWriteTokens: 20,
			totalTokens: 2060
		},
		recordedCostUsd: 0.25,
		costReportedExecutions: 2,
		...overrides
	};
}

/** The four axes of a day whose totals are given, one key each by default. */
export function usageAxes(totals: {
	executions: number;
	tokens: UsageTokens;
	recordedCostUsd: number;
	costReportedExecutions: number;
}): UsageAxes {
	const shared = {
		executions: totals.executions,
		tokens: { ...totals.tokens },
		recordedCostUsd: totals.recordedCostUsd,
		costReportedExecutions: totals.costReportedExecutions
	};
	return {
		adapter: [{ key: 'opencode', ...shared }],
		model: [{ key: 'anthropic/claude-sonnet', label: 'sonnet', ...shared }],
		bee: [{ key: 'builder', ...shared }],
		purpose: [{ key: 'work', ...shared }]
	};
}

/** Sums axis entries by key and label, as the server's period ranking does. */
export function mergeUsageAxes(days: UsageDay[]): UsageAxes {
	const axes: UsageAxes = { adapter: [], model: [], bee: [], purpose: [] };
	for (const axis of ['adapter', 'model', 'bee', 'purpose'] as const) {
		const merged = new Map<string, UsageAxisEntry>();
		for (const day of days) {
			for (const entry of day.breakdown[axis]) {
				const id = `${entry.key}\u0000${entry.label ?? ''}`;
				const current = merged.get(id);
				if (!current) {
					merged.set(id, {
						...entry,
						tokens: { ...entry.tokens }
					});
					continue;
				}
				current.executions += entry.executions;
				current.recordedCostUsd += entry.recordedCostUsd;
				current.costReportedExecutions += entry.costReportedExecutions;
				current.tokens.inputTokens += entry.tokens.inputTokens;
				current.tokens.outputTokens += entry.tokens.outputTokens;
				current.tokens.reasoningTokens += entry.tokens.reasoningTokens;
				current.tokens.cacheReadTokens += entry.tokens.cacheReadTokens;
				current.tokens.cacheWriteTokens += entry.tokens.cacheWriteTokens;
				current.tokens.totalTokens += entry.tokens.totalTokens;
			}
		}
		axes[axis] = [...merged.values()].sort(
			(a, b) => b.tokens.totalTokens - a.tokens.totalTokens || a.key.localeCompare(b.key)
		);
	}
	return axes;
}

/** One row of the period's top-trails ranking. */
export function usageTrailEntry(overrides: Partial<UsageTrailEntry> = {}): UsageTrailEntry {
	return {
		traceId: 'trace-01a1da38673703e4',
		title: 'Currency in the usage report',
		executions: 2,
		reportedExecutions: 2,
		tokens: {
			inputTokens: 1200,
			outputTokens: 300,
			reasoningTokens: 40,
			cacheReadTokens: 500,
			cacheWriteTokens: 20,
			totalTokens: 2060
		},
		recordedCostUsd: 0.25,
		costReportedExecutions: 2,
		...overrides
	};
}

/** A top-trails ranking: one measured trail unless a test overrides it. */
export function usageTrails(overrides: Partial<UsageTrailRanking> = {}): UsageTrailRanking {
	const entries = overrides.entries ?? [usageTrailEntry()];
	return {
		entries,
		measuredTrails: entries.length,
		outsideTrails: 0,
		outsideTokens: 0,
		...overrides
	};
}

/** One zero-filled day in a usage report, complete unless a test overrides it. */
export function usageDay(overrides: Partial<UsageDay> = {}): UsageDay {
	const day: UsageDay = {
		date: '2026-09-25',
		executions: 2,
		reportedExecutions: 2,
		distinctTrails: 1,
		tokens: {
			inputTokens: 1200,
			outputTokens: 300,
			reasoningTokens: 40,
			cacheReadTokens: 500,
			cacheWriteTokens: 20,
			totalTokens: 2060
		},
		recordedCostUsd: 0.25,
		costReportedExecutions: 2,
		breakdown: {
			adapter: [],
			model: [],
			bee: [],
			purpose: []
		},
		unmeasured: false,
		incomplete: false,
		...overrides
	};
	// A fixture that overrides only the totals still gets axes that sum to them,
	// so a test is never accidentally reading a day whose axes disagree.
	if (!overrides.breakdown) day.breakdown = usageAxes(day);
	return day;
}

/** A usage report whose period is the sum of its days. */
export function usageReport(overrides: Partial<UsageReport> = {}): UsageReport {
	const days = overrides.days ?? [usageDay()];
	const period = days.reduce(
		(total, day) => ({
			executions: total.executions + day.executions,
			reportedExecutions: total.reportedExecutions + day.reportedExecutions,
			distinctTrails: total.distinctTrails + day.distinctTrails,
			tokens: {
				inputTokens: total.tokens.inputTokens + day.tokens.inputTokens,
				outputTokens: total.tokens.outputTokens + day.tokens.outputTokens,
				reasoningTokens: total.tokens.reasoningTokens + day.tokens.reasoningTokens,
				cacheReadTokens: total.tokens.cacheReadTokens + day.tokens.cacheReadTokens,
				cacheWriteTokens: total.tokens.cacheWriteTokens + day.tokens.cacheWriteTokens,
				totalTokens: total.tokens.totalTokens + day.tokens.totalTokens
			},
			recordedCostUsd: total.recordedCostUsd + day.recordedCostUsd,
			costReportedExecutions: total.costReportedExecutions + day.costReportedExecutions
		}),
		{
			executions: 0,
			reportedExecutions: 0,
			distinctTrails: 0,
			tokens: {
				inputTokens: 0,
				outputTokens: 0,
				reasoningTokens: 0,
				cacheReadTokens: 0,
				cacheWriteTokens: 0,
				totalTokens: 0
			},
			recordedCostUsd: 0,
			costReportedExecutions: 0
		}
	);
	// A fixture that names no trail still gets a ranking consistent with the
	// period it computed, so a test never reads a table that disagrees with the
	// headline. A period with no reported usage ranks no trail: a silent trail
	// is a coverage gap, never a zero row.
	const measuredTrails =
		period.reportedExecutions > 0
			? [
					usageTrailEntry({
						executions: period.executions,
						reportedExecutions: period.reportedExecutions,
						tokens: { ...period.tokens },
						recordedCostUsd: period.recordedCostUsd,
						costReportedExecutions: period.costReportedExecutions
					})
				]
			: [];
	return {
		since: '2026-09-01T00:00:00Z',
		until: '2026-10-01T00:00:00Z',
		timezone: 'UTC',
		filters: { adapter: [], model: [], bee: [], purpose: [] },
		observedAt: '2026-09-30T18:00:00Z',
		earliestRetainedAt: '2026-08-01T00:00:00Z',
		period,
		breakdown: mergeUsageAxes(days),
		trails: usageTrails({ entries: measuredTrails }),
		days,
		excludedUndated: 0,
		warnings: [],
		...overrides
	};
}
