import { describe, expect, it } from 'vitest';
import type { AgentItem, Bee, GitPlaque, HostStatus, RuntimeStatus } from '$lib/api/types';
import {
	adapterCLI,
	buildView,
	buildViewDev,
	colonyConfig,
	configAdapter,
	dashboardSummary,
	gitBranch,
	gitView,
	gitWorktree,
	insightHighlight,
	protocolEvent,
	runSummary,
	session,
	skillProposal,
	skillRow,
	taskDetail,
	taskListItem,
	systemView,
	topology,
	traceSummary
} from '../tests/fixtures';
import {
	adapterCLIsNote,
	adapterPresenceBadge,
	agentsDetail,
	agentsDetailFull,
	agentsMeta,
	beeIntents,
	beeIntentsLabel,
	beeIsInteractive,
	beeLastRunLabel,
	beeLiveCount,
	beeNeedsTask,
	beeWorkspaceLabel,
	beesHeadline,
	configApiKeyLabel,
	configIsOverridden,
	configNatsHeadline,
	configNotifyEnabled,
	configProfileLabel,
	configSourceHint,
	configSourceLabel,
	configTelegramHeadline,
	configValueText,
	sessionDuration,
	sessionIdentityRows,
	sessionRelayBlocker,
	sessionResumable,
	sessionResumeBlocker,
	sessionRowMeta,
	sessionStateLabel,
	skillProposalStateLabel,
	skillProposalTimeLabel,
	skillProposalsHeadline,
	skillProvenanceLabel,
	skillRolesLabel,
	skillStateLabel,
	skillStoreHeadline,
	dashboardFailedRuns,
	formatTimestamp,
	insightTime,
	natsLabel,
	natsStatus,
	runNeedsAttention,
	runStateLabel,
	runtimeAction,
	runtimeActionGlyph,
	runtimeActionLabel,
	runtimeDetail,
	runtimeStateNote,
	taskCardShowsId,
	taskDispatchPendingLabel,
	taskIdentityRows,
	taskPhaseLabel,
	taskReviewLabel,
	taskRowMeta,
	taskRunMeta,
	taskStatusLabel,
	taskTitle,
	pendingDispatchCountLabel,
	trailStageLabel,
	formatBytes,
	formatClock,
	formatFetchAge,
	formatPercent,
	formatSize,
	formatUptime,
	systemAvailableWord,
	systemCpuPending,
	systemDiskWord,
	systemIdentityRows,
	systemLoadWord,
	systemMemoryWord,
	versionStamp,
	versionTooltip,
	liveBeePids,
	eventKindLine,
	activeFilterCount,
	eventFilterSummary,
	topologyCounts,
	runDurationMs,
	runEventSummary,
	runIdentityRows,
	runUsageRows,
	payloadDigest,
	gitDetail,
	gitMeta,
	gitNeedsAttention,
	gitSyncLabel,
	gitActionLabel,
	gitLeftoverNames,
	gitActionMessage,
	gitBranchDeletable,
	gitBranchFlags,
	gitBranchState,
	gitCloneRows,
	gitOriginRows,
	gitSyncWord,
	gitWorktreeState,
	hostBadge,
	hostDetail,
	hostLoad,
	hostMeta,
	runtimeMeta,
	taskCountEntries,
	traceAdmissionLabel,
	tracePendingLabel,
	traceMeta,
	tracePrimaryLabel,
	traceState,
	traceStateBadge,
	traceStateLabel,
	traceRecordProblem,
	traceRecordErrorLabel,
	traceResolvedHint,
	traceBees,
	traceFlags,
	energyAvailable,
	energyDenominator,
	energyLabel,
	energyLowLabel,
	energyMetaLabel,
	formatDuration,
	formatTokenCount,
	artifactLabel,
	artifactMeta,
	artifactState,
	artifactIsSkillProposal,
	proposalPatchLabel,
	proposalPatchNote,
	runMeta,
	runUsageLabel,
	taskMeta,
	taskPrimaryLabel,
	usageRows,
	worktreesHeadline
} from './format';
import type { MetaRow } from './format';

const running: RuntimeStatus = { status: 'running', alive: true, pid: 42, startedAt: '2026-09-25T10:00:00Z' };
const stopped: RuntimeStatus = { status: 'stopped', alive: false };

const host: HostStatus = {
	os: 'linux',
	arch: 'amd64',
	cpus: 16,
	hostname: 'thinkpad',
	load1: 1.25,
	cpuPercent: 13.4,
	memUsedBytes: 12_768_492_032,
	memTotalBytes: 33_404_239_232
};

const git: GitPlaque = {
	branch: 'paseka/trace-1',
	headSha: 'ba7b43c0d1',
	headShaShort: 'ba7b43c',
	dirty: true,
	defaultBranch: 'main',
	originUrl: 'git@github.com:example/paseka.git',
	ahead: 3,
	behind: 0,
	lastFetchAgeSeconds: 432_000
};

describe('topbar formatting', () => {
	it('formats byte, percent, uptime, clock, and fetch age values', () => {
		expect(formatBytes(33_404_239_232)).toBe('31.1 GiB');
		expect(formatBytes(undefined)).toBeNull();
		expect(formatPercent(13.4)).toBe('13%');
		expect(formatPercent(undefined)).toBeNull();
		expect(formatUptime(94_497)).toBe('1d 2h');
		expect(formatUptime(3_900)).toBe('1h 5m');
		expect(formatUptime(undefined)).toBeNull();
		expect(formatClock('2026-09-25T10:00:00Z')).toMatch(/\d{2}:\d{2}/);
		expect(formatClock('not-a-date')).toBeNull();
		expect(formatFetchAge(30)).toBe('just now');
		expect(formatFetchAge(432_000)).toBe('5d ago');
		expect(formatFetchAge(undefined)).toBeNull();
	});

	it('summarises the runtime and gates the start and stop actions', () => {
		expect(runtimeMeta(running)).toContain('pid 42');
		expect(runtimeMeta(stopped)).toBe('Not running');
		expect(runtimeMeta(null)).toBe('Not running');
	});

	it('maps every runtime status to exactly one action', () => {
		expect(runtimeAction(stopped, false)).toBe('start');
		expect(runtimeAction({ status: 'stale', alive: false }, false)).toBe('start');
		expect(runtimeAction(running, false)).toBe('stop');
		expect(runtimeAction({ status: 'stopping', alive: true }, false)).toBe('busy');
		expect(runtimeAction({ status: 'starting', alive: false }, false)).toBe('choose');
		expect(runtimeAction({ status: 'degraded', alive: true }, false)).toBe('choose');
		expect(runtimeAction(null, false)).toBe('choose');
	});

	it('blocks actions while a mutation is in flight', () => {
		expect(runtimeAction(stopped, true)).toBe('busy');
		expect(runtimeAction(running, true)).toBe('busy');
	});

	it('labels and pictures each action', () => {
		expect(runtimeActionLabel('start', 'stopped', null)).toBe('Start hive runtime');
		expect(runtimeActionLabel('stop', 'running', null)).toBe('Stop hive runtime');
		expect(runtimeActionLabel('busy', 'stopped', 'starting')).toBe('Starting hive runtime');
		expect(runtimeActionLabel('busy', 'stopping', null)).toBe('Stopping hive runtime');
		expect(runtimeActionLabel('choose', 'degraded', null)).toContain('degraded');

		expect(runtimeActionGlyph('start')).toBe('play');
		expect(runtimeActionGlyph('stop')).toBe('stop');
		expect(runtimeActionGlyph('busy')).toBe('pending');
		expect(runtimeActionGlyph('choose')).toBe('unknown');
	});

	it('names every runtime status in the text line', () => {
		expect(runtimeStateNote({ status: 'stale', alive: false })).toBe('stale · registry entry, start respawns');
		expect(runtimeStateNote({ status: 'stopping', alive: true })).toBe('stopping · shutting down');
		expect(runtimeStateNote({ status: 'starting', alive: false })).toBe('starting · coming up');
		expect(runtimeStateNote({ status: 'degraded', alive: true })).toBe('degraded · hive reported an error');
		expect(runtimeStateNote({ status: 'weird', alive: false })).toBe('weird');
		expect(runtimeStateNote(null)).toBe('unknown');
		expect(runtimeStateNote(stopped)).toBe('stopped');
		expect(runtimeStateNote(running)).toBe('running');
		const detailed = runtimeDetail({
			status: 'running',
			alive: true,
			pid: 9,
			startedAt: '2026-09-25T10:00:00Z',
			lastHeartbeatAt: '2026-09-25T10:05:00Z'
		});
		expect(detailed).toContain('pid 9 · started');
		expect(detailed).toContain('heartbeat');
		expect(runtimeDetail({ status: 'running', alive: true, startedAt: 'nope' })).toBe('');
	});

	it('keeps the live detail separate from the status word', () => {
		expect(runtimeDetail(null)).toBe('');
		expect(runtimeDetail(stopped)).toBe('');
		expect(runtimeDetail({ status: 'running', alive: true, pid: 42 })).toBe('pid 42');
	});

	it('summarises live bees from the agents projection', () => {
		expect(agentsMeta(null)).toBe('None active');
		expect(agentsMeta({ count: 0, afk: 0, sessions: 0 })).toBe('None active');
		expect(agentsMeta({ count: 3, afk: 1, sessions: 2 })).toBe('3 live · 1 afk · 2 sessions');
		expect(agentsMeta({ count: 4, afk: 2, sessions: 1 })).toBe('4 live · 2 afks · 1 session');
		expect(
			agentsDetail([
				{ kind: 'afk', bee: 'builder', pid: 1, traceId: 't1', agentId: 'a1', startedAt: '', runDir: '' },
				{ kind: 'session', bee: 'guard', pid: 2, traceId: 't2', agentId: 'a2', startedAt: '', runDir: '' }
			])
		).toBe('afk:builder · session:guard');
		expect(agentsDetail(undefined)).toBe('');
		expect(agentsDetailFull(undefined)).toBe('');

		const many = ['afk:builder', 'session:guard', 'afk:drone', 'afk:scout'].map((label, index) => ({
			kind: label.split(':')[0],
			bee: label.split(':')[1],
			pid: index,
			traceId: `t${index}`,
			agentId: `a${index}`,
			startedAt: '',
			runDir: ''
		}));
		expect(agentsDetail(many)).toBe('afk:builder · session:guard · afk:drone');
		expect(agentsDetailFull(many)).toBe('afk:builder · session:guard · afk:drone · afk:scout');
	});

	it('summarises host load and memory', () => {
		expect(hostBadge(host)).toBe('13%');
		expect(hostBadge(null)).toBe('—');
		expect(hostMeta(host, '')).toBe('11.9 / 31.1 GiB');
		expect(hostMeta(null, 'collect failed')).toBe('collect failed');
		expect(hostMeta(null, '')).toBe('Unavailable');
		expect(hostLoad(host)).toBe('load 1.25');
		expect(hostLoad(null)).toBe('');
		expect(hostDetail(host)).toBe('thinkpad · load 1.25');
		expect(hostDetail(null)).toBe('');
	});

	it('summarises git sync state and marks attention', () => {
		expect(gitSyncLabel(git)).toBe('↑3');
		expect(gitNeedsAttention(git)).toBe(true);
		expect(gitMeta(git, '')).toBe('main');
		expect(gitDetail(git, '')).toBe('dirty · fetch 5d ago');
		expect(gitDetail(git, 'fetch failed')).toContain('fetch failed');

		const clean: GitPlaque = { ...git, dirty: false, ahead: 0, behind: 0, lastFetchAgeSeconds: 10 };
		expect(gitSyncLabel(clean)).toBe('in sync');
		expect(gitNeedsAttention(clean)).toBe(false);
		expect(gitDetail(clean, '')).toBe('fetch just now');

		const noOrigin: GitPlaque = { ...clean, originUrl: '' };
		expect(gitSyncLabel(noOrigin)).toBe('no origin');
		expect(gitNeedsAttention(noOrigin)).toBe(true);

		expect(gitSyncLabel(null)).toBe('—');
		expect(gitMeta(null, 'git failed')).toBe('git failed');
		expect(gitDetail(null, '')).toBe('');
	});

	it('keeps a dirty working tree out of the badge and on the panel instead', () => {
		// The badge answers "is there something Fetch/Push/Pull would do", so a tree
		// that differs from origin but is clean and unpushed is the state that reads
		// in sync, and a tree that is dirty with nothing to publish is not attention.
		const dirtyButEqual: GitPlaque = {
			...git,
			dirty: true,
			ahead: 0,
			behind: 0,
			lastFetchAgeSeconds: undefined
		};
		expect(gitSyncLabel(dirtyButEqual)).toBe('in sync');
		expect(gitNeedsAttention(dirtyButEqual)).toBe(false);
		expect(gitDetail(dirtyButEqual, '')).toBe('dirty');

		// A clean tree with nothing fetched, no error and nothing to say leaves the
		// third line absent rather than padded.
		const quiet: GitPlaque = { ...git, dirty: false, ahead: 0, behind: 0, lastFetchAgeSeconds: undefined };
		expect(gitDetail(quiet, '')).toBe('');

		// The not-compared case reads as a nudge to fetch, not as the tree's state,
		// so a dirty tree cannot make a green badge say `dirty`.
		const notCompared: GitPlaque = { ...git, ahead: undefined, behind: undefined, note: 'no remote-tracking ref' };
		expect(gitSyncLabel(notCompared)).toBe('fetch');
		expect(gitNeedsAttention(notCompared)).toBe(false);
		expect(gitDetail(notCompared, '')).toBe('dirty · fetch 5d ago');

		const notComparedClean: GitPlaque = {
			...notCompared,
			dirty: false,
			note: undefined,
			lastFetchAgeSeconds: undefined
		};
		expect(gitSyncLabel(notComparedClean)).toBe('main');
		expect(gitDetail(notComparedClean, '')).toBe('');
	});
});

describe('dashboard projections', () => {
	it('stamps row timestamps in 24-hour local time', () => {
		expect(formatTimestamp('2026-09-25T18:04:22Z')).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
		expect(formatTimestamp('2026-09-25T18:04:22Z')).toMatch(/ (0[0-9]|1[0-9]|2[0-3]):\d{2}:\d{2}$/);
		expect(formatTimestamp(undefined)).toBe('—');
		expect(formatTimestamp('not-a-date')).toBe('—');
	});

	it('maps the NATS report to a transport status and an operator word', () => {
		expect(natsStatus(undefined)).toBe('unknown');
		expect(natsStatus({ configured: true, connected: true, ok: true })).toBe('connected');
		expect(natsStatus({ configured: true, connected: false, ok: false })).toBe('disconnected');
		expect(natsStatus({ configured: false, connected: false, ok: false })).toBe('idle');
	});

	it('keeps the internal idle status out of the NATS label', () => {
		expect(natsLabel('connected')).toBe('connected');
		expect(natsLabel('disconnected')).toBe('disconnected');
		expect(natsLabel('idle')).toBe('not configured');
		expect(natsLabel('unknown')).toBe('unknown');
		expect(natsLabel('reconnecting')).toBe('unknown');
	});

	it('sorts task counts so the tile reads the same on every poll', () => {
		expect(taskCountEntries({ running: 2, blocked: 5, done: 1 })).toEqual([
			['blocked', 5],
			['done', 1],
			['running', 2]
		]);
		expect(taskCountEntries({})).toEqual([]);
		expect(taskCountEntries(undefined)).toEqual([]);
	});

	it('reads a trace as active, failed, or idle from the open attention axes', () => {
		const active = traceSummary({ hasActive: true, hasFailures: true, openFailures: 2, runCount: 6 });
		expect(traceState(active)).toBe('active');
		expect(traceStateLabel(active)).toBe('active');

		const failed = traceSummary({ hasActive: false, hasFailures: true, openFailures: 2, runCount: 6 });
		expect(traceState(failed)).toBe('failed');
		expect(traceStateLabel(failed)).toBe('2 failures');

		const one = traceSummary({ hasActive: false, hasFailures: true, openFailures: 1, runCount: 6 });
		expect(traceState(one)).toBe('failed');
		expect(traceStateLabel(one)).toBe('1 failure');

		// A record problem is an open attention item of its own: it reads failed
		// with the integrity label when no work failure is open.
		const recordOnly = traceSummary({
			hasActive: false,
			hasFailures: true,
			openFailures: 0,
			recordProblem: true,
			runCount: 4
		});
		expect(traceState(recordOnly)).toBe('failed');
		expect(traceStateLabel(recordOnly)).toBe('record error');
		expect(traceStateBadge(recordOnly)).toEqual({ status: 'failed', label: 'record error' });

		// Both axes: the count labels the badge and the integrity problem is a
		// separate detail flag.
		const both = traceSummary({
			hasActive: false,
			hasFailures: true,
			openFailures: 2,
			recordProblem: true,
			runCount: 4
		});
		expect(traceState(both)).toBe('failed');
		expect(traceStateLabel(both)).toBe('2 failures');
		expect(traceFlags(both)).toEqual(['2 failures', 'record error']);

		// A healed trail keeps the historical flag and reads idle: the badge went
		// quiet even though the record still remembers the failure.
		const healed = traceSummary({ hasActive: false, hasFailures: true, openFailures: 0, runCount: 3 });
		expect(traceState(healed)).toBe('idle');
		expect(traceStateLabel(healed)).toBe('3 runs');
		expect(traceStateBadge(healed)).toBeNull();
		expect(traceResolvedHint(healed)).toBe('resolved failures');

		expect(traceState(traceSummary({ hasActive: false, hasFailures: false, runCount: 3 }))).toBe('idle');
		expect(traceStateLabel(traceSummary({ hasActive: false, hasFailures: false, runCount: 3 }))).toBe(
			'3 runs'
		);
		expect(traceStateLabel(traceSummary({ hasActive: false, hasFailures: false, runCount: 1 }))).toBe(
			'1 run'
		);
		expect(traceResolvedHint(traceSummary({ hasActive: false, hasFailures: false }))).toBeNull();
	});

	it('keeps the record-integrity axis apart from the work-failure count', () => {
		expect(traceRecordProblem(traceSummary())).toBe(false);
		expect(traceRecordProblem(traceSummary({ recordProblem: true }))).toBe(true);
		expect(traceRecordErrorLabel(traceSummary())).toBeNull();
		expect(traceRecordErrorLabel(traceSummary({ recordProblem: true }))).toBe('record error');
		// A later success does not repair a damaged pair, so the hint never replaces
		// the record problem.
		expect(
			traceResolvedHint(
				traceSummary({ hasFailures: true, openFailures: 0, recordProblem: true })
			)
		).toBeNull();
	});

	it('declines the state badge for an idle trail and labels open failures', () => {
		expect(traceStateBadge(traceSummary({ hasActive: true }))).toEqual({
			status: 'active',
			label: 'active'
		});
		expect(traceStateBadge(traceSummary({ hasActive: false, openFailures: 1 }))).toEqual({
			status: 'failed',
			label: '1 failure'
		});
		expect(
			traceStateBadge(traceSummary({ hasActive: false, openFailures: 0, recordProblem: true }))
		).toEqual({ status: 'failed', label: 'record error' });
		expect(traceStateBadge(traceSummary({ hasActive: false, openFailures: 0 }))).toBeNull();
	});

	it('prefers the trace title and falls back to the id', () => {
		expect(tracePrimaryLabel(traceSummary())).toBe('Refactor the adapter seam');
		expect(tracePrimaryLabel(traceSummary({ title: '' }))).toBe('trace-01a0bd6963faa14f');
	});

	it('builds the trace meta line with counts that agree in number', () => {
		expect(traceMeta(traceSummary({ runCount: 4, taskCount: 2 }))).toMatch(
			/^4 runs · 2 tasks · \d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/
		);
		expect(traceMeta(traceSummary({ runCount: 1, taskCount: 1, lastActivityAt: '' }))).toBe('1 run · 1 task');
	});

	it('says a trail\'s admission as its own axis, apart from any task status', () => {
		expect(traceAdmissionLabel(traceSummary())).toBe('admitting');
		expect(traceAdmissionLabel(traceSummary({ paused: true }))).toBe('paused');
		expect(
			traceAdmissionLabel(
				traceSummary({
					paused: true,
					pauseReason: 'Honey reserve exhausted',
					pendingCount: 2
				})
			)
		).toBe('paused — Honey reserve exhausted · 2 pending');
		// A partial top-up can leave work waiting after the pause itself cleared.
		expect(traceAdmissionLabel(traceSummary({ pendingCount: 3 }))).toBe('3 pending');
		expect(tracePendingLabel(traceSummary())).toBeNull();
		expect(tracePendingLabel(traceSummary({ pendingCount: 1 }))).toBe('1 pending');
	});

	it('keeps only the runs that need attention on the dashboard', () => {
		expect(runStateLabel('failed')).toBe('failed');
		expect(runStateLabel('')).toBe('unknown');
		expect(runNeedsAttention(runSummary({ state: 'failed' }))).toBe(true);
		expect(runNeedsAttention(runSummary({ state: 'cancelled' }))).toBe(true);
		expect(runNeedsAttention(runSummary({ state: 'killed' }))).toBe(true);
		expect(runNeedsAttention(runSummary({ state: 'success' }))).toBe(false);

		const summary = dashboardSummary({
			failedRuns: [
				runSummary({ agentId: 'a', state: 'failed' }),
				runSummary({ agentId: 'b', state: 'cancelled' }),
				runSummary({ agentId: 'c', state: 'success' })
			]
		});
		expect(dashboardFailedRuns(summary).map((run) => run.agentId)).toEqual(['a', 'b']);
		expect(dashboardFailedRuns(null)).toEqual([]);
	});

	it('stamps an insight with a 24-hour local timestamp', () => {
		expect(insightTime(insightHighlight())).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
	});
});

describe('honey reserve formatting', () => {
	it('caps a standing trail by its stipend and any other by what was added', () => {
		expect(energyDenominator({ standing: true, energyBudget: 12, energyAllocated: 30 })).toBe(12);
		expect(energyDenominator({ energyBudget: 4, energyAdded: 6, energyAllocated: 10 })).toBe(10);
		expect(energyDenominator({ energyBudget: 4 })).toBe(4);
		expect(energyDenominator({})).toBe(0);
	});

	it('reads remaining over denominator, or bare when there is no budget', () => {
		expect(energyLabel({ energyBudget: 12, energyRemaining: 3 })).toBe('3 / 12');
		expect(energyLabel({ energyRemaining: 4 })).toBe('4');
	});

	it('names the provenance of the reserve', () => {
		expect(energyMetaLabel({ standing: true, energyBudget: 12 })).toBe('stipend 12');
		expect(energyMetaLabel({ energyBudget: 4, energyAdded: 6 })).toBe('seed 4 · topped 6');
		expect(energyMetaLabel({ energyBudget: 4 })).toBe('');
	});

	it('flags a low reserve and an absent one differently', () => {
		expect(energyLowLabel({ lowEnergy: true })).toBe('low');
		expect(energyLowLabel({})).toBeNull();
		expect(energyAvailable({ energyBudget: 12, energyRemaining: 3 })).toBe(true);
		expect(energyAvailable({ energyRemaining: 2 })).toBe(true);
		expect(energyAvailable({})).toBe(false);
	});
});

describe('usage formatting', () => {
	it('compacts token counts and keeps small ones exact', () => {
		expect(formatTokenCount(0)).toBe('0');
		expect(formatTokenCount(940)).toBe('940');
		expect(formatTokenCount(1234)).toBe('1.2k');
		expect(formatTokenCount(3_400_000)).toBe('3.4M');
		expect(formatTokenCount(undefined)).toBe('—');
	});

	it('scales a duration to the largest unit that reads', () => {
		expect(formatDuration(840)).toBe('840ms');
		expect(formatDuration(12_000)).toBe('12s');
		expect(formatDuration(185_000)).toBe('3m 5s');
		expect(formatDuration(7_800_000)).toBe('2h 10m');
		expect(formatDuration(undefined)).toBe('—');
	});

	it('turns an aggregate into MetaList rows and drops the runs count at zero', () => {
		expect(usageRows(undefined)).toEqual([]);
		expect(
			usageRows({
				inputTokens: 1200,
				outputTokens: 34,
				cacheReadTokens: 8000,
				cacheWriteTokens: 0,
				runCountWithUsage: 2
			})
		).toEqual([
			{ label: 'Input tokens', value: '1.2k' },
			{ label: 'Output tokens', value: '34' },
			{ label: 'Cache read', value: '8.0k' },
			{ label: 'Cache write', value: '0' },
			{ label: 'Runs with usage', value: '2' }
		]);
	});

	it('sums cache read and write into one run-row figure, and stays silent at zero', () => {
		expect(runUsageLabel({ inputTokens: 1200, outputTokens: 340, cacheReadTokens: 800 })).toBe(
			'1.2k in · 340 out · 800 cache'
		);
		expect(runUsageLabel({ inputTokens: 0, outputTokens: 0 })).toBe('');
		expect(runUsageLabel(undefined)).toBe('');
	});

	it('dates a run and adds its duration only when it finished', () => {
		const base = runSummary({
			startedAt: '2026-09-25T18:00:00Z',
			finishedAt: '2026-09-25T18:02:00Z',
			usage: { inputTokens: 100, outputTokens: 10 }
		});
		expect(runMeta(base)).toContain('100 in · 10 out');
		expect(runMeta(base)).toContain('2m 0s');
		expect(runMeta({ ...base, finishedAt: undefined })).not.toContain('2m');
	});
});

describe('trace row and comb formatting', () => {
	it('falls back to the identifier for an unnamed task', () => {
		expect(taskPrimaryLabel({ taskId: 'task-1', title: 'Ship it', status: 'ready' })).toBe('Ship it');
		expect(taskPrimaryLabel({ taskId: 'task-1', title: '', status: 'ready' })).toBe('task-1');
	});

	it('keeps the bee off a task that has none', () => {
		expect(taskMeta({ taskId: 'task-1', title: 'a', status: 'ready', bee: 'builder' })).toBe(
			'task-1 · builder'
		);
		expect(taskMeta({ taskId: 'task-1', title: 'a', status: 'ready' })).toBe('task-1');
	});

	it('prefers the author title for an artifact, then kind, then ref', () => {
		expect(artifactLabel({ ref: 'n.md', artifactKind: 'note', title: 'Notes' })).toBe('Notes');
		expect(artifactLabel({ ref: 'n.md', artifactKind: 'note' })).toBe('note');
		expect(artifactLabel({ ref: 'n.md', artifactKind: '' })).toBe('n.md');
	});

	it('joins kind, producer, and canonical comb path', () => {
		expect(artifactMeta({ ref: 'runs/t/artifacts/n.md', artifactKind: 'note', producer: 'a1' })).toBe(
			'note · a1 · runs/t/artifacts/n.md'
		);
		expect(artifactMeta({ ref: 'n.md', artifactKind: 'note' })).toBe('note · n.md');
	});

	it('puts the size before the path, so a file the preview refuses is legible first', () => {
		// The size is the one fact on this line that changes a decision — raise the cap,
		// page it, or look elsewhere — and it is the fact the server had and did not send.
		expect(
			artifactMeta({ ref: 'n.md', artifactKind: 'note', bytes: 3381 })
		).toBe('note · 3 KiB · n.md');
		expect(
			artifactMeta({ ref: 'big.json', artifactKind: 'checkpoint', bytes: 600 * 1024 })
		).toBe('checkpoint · 600 KiB · big.json');
	});

	it('leaves the size out when the server could not measure it', () => {
		// A `—` here would read as a file of no bytes, which is worse than a missing fact.
		expect(artifactMeta({ ref: 'n.md', artifactKind: 'note', bytes: 0 })).toBe('note · n.md');
	});

	it('counts the files a folded bundle row stands for', () => {
		expect(
			artifactMeta({
				ref: '.paseka/runs/t/artifacts/skill-proposals/paseka-release',
				artifactKind: 'skill-proposal',
				files: 3,
				bytes: 4096
			})
		).toBe('skill-proposal · 3 files · 4 KiB · .paseka/runs/t/artifacts/skill-proposals/paseka-release');
		expect(
			artifactMeta({ ref: 'b', artifactKind: 'skill-proposal', files: 1 })
		).toBe('skill-proposal · 1 file · b');
	});

	it('sends a proposal bundle to the surface that can decide it', () => {
		expect(artifactIsSkillProposal({ artifactKind: 'skill-proposal' })).toBe(true);
		expect(artifactIsSkillProposal({ artifactKind: 'note' })).toBe(false);
	});

	it('separates an announced comb file from a staged one', () => {
		expect(artifactState({ announced: true })).toBe('announced');
		expect(artifactState({ announced: false })).toBe('staged');
	});

	it('names a proposal record by where it came from, and leaves publication out', () => {
		// Publication is a separate fact with its own phrase. Folding it into the label
		// would read a proposal as a review outcome, which it is not.
		expect(
			proposalPatchLabel({ mode: 'afk', kind: 'code.proposal.isolated', workspace: 'isolated' })
		).toBe('afk · code.proposal.isolated');
		// Both kinds already name their workspace, so it is not repeated as a third field.
		expect(
			proposalPatchLabel({ mode: 'hitl', kind: 'code.proposal.root', workspace: 'root' })
		).toBe('hitl · code.proposal.root');
	});

	it('spells out what each publication state does and does not claim', () => {
		expect(proposalPatchNote('published')).toBe('published');
		// Neither of the other two is a rejection: a published event may already point at
		// these bytes, so the record stays and the state says what is merely unknown.
		expect(proposalPatchNote('unconfirmed')).toContain('outcome is unknown');
		expect(proposalPatchNote('unpublished')).toContain('no broker was asked');
		expect(proposalPatchNote('surprise')).toBe('surprise');
	});

	it('lists the flags a trail actually carries', () => {
		expect(
			traceFlags(traceSummary({ standing: true, hasActive: true, hasFailures: true, openFailures: 2 }))
		).toEqual(['standing', 'active', '2 failures']);
		expect(traceFlags(traceSummary({ standing: false, hasActive: false, openFailures: 1 }))).toEqual([
			'1 failure'
		]);
		// A record-only trail names the integrity problem as its detail flag.
		expect(
			traceFlags(
				traceSummary({ standing: false, hasActive: false, hasFailures: true, openFailures: 0, recordProblem: true })
			)
		).toEqual(['record error']);
		// A healed trail keeps the historical flag and carries only the quiet
		// resolved hint, never an attention flag.
		expect(
			traceFlags(traceSummary({ standing: false, hasActive: false, hasFailures: true, openFailures: 0 }))
		).toEqual(['resolved failures']);
		expect(traceFlags(traceSummary({ standing: false, hasActive: false, hasFailures: false }))).toEqual([]);
	});

	it('says so when a trail has picked no worker yet', () => {
		expect(traceBees(traceSummary({ bees: ['builder', 'guard'] }))).toBe('builder, guard');
		expect(traceBees(traceSummary({ bees: [] }))).toBe('—');
		expect(traceBees(traceSummary({ bees: undefined }))).toBe('—');
	});
});

describe('git route formatting', () => {
	/** Row lookup by label, so a test asserts on the value rather than the array order. */
	function row(rows: MetaRow[], label: string): string | undefined {
		return rows.find((entry) => entry.label === label)?.value;
	}

	it('says the clone stands uncompared instead of borrowing the branch name', () => {
		const never = gitView({ ahead: undefined, behind: undefined, dirty: false });
		expect(gitSyncWord(gitView())).toBe('↑3');
		expect(gitSyncWord(never)).toBe('not compared');
		expect(gitSyncWord(gitView({ ahead: undefined, behind: undefined, dirty: true }))).toBe(
			'dirty · not compared'
		);
		expect(gitSyncWord(gitView({ originUrl: undefined }))).toBe('no origin');
		expect(gitSyncWord(null)).toBe('—');
	});

	it('splits the clone from the origin so a two-column block pairs like with like', () => {
		const git = gitView();
		const clone = gitCloneRows(git);
		const origin = gitOriginRows(git);

		expect(clone.map((entry) => entry.label)).toEqual(['Branch', 'HEAD', 'Default branch', 'Working tree']);
		expect(origin.map((entry) => entry.label)).toEqual(['Sync', 'Origin', 'Last fetch']);
		// The divergence numbers live inside the sync word, so they are not rows of their own.
		expect(origin.some((entry) => entry.label === 'Ahead' || entry.label === 'Behind')).toBe(false);
		expect(row(origin, 'Sync')).toBe('↑3');
	});

	it('leaves out a row that would only say nothing', () => {
		const bare = gitView({
			dirty: false,
			lastFetchAgeSeconds: undefined,
			originUrl: undefined,
			note: undefined
		});

		expect(row(gitCloneRows(bare), 'Working tree')).toBeUndefined();
		expect(row(gitOriginRows(bare), 'Origin')).toBeUndefined();
		expect(row(gitOriginRows(bare), 'Last fetch')).toBeUndefined();
		expect(gitOriginRows(bare)).toEqual([{ label: 'Sync', value: 'no origin' }]);
		expect(gitCloneRows(null)).toEqual([]);
		expect(gitOriginRows(null)).toEqual([]);
	});

	it('keeps the server note, which is the only thing explaining an empty publish list', () => {
		const unfetched = gitView({
			ahead: undefined,
			behind: undefined,
			unpublished: undefined,
			note: 'fetch to update remote-tracking refs'
		});

		expect(row(gitOriginRows(unfetched), 'Note')).toBe('fetch to update remote-tracking refs');
	});

	it('makes the two values an operator pastes into a shell copyable and readable in full', () => {
		const clone = gitCloneRows(gitView());
		const origin = gitOriginRows(gitView());

		expect(row(clone, 'Branch')).toBe('main');
		expect(clone[0]).toMatchObject({ mono: true, copy: true, hint: ['main'] });
		expect(clone[1].hint).toEqual(['02453e88445ce591e01200c507bce35bc5071656']);
		expect(clone[1].value).toBe('02453e8');
		expect(row(origin, 'Origin')).toBe('git@github.com:russ-p/paseka.git');
		expect(origin[1]).toMatchObject({ mono: true, copy: true });
		// A short sha needs no hint, or the popover would repeat the visible line.
		expect(gitCloneRows(gitView({ headSha: '02453e8' }))[1].hint).toBeUndefined();
	});

	it('names one branch state, in the order the operator acts on it', () => {
		expect(gitBranchState(gitBranch())).toEqual({ status: 'active', label: 'current' });
		// Current wins over merged: you are standing on it, so that is the fact that matters.
		expect(gitBranchState(gitBranch({ merged: true, leftover: true }))).toEqual({
			status: 'active',
			label: 'current'
		});
		expect(gitBranchState(gitBranch({ current: false, leftover: true }))).toEqual({
			status: 'leftover',
			label: 'leftover'
		});
		expect(gitBranchState(gitBranch({ current: false, merged: true }))).toEqual({
			status: 'merged',
			label: 'merged'
		});
		expect(gitBranchState(gitBranch({ current: false }))).toBeNull();
	});

	it('keeps the two branch facts that are not state out of the badge', () => {
		expect(gitBranchFlags(gitBranch())).toBe('default');
		expect(gitBranchFlags(gitBranch({ default: false, worktreePath: '/colony/wt' }))).toBe('worktree');
		expect(
			gitBranchFlags(gitBranch({ default: false, worktreePath: '/colony/wt', current: false }))
		).toBe('worktree');
		expect(gitBranchFlags(gitBranch({ default: false }))).toBe('');
	});

	it('badges a worktree dirty or clean, so neither reads as an empty cell', () => {
		expect(gitWorktreeState(gitWorktree())).toEqual({ status: 'clean', label: 'clean' });
		expect(gitWorktreeState(gitWorktree({ dirty: true }))).toEqual({ status: 'dirty', label: 'dirty' });
	});

	it('says what the Worktrees page holds, and does not pluralise nothing', () => {
		expect(worktreesHeadline(0)).toBe('No isolated worktree exists yet.');
		expect(worktreesHeadline(1)).toBe('One isolated worktree, holding the branch of one trail.');
		expect(worktreesHeadline(2)).toBe('2 isolated worktrees, one per trail.');
	});

	it('names the branches the maintenance sweep is allowed to delete', () => {
		expect(
			gitLeftoverNames([
				gitBranch(),
				gitBranch({ name: 'paseka/a', merged: true, leftover: true }),
				gitBranch({ name: 'paseka/b', merged: true, leftover: true })
			])
		).toEqual(['paseka/a', 'paseka/b']);
		expect(gitLeftoverNames(undefined)).toEqual([]);
	});

	it('offers a row delete on a merged branch the sweep would skip', () => {
		// The gap the row action closes: a `feature/` name is not a `leftover`, so the
		// sweep skips a branch git would happily delete, and the operator who filters down
		// to it has nothing to press.
		const notAName = gitBranch({
			name: 'feature/login',
			current: false,
			default: false,
			merged: true,
			leftover: false
		});

		expect(gitBranchDeletable(notAName)).toBe(true);
		expect(gitLeftoverNames([notAName])).toEqual([]);
	});

	it('refuses a row delete on anything the server would refuse', () => {
		// The same four guards `DeleteBranch` holds, mirrored so the table offers a button
		// only where the answer is yes rather than offering a refusal on every row.
		const deletable = { current: false, default: false, merged: true, leftover: false };
		expect(gitBranchDeletable(gitBranch(deletable))).toBe(true);
		expect(gitBranchDeletable(gitBranch({ ...deletable, default: true }))).toBe(false);
		expect(gitBranchDeletable(gitBranch({ ...deletable, current: true }))).toBe(false);
		expect(gitBranchDeletable(gitBranch({ ...deletable, worktreePath: '/colony/.paseka/worktrees/x' }))).toBe(
			false
		);
		expect(gitBranchDeletable(gitBranch({ ...deletable, merged: false }))).toBe(false);
	});

	it('keeps the default branch out of reach even when it looks deletable', () => {
		const main = gitBranch({ name: 'main', merged: true, default: true, current: true });
		expect(gitBranchDeletable(main)).toBe(false);
	});

	it('reports what a git POST did, preferring git output over the caller word', () => {
		expect(gitActionMessage({ ok: true, message: 'From github.com' }, 'Fetch complete')).toBe(
			'From github.com'
		);
		// `git worktree prune` and `git fetch` print nothing on success, so the fallback carries it.
		expect(gitActionMessage({ ok: true }, 'No orphan worktrees')).toBe('No orphan worktrees');
		expect(gitActionMessage(null, 'Pull complete')).toBe('Pull complete');
	});

	it('names the branches a batch delete lost instead of claiming it worked', () => {
		const partial = gitActionMessage(
			{
				ok: false,
				results: [
					{ name: 'paseka/a', ok: true },
					{ name: 'main', ok: false, error: 'branch is checked out' }
				]
			},
			'Merged leftovers deleted'
		);

		expect(partial).toBe('main: branch is checked out');
		expect(gitActionMessage({ ok: true, results: [{ name: 'paseka/a', ok: true }] }, 'x')).toBe('1 deleted');
		expect(
			gitActionMessage({ ok: false, results: [{ name: 'paseka/a', ok: false }] }, 'x')
		).toBe('paseka/a: failed');
	});

	it('names a button action in the present tense only while it is in flight', () => {
		expect(gitActionLabel('fetch', false)).toBe('Fetch');
		expect(gitActionLabel('fetch', true)).toBe('Fetching…');
		expect(gitActionLabel('prune', false)).toBe('Prune orphans');
		expect(gitActionLabel('prune', true)).toBe('Pruning…');
		expect(gitActionLabel('delete', true)).toBe('Deleting…');
	});
});

describe('formatSize', () => {
	it('picks the unit from the value, because most processes are MiB', () => {
		// The GiB formatter the metric tiles use would print 0.00 GiB down the
		// whole process column and make the rows incomparable. For the same reason
		// this never climbs back to GiB: a column that changes unit halfway down
		// is the thing it exists to prevent.
		expect(formatSize(1_073_741_824)).toBe('1024 MiB');
		expect(formatSize(214_958_080)).toBe('205 MiB');
		expect(formatSize(52_428_800)).toBe('50 MiB');
		expect(formatSize(5_242_880)).toBe('5.0 MiB');
		expect(formatSize(3_145_728)).toBe('3.0 MiB');
		expect(formatSize(65_536)).toBe('64 KiB');
		expect(formatSize(512)).toBe('512 B');
	});

	it('is null when the server could not measure the process', () => {
		expect(formatSize(undefined)).toBeNull();
		expect(formatSize(Number.NaN)).toBeNull();
	});
});

describe('system metric words', () => {
	const host: HostStatus = {
		os: 'linux',
		arch: 'amd64',
		cpus: 8,
		load1: 1.424,
		load5: 0.981,
		load15: 0.612,
		cpuPercent: 18,
		memUsedBytes: 6_442_450_944,
		memTotalBytes: 17_179_869_184,
		memAvailableBytes: 10_737_418_240,
		diskUsedBytes: 42_949_672_960,
		diskTotalBytes: 214_748_364_800
	};

	it('pairs used with total and leaves a half-measured figure unsaid', () => {
		expect(systemMemoryWord(host)).toBe('6.00 GiB / 16.0 GiB');
		expect(systemDiskWord(host)).toBe('40.0 GiB / 200 GiB');
		expect(systemAvailableWord(host)).toBe('10.0 GiB');
		expect(systemMemoryWord({ ...host, memTotalBytes: undefined })).toBeNull();
		expect(systemDiskWord({ ...host, diskUsedBytes: undefined })).toBeNull();
		expect(systemMemoryWord(null)).toBeNull();
	});

	it('reports the three averages together, because a partial set is not a load', () => {
		expect(systemLoadWord(host)).toBe('1.42 / 0.98 / 0.61');
		expect(systemLoadWord({ ...host, load15: undefined })).toBeNull();
		expect(systemLoadWord(null)).toBeNull();
	});

	it('treats a missing cpu percent as the first sample, not a fault', () => {
		// CPU percent is a delta between two /proc/stat reads, so the first poll of a
		// fresh console cannot have one.
		expect(systemCpuPending({ ...host, cpuPercent: undefined })).toBe(true);
		expect(systemCpuPending(host)).toBe(false);
		expect(systemCpuPending(null)).toBe(false);
	});
});

describe('systemIdentityRows', () => {
	it('names the box and offers the values an operator pastes elsewhere', () => {
		const rows = systemIdentityRows(systemView());

		expect(rows.map((row) => row.label)).toEqual([
			'Hostname',
			'Kernel',
			'OS / arch',
			'CPUs',
			'Uptime',
			'Console PID',
			'Go'
		]);
		const hostname = rows[0];
		expect(hostname.value).toBe('apiary');
		expect(hostname.copy).toBe(true);
		expect(hostname.mono).toBe(true);
		expect(rows.find((row) => row.label === 'OS / arch')?.value).toBe('linux / amd64');
		expect(rows.find((row) => row.label === 'CPUs')?.value).toBe('8');
		expect(rows.find((row) => row.label === 'Uptime')?.value).toBe('7d 0h');
		expect(rows.find((row) => row.label === 'Console PID')?.mono).toBe(true);
	});

	it('drops the rows a degraded snapshot could not measure', () => {
		// Off Linux the identity fields still work while load, memory, and the
		// process list do not, so the block must not be padded with dashes.
		const rows = systemIdentityRows({
			os: 'darwin',
			arch: 'arm64',
			cpus: 10,
			consolePid: 4242
		});

		expect(rows.map((row) => row.label)).toEqual(['OS / arch', 'CPUs', 'Console PID']);
	});

	it('is empty with no snapshot at all', () => {
		expect(systemIdentityRows(null)).toEqual([]);
	});
});

describe('liveBeePids', () => {
	const item = (pid: number): AgentItem => ({
		kind: 'afk',
		bee: 'scout',
		pid,
		traceId: 'trace-01a0bd6963faa14f',
		agentId: 'agent-1',
		startedAt: '2026-09-25T18:04:22Z',
		runDir: '/colony/.paseka/runs/trace-01a0bd6963faa14f/agent-1'
	});

	it('marks the adapter pids the Live bees panel reports', () => {
		expect([...liveBeePids([item(4242), item(1187)])]).toEqual([4242, 1187]);
	});

	it('is an empty set when no bee is live, which is not an error', () => {
		expect(liveBeePids(undefined).size).toBe(0);
		expect(liveBeePids([]).size).toBe(0);
	});
});

describe('adapterCLIsNote', () => {
	it('says what the block holds before a probe, because the roster is not a guess', () => {
		// The roster is a fact about the colony, so the note can carry the count
		// before the probe — but it claims nothing about this box, which is what
		// `not probed` says.
		expect(adapterCLIsNote([], false)).toBe('not probed, 4 adapters');
		expect(adapterCLIsNote([adapterCLI(), adapterCLI()], false)).toBe('not probed, 4 adapters');
	});

	it('counts what was found once a probe has answered', () => {
		expect(
			adapterCLIsNote(
				[
					adapterCLI(),
					adapterCLI({ name: 'pi', found: false }),
					adapterCLI({ name: 'claude', found: false }),
					adapterCLI({ name: 'opencode', found: false })
				],
				true
			)
		).toBe('1 of 4 found');
	});

	it('is a count or a caveat, never a sentence', () => {
		expect(adapterCLIsNote([], true)).toBe('0 of 0 found');
		expect(adapterCLIsNote([adapterCLI()], true)).toBe('1 of 1 found');
	});
});

describe('adapterPresenceBadge', () => {
	it('tones the two verdicts the tone table owns rather than the page', () => {
		expect(adapterPresenceBadge(adapterCLI())).toEqual({ status: 'connected', label: 'found' });
		expect(adapterPresenceBadge(adapterCLI({ found: false }))).toEqual({
			status: 'unknown',
			label: 'not found'
		});
	});
});

describe('eventKindLine', () => {
	it('names the contract and the payload kind, which are different things', () => {
		expect(eventKindLine({ type: 'VERIFICATION', payloadKind: 'review.gate' })).toBe(
			'VERIFICATION · review.gate'
		);
	});

	it('leaves the contract alone rather than adding a dangling separator', () => {
		expect(eventKindLine({ type: 'SIGNAL' })).toBe('SIGNAL');
		expect(eventKindLine({ payloadKind: 'seam.note' })).toBe('seam.note');
		expect(eventKindLine({})).toBe('');
	});

	it('says the word once when the contract and the payload kind agree', () => {
		// The dashboard's insight projection carries one word for both, and
		// "INSIGHT · INSIGHT" is the kind of thing a reviewer notices.
		expect(eventKindLine({ type: 'INSIGHT', payloadKind: 'INSIGHT' })).toBe('INSIGHT');
	});
});

describe('activeFilterCount', () => {
	it('counts what narrows the feed and ignores blank fields', () => {
		expect(activeFilterCount({})).toBe(0);
		expect(activeFilterCount({ traceId: 'trace-1' })).toBe(1);
		// A stray space is not a filter, and must not read as one in the summary line.
		expect(activeFilterCount({ traceId: 'trace-1', bee: '  ', type: '' })).toBe(1);
	});
});

describe('eventFilterSummary', () => {
	it('reads as a phrase naming what is narrowing the feed', () => {
		expect(
			eventFilterSummary({ traceId: 'trace-01a0bd6963faa14f', type: 'VERIFICATION', severity: 'high' })
		).toBe('trace-01a0bd6963faa14f · VERIFICATION · severity high');
	});

	it('labels the fields that are not self-describing', () => {
		expect(eventFilterSummary({ taskId: 'task-b2', bee: 'scout', kind: 'seam.note' })).toBe(
			'task task-b2 · scout · kind seam.note'
		);
	});

	it('is empty for the colony-wide feed, so the panel has nothing to say', () => {
		expect(eventFilterSummary({})).toBe('');
	});
});

describe('topologyCounts', () => {
	it('leads with bees, event kinds, and rules', () => {
		expect(topologyCounts(topology())).toEqual([
			{ label: 'Bees', value: '3' },
			{ label: 'Event kinds', value: '5' },
			{ label: 'Rules', value: '5' }
		]);
	});

	it('says nothing before there is a projection', () => {
		expect(topologyCounts(null)).toEqual([]);
	});
});

describe('runEventSummary', () => {
	it('projects a recorded event into a readable feed row', () => {
		expect(
			runEventSummary(
				protocolEvent({
					seq: 4,
					type: 'VERIFICATION',
					createdAt: '2026-09-25T18:04:00Z',
					payload: { kind: 'verification.success', summary: 'All requirements met.', severity: 'high' }
				})
			)
		).toEqual({
			createdAt: '2026-09-25T18:04:00Z',
			traceId: 'trace-01a0bd6963faa14f',
			agentId: 'run-01',
			type: 'VERIFICATION',
			payloadKind: 'verification.success',
			severity: 'high',
			summary: 'All requirements met.'
		});
	});

	it('falls back to the payload fields when an event carries no summary', () => {
		// `trace.title` announces a title and nothing else; a blank row would say
		// less than the payload already does.
		expect(
			runEventSummary(protocolEvent({ payload: { kind: 'trace.title', title: 'Add prune cleanup' } }))
				.summary
		).toBe('title=Add prune cleanup');
	});

	it('renders an event with neither a summary nor scalars as an empty row, not a crash', () => {
		const row = runEventSummary(protocolEvent({ payload: { kind: 'task.ready' } }));

		expect(row.summary).toBe('');
		expect(row.payloadKind).toBe('task.ready');
	});

	it('copes with a payload that is not an object at all', () => {
		expect(runEventSummary(protocolEvent({ payload: 'raw string' })).summary).toBe('');
		expect(runEventSummary(protocolEvent({ payload: undefined })).summary).toBe('');
	});
});

describe('payloadDigest', () => {
	it('lists the payload scalars in a stable order and counts the rest', () => {
		expect(payloadDigest({ kind: 'x', decision: 'grill', confidence: 0.9, extra: 'e' }, 2)).toBe(
			'confidence=0.9 · decision=grill · +1'
		);
	});

	it('reads a payload whose only content is a list of objects', () => {
		// `artifact.written` announces a list and has no top-level scalar, so a
		// scalars-only digest leaves the row blank.
		expect(
			payloadDigest({
				artifacts: [
					{
						artifactKind: 'review-report',
						ref: '.paseka/runs/trace-1/artifacts/review-report.md',
						title: 'Guard Review'
					}
				]
			})
		).toBe('artifacts:review-report · .paseka/runs/trace-1/artifacts/review-report.md · Guard Review');
	});

	it('skips a list of scalars rather than pretending it is a record', () => {
		expect(payloadDigest({ tags: ['a', 'b'] })).toBe('');
	});

	it('is empty for a payload with nothing but a kind', () => {
		expect(payloadDigest({ kind: 'task.ready' })).toBe('');
		expect(payloadDigest(undefined)).toBe('');
	});
});

describe('runDurationMs', () => {
	it('measures a finished run', () => {
		expect(
			runDurationMs({ startedAt: '2026-09-25T18:00:00Z', finishedAt: '2026-09-25T18:02:30Z' })
		).toBe(150_000);
	});

	it('is null while a run is still going, rather than reporting zero', () => {
		// A running run has no finish line, and a duration of zero reads as "instant".
		expect(runDurationMs({ startedAt: '2026-09-25T18:00:00Z', finishedAt: undefined })).toBeNull();
	});

	it('is null for a finish line that precedes the start', () => {
		expect(
			runDurationMs({ startedAt: '2026-09-25T18:02:00Z', finishedAt: '2026-09-25T18:00:00Z' })
		).toBeNull();
	});
});

describe('runIdentityRows', () => {
	it('names the run and links its trail through the caller href builder', () => {
		const rows = runIdentityRows(runSummary(), (id) => `/traces/${id}`);

		expect(rows.find((row) => row.label === 'Trail')).toMatchObject({
			value: 'trace-01a0bd6963faa14f',
			href: '/traces/trace-01a0bd6963faa14f'
		});
		// The agent id and the run directory are what an operator pastes elsewhere.
		expect(rows.find((row) => row.label === 'Agent')?.copy).toBe(true);
		expect(rows.find((row) => row.label === 'Run dir')?.copy).toBe(true);
	});

	it('states the model the run launched with, and the profile that shaped it', () => {
		const rows = runIdentityRows(runSummary());

		// A model id is pasted into a CLI, so it copies; it can also be long enough
		// to truncate at the run detail's two-column width.
		expect(rows.find((row) => row.label === 'Model')).toMatchObject({
			value: 'opencode/space-bunny-free',
			mono: true,
			copy: true,
			hint: ['opencode/space-bunny-free']
		});
		expect(rows.find((row) => row.label === 'Profile')?.value).toBe('opencode');
	});

	it('omits the model row for a run that never reported one', () => {
		// A `script` or `command` bee takes its argv from the bee, so there is no
		// launch model — and the row must be absent rather than naming a default.
		const rows = runIdentityRows(runSummary({ model: undefined, profile: undefined }));
		const labels = rows.map((row) => row.label);

		expect(labels).not.toContain('Model');
		expect(labels).not.toContain('Profile');
	});

	it('leaves the trail unlinked when no builder is given', () => {
		const rows = runIdentityRows(runSummary());

		expect(rows.find((row) => row.label === 'Trail')?.href).toBeUndefined();
	});

	it('drops the rows a run never reported instead of padding with dashes', () => {
		const rows = runIdentityRows(
			runSummary({ intent: undefined, taskId: undefined, providerSessionId: undefined })
		);
		const labels = rows.map((row) => row.label);

		expect(labels).not.toContain('Intent');
		expect(labels).not.toContain('Task');
		expect(labels).not.toContain('Provider session');
		expect(labels).toContain('Duration');
	});

	it('says a run is still running rather than reporting no duration', () => {
		const rows = runIdentityRows(
			runSummary({ state: 'running', finishedAt: undefined })
		);

		expect(rows.find((row) => row.label === 'Duration')?.value).toBe('running');
		expect(rows.find((row) => row.label === 'Finished')).toBeUndefined();
	});

	it('is empty with no run', () => {
		expect(runIdentityRows(null)).toEqual([]);
	});
});

describe('runUsageRows', () => {
	it('lists the tokens a run reported', () => {
		const rows = runUsageRows({ inputTokens: 12_000, outputTokens: 900, cacheReadTokens: 40_000 });

		expect(rows.map((row) => row.label)).toEqual(['Input tokens', 'Output tokens', 'Cache read']);
	});

	it('leaves out a cache half the adapter did not report', () => {
		const rows = runUsageRows({ inputTokens: 10, outputTokens: 2, cacheReadTokens: 0 });

		expect(rows.map((row) => row.label)).toEqual(['Input tokens', 'Output tokens']);
	});

	it('is empty for a run that reported no usage', () => {
		expect(runUsageRows(undefined)).toEqual([]);
	});
});

describe('task formatters', () => {
	it('says the one status an operator cannot read as a single word in words', () => {
		// `waiting_review` is the status a board exists to make visible, so the badge
		// spells it; every other status is already one word and is passed through.
		expect(taskStatusLabel('waiting_review')).toBe('waiting review');
		expect(taskStatusLabel('ready')).toBe('ready');
		// A skipped task is its own neutral word: not `failed`, `cancelled`, or
		// `completed` wearing another label.
		expect(taskStatusLabel('skipped')).toBe('skipped');
		expect(taskStatusLabel('')).toBe('unknown');
	});

	it('marks a deferred dispatch beside a true task status', () => {
		expect(taskDispatchPendingLabel(true)).toBe('dispatch pending');
		expect(taskDispatchPendingLabel(false)).toBeNull();
		expect(taskDispatchPendingLabel(undefined)).toBeNull();
		expect(pendingDispatchCountLabel(1)).toBe('1 dispatch pending');
		expect(pendingDispatchCountLabel(3)).toBe('3 dispatches pending');
	});

	it('tags a phase only when it is not work, because work is every row', () => {
		expect(taskPhaseLabel('work')).toBe('');
		expect(taskPhaseLabel(undefined)).toBe('');
		expect(taskPhaseLabel('closing')).toBe('closing');
		expect(taskPhaseLabel('merge')).toBe('merge');
	});

	it('labels a trail stage only when it is not work', () => {
		expect(trailStageLabel('work')).toBe('');
		expect(trailStageLabel('')).toBe('');
		expect(trailStageLabel('closing')).toBe('closing');
		// The gate has no active run, so the stage is the only badge that says why
		// the trail still matters.
		expect(trailStageLabel('gate')).toBe('gate');
		expect(trailStageLabel('delivered')).toBe('delivered');
	});

	it('says what a review policy means rather than printing the enum', () => {
		expect(taskReviewLabel('none')).toBe('not gated');
		expect(taskReviewLabel(undefined)).toBe('not gated');
		expect(taskReviewLabel('required')).toBe('required');
		// The final gate is the one that holds the whole trail, so it says so.
		expect(taskReviewLabel('final')).toBe('final gate');
	});

	it('names a task by its title, falling back to the id when there is none', () => {
		expect(taskTitle(taskListItem())).toBe('Wire the export format flag');
		expect(taskTitle(taskListItem({ title: '' }))).toBe('task-01');
	});

	it('puts the second line of a card in the order an operator reads it', () => {
		expect(taskRowMeta(taskListItem())).toBe('builder · api · 0 runs');
		expect(taskRowMeta(taskListItem({ sector: undefined, runCount: 1 }))).toBe('builder · 1 run');
		expect(taskRowMeta(taskListItem({ bee: undefined, sector: undefined, runCount: 2 }))).toBe(
			'2 runs'
		);
	});

	it('leaves dependencies out of the card\'s second line, because the badge has them', () => {
		// The card prints `after task-01, task-02` as its own badge already, and a
		// dependency printed twice on one card is noise rather than emphasis.
		expect(taskRowMeta(taskListItem({ dependsOn: ['task-01', 'task-02'], runCount: 3 }))).toBe(
			'builder · api · 3 runs'
		);
	});

	it('does not repeat a card\'s id line when the title already is the id', () => {
		expect(taskCardShowsId(taskListItem())).toBe(true);
		// A task the ledger named after its own trail arrives with title === taskId,
		// and printing it twice says nothing twice.
		expect(
			taskCardShowsId(taskListItem({ title: 'trace-01', taskId: 'trace-01' }))
		).toBe(false);
		// An empty title is printed as the id, so the id line would repeat that too.
		expect(taskCardShowsId(taskListItem({ title: '', taskId: 'task-01' }))).toBe(false);
	});

	it('leaves out identity rows a task does not carry', () => {
		const rows = taskIdentityRows(
			taskDetail({ sector: undefined, intent: undefined, commit: undefined })
		);
		const labels = rows.map((row) => row.label);

		// A row with nothing in it is noise, and every one of these is optional on the
		// wire: a task planned by a planner may have no sector, and one that has not
		// finished has no commit.
		expect(labels).not.toContain('Sector');
		expect(labels).not.toContain('Intent');
		expect(labels).not.toContain('Commit');
		expect(labels).toContain('Trail');
		expect(labels).toContain('Task');
	});

	it('offers the trail id a way out through the caller\'s builder', () => {
		const rows = taskIdentityRows(taskDetail(), (id) => `/traces/${id}`);

		expect(rows[0]).toEqual({
			label: 'Trail',
			value: 'trace-01a0bd6963faa14f',
			mono: true,
			href: '/traces/trace-01a0bd6963faa14f'
		});
		// The base path belongs to the caller, so a formatter never builds a URL.
		expect(taskIdentityRows(taskDetail())[0].href).toBeUndefined();
	});

	it('spells out the workspace, because isolated and root mean opposite things', () => {
		expect(
			taskIdentityRows(taskDetail({ proposalWorkspace: 'root' })).find(
				(row) => row.label === 'Workspace'
			)
		).toMatchObject({ value: 'root checkout' });
		expect(
			taskIdentityRows(taskDetail()).find((row) => row.label === 'Workspace')
		).toMatchObject({ value: 'isolated' });
	});

	it('says which ledger answered, because disk and JetStream are different facts', () => {
		expect(
			taskIdentityRows(taskDetail({ source: 'jetstream-kv' })).find(
				(row) => row.label === 'Ledger'
			)
		).toMatchObject({ value: 'jetstream kv' });
		expect(
			taskIdentityRows(taskDetail({ source: 'filesystem' })).find(
				(row) => row.label === 'Ledger'
			)
		).toMatchObject({ value: 'filesystem' });
	});

	it('returns nothing for a task that is not loaded', () => {
		expect(taskIdentityRows(null)).toEqual([]);
	});

	it('puts a linked run\'s time and directory on one line', () => {
		const run = (taskDetail().runs ?? [])[0];
		expect(taskRunMeta(run)).toContain('.paseka/runs/trace-01a0bd6963faa14f/run-02');
		// A run with neither a start time nor a directory leaves no empty separator.
		expect(taskRunMeta({ agentId: 'run-01' })).toBe('');
	});
});

describe('session formatting', () => {
	it('reads a stopped session as stopped, not as a failure', () => {
		// The legacy badged `cancelled` with the `failed` class, so stopping a session
		// and watching one crash were the same red badge.
		expect(sessionStateLabel(session({ active: true, state: 'active' }))).toBe('running');
		expect(sessionStateLabel(session({ active: false, state: 'completed' }))).toBe('completed');
		expect(sessionStateLabel(session({ active: false, state: 'cancelled' }))).toBe('stopped');
		expect(sessionStateLabel(session({ active: false, state: 'failed' }))).toBe('failed');
		expect(sessionStateLabel(session({ active: false, state: '' }))).toBe('unknown');
	});

	it('measures a running session against now, and a finished one against its end', () => {
		const started = '2026-09-25T18:01:00Z';
		const done = session({
			active: false,
			state: 'completed',
			startedAt: started,
			finishedAt: '2026-09-25T18:11:30Z'
		});
		expect(sessionDuration(done)).toBe('10m 30s');

		// A session with no end has not ended: the elapsed time is the only honest number.
		const live = session({ active: true, startedAt: '2026-09-25T18:01:00Z' });
		expect(sessionDuration(live, Date.parse('2026-09-25T18:01:45Z'))).toBe('45s');
		expect(sessionDuration(session({ startedAt: 'not a date' }))).toBe('—');
	});

	it('shows the adapter, because resume eligibility is decided by it', () => {
		// The legacy read `adapter` on every poll and never rendered it, so a session that
		// could not be resumed gave no clue why.
		const rows = sessionIdentityRows(session({ adapter: 'opencode' }));
		expect(rows.find((row) => row.label === 'Adapter')?.value).toBe('opencode');
		expect(rows.map((row) => row.label)).toContain('Duration');
	});

	it('explains every reason a session cannot be resumed', () => {
		expect(sessionResumeBlocker(session({ adapter: 'pi' }))).toMatch(/does not support resuming/);
		expect(
			sessionResumeBlocker(session({ adapter: 'cursor', providerSessionId: undefined }))
		).toMatch(/never reported a session id/);
		// Both halves present is the only resumable shape, and then there is nothing to say.
		expect(sessionResumeBlocker(session({ adapter: 'cursor', providerSessionId: 'prov-1' }))).toBe('');
	});

	it('accepts every OpenCode name for resume controls', () => {
		for (const adapter of ['cursor', 'opencode', 'opencodev1', 'opencodev2']) {
			expect(sessionResumable(session({ adapter }))).toBe(true);
		}
		expect(sessionResumable(session({ adapter: 'pi' }))).toBe(false);
	});

	it('turns a relay refusal into something an operator can act on', () => {
		// These are the two reasons the server sends, captured from a live console against
		// a session owned by another process: the socket opens, the server reports
		// `exited` with the reason, and closes 1008 with the same text.
		expect(
			sessionRelayBlocker('sessions: session "01a0b84b39c3b538" not active in this process')
		).toMatch(/another process/);
		expect(
			sessionRelayBlocker('sessions: session "agent-1" has no pty hub (not detached)')
		).toMatch(/no terminal relay/);
		// An unrecognised reason is passed through rather than swallowed: the operator can
		// read it and report it, where a generic message would hide the actual failure.
		expect(sessionRelayBlocker('pty read error: broken pipe')).toBe('pty read error: broken pipe');
		expect(sessionRelayBlocker('')).toBe('');
	});

	it('summarises a row with the adapter, which is what tells two sessions apart', () => {
		// Two sessions from the same bee are told apart by the agent, not the date: the
		// legacy row showed the bee, the id, and the time, and the id was the only one
		// that differed usefully.
		const row = session({
			bee: 'builder',
			adapter: 'cursor',
			active: false,
			state: 'completed',
			startedAt: '2026-09-25T18:01:00Z',
			finishedAt: '2026-09-25T18:01:30Z'
		});
		expect(sessionRowMeta(row)).toBe('builder · cursor · 30s');
	});
});

describe('beeIntents', () => {
	const bee = (overrides: Partial<Bee>): Bee => ({
		role: 'builder',
		adapter: 'cursor',
		promptTemplate: 'builder.md',
		worktree: true,
		intents: ['bugfix', 'feature'],
		...overrides
	});

	it('answers a bee that declares no intents, because the server sends null for one', () => {
		// `console.BeeView.Intents` carries no `omitempty`, so the nil slice that
		// `prompts.DiscoverIntents` returns for a bee with no templates arrives as `null`
		// — and reading `.length` on it took down the page that rendered it.
		expect(beeIntents(bee({ intents: null }))).toEqual([]);
		expect(beeIntents(bee({ intents: null, defaultIntent: 'general' }))).toEqual(['general']);
	});

	it('folds in a default intent the discovery did not report', () => {
		// A colony can name a default that is not among the discovered templates, and a
		// launch form that cannot offer it cannot launch under it.
		expect(beeIntents(bee({ defaultIntent: 'general' }))).toEqual(['bugfix', 'feature', 'general']);
	});

	it('does not repeat a default that is already listed, or invent a blank one', () => {
		expect(beeIntents(bee({ intents: ['bugfix'], defaultIntent: 'bugfix' }))).toEqual(['bugfix']);
		expect(beeIntents(bee({ defaultIntent: '' }))).toEqual(['bugfix', 'feature']);
	});

	it('answers for no bee at all, which is the state before one is chosen', () => {
		expect(beeIntents(null)).toEqual([]);
		expect(beeIntents(undefined)).toEqual([]);
	});
});

describe('bee formatters', () => {
	const rosterBee = (overrides: Partial<Bee> = {}): Bee => ({
		role: 'builder',
		adapter: 'cursor',
		promptTemplate: 'builder.md',
		sector: 'api',
		worktree: true,
		intents: ['bugfix', 'feature', 'general'],
		interactive: true,
		lastRun: { traceId: 'trace-1', agentId: 'builder-1', state: 'completed', startedAt: '2026-09-27T09:12:03Z' },
		...overrides
	});
	const agent = (overrides: Partial<AgentItem> = {}): AgentItem => ({
		kind: 'afk',
		bee: 'builder',
		pid: 4242,
		traceId: 'trace-1',
		agentId: 'builder-1',
		startedAt: '2026-09-27T09:12:03Z',
		runDir: '/colony/.paseka/runs/trace-1/builder-1',
		...overrides
	});

	it('joins a bee\'s intents into one cell, comma-separated as a set of identifiers', () => {
		expect(beeIntentsLabel(rosterBee({ intents: ['bugfix', 'feature', 'general'] }))).toBe(
			'bugfix, feature, general'
		);
	});

	it('dashes a bee with no vocabulary rather than leaving a cell blank', () => {
		// A blank cell is what a row still loading looks like, and `traceBees` made
		// the same choice for a trail that has not picked a worker.
		expect(beeIntentsLabel(rosterBee({ intents: null }))).toBe('—');
		expect(beeIntentsLabel(rosterBee({ intents: [] }))).toBe('—');
		expect(beeIntentsLabel(null)).toBe('—');
	});

	it('counts a default intent the discovery did not report, because the cell folds it in', () => {
		expect(beeIntentsLabel(rosterBee({ intents: null, defaultIntent: 'general' }))).toBe('general');
	});

	it('reads an absent interactive flag as interactive, since the picker omits it', () => {
		expect(beeIsInteractive(rosterBee({ interactive: undefined }))).toBe(true);
		expect(beeIsInteractive(rosterBee({ interactive: true }))).toBe(true);
		expect(beeIsInteractive(rosterBee({ interactive: false }))).toBe(false);
	});

	it('asks a headless run for a task unless the bee is a script', () => {
		// A script bee runs the command in its own YAML, so an empty run is a run.
		expect(beeNeedsTask(rosterBee({ adapter: 'script' }))).toBe(false);
		expect(beeNeedsTask(rosterBee({ adapter: 'cursor' }))).toBe(true);
		// Not the same test as `beeIsInteractive`: a session is a different launch.
		expect(beeIsInteractive(rosterBee({ adapter: 'script', interactive: false }))).toBe(false);
		// An adapter this console has never heard of cannot be asked, so it is given
		// the task it would need — a refused form beats a run that dies in dispatch.
		expect(beeNeedsTask(rosterBee({ adapter: 'mystery' }))).toBe(true);
		expect(beeNeedsTask(null)).toBe(true);
	});

	it('counts a bee\'s live processes, and answers zero for an absent frame', () => {
		const items = [agent(), agent({ pid: 4243, agentId: 'builder-2' }), agent({ bee: 'drone' })];
		expect(beeLiveCount(items, 'builder')).toBe(2);
		expect(beeLiveCount(items, 'sweeper')).toBe(0);
		expect(beeLiveCount(undefined, 'builder')).toBe(0);
		expect(beeLiveCount([], 'builder')).toBe(0);
	});

	it('names where a bee works, because `worktree: false` writes to the colony root', () => {
		expect(beeWorkspaceLabel(rosterBee({ worktree: true }))).toBe('worktree');
		expect(beeWorkspaceLabel(rosterBee({ worktree: false }))).toBe('colony root');
	});

	it('dashes a bee that has never run, and otherwise prints the run\'s own start time', () => {
		expect(beeLastRunLabel(rosterBee({ lastRun: undefined }))).toBe('—');
		expect(beeLastRunLabel(rosterBee())).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
	});

	it('names the colony in a sentence, with the empty case as its own claim', () => {
		// A colony with no bee has been offered no work at all, which is not the same
		// statement as a roster of several with none of them live.
		expect(beesHeadline(0)).toBe('No bee is registered in this colony.');
		expect(beesHeadline(1)).toBe('One bee, with the adapter and prompt vocabulary it works through.');
		expect(beesHeadline(4)).toBe('4 bees, each with the adapter and prompt vocabulary it works through.');
	});

	it('names a source in the words an operator would use', () => {
		expect(configSourceLabel({ value: 'x', source: 'config.yaml' })).toBe('config.yaml');
		expect(configSourceLabel({ value: 'x', source: 'default' })).toBe('the default');
		expect(configSourceLabel({ value: '', source: 'unset' })).toBe('not written');
		expect(configSourceLabel({ value: 'x', source: 'env:PASEKA_NATS_URL' })).toBe('$PASEKA_NATS_URL');
		expect(configSourceLabel({ value: 'x', source: 'flag' })).toBe('a command-line flag');
		expect(configSourceLabel(null)).toBe('not written');
	});

	it('separates a value someone wrote from one the code supplied', () => {
		// The home config needs no annotation: it is what an operator editing the
		// file expects. Everything else is the surprising case.
		expect(configValueText({ value: 'nats://127.0.0.1:4222', source: 'config.yaml' })).toBe(
			'nats://127.0.0.1:4222'
		);
		expect(configValueText({ value: 'paseka.demo', source: 'colony.yaml' })).toBe('paseka.demo');
		// A default nobody wrote, an env var that outranks the file, and an unset
		// value each say so in the cell rather than in a hover.
		expect(configValueText({ value: 'agent', source: 'default' })).toBe('agent (the default)');
		expect(configValueText({ value: 'nats://x:4222', source: 'env:PASEKA_NATS_URL' })).toBe(
			'nats://x:4222 ($PASEKA_NATS_URL)'
		);
		expect(configValueText({ value: '', source: 'unset' })).toBe('not set');
		// A value the server paired with no source is contradictory, so the value
		// wins and the source is still said rather than dropped.
		expect(configValueText({ value: 'x', source: 'unset' })).toBe('x (not written)');
		expect(configValueText(null)).toBe('not set');
	});

	it('knows which values something else already owns', () => {
		// An env var and a flag both outrank the machine-local file, and that is
		// the case a write has to refuse rather than silently ignore.
		expect(configIsOverridden({ value: 'x', source: 'env:PASEKA_NATS_URL' })).toBe(true);
		expect(configIsOverridden({ value: 'x', source: 'flag' })).toBe(true);
		expect(configIsOverridden({ value: 'x', source: 'config.yaml' })).toBe(false);
		expect(configIsOverridden({ value: '', source: 'unset' })).toBe(false);
		expect(configIsOverridden(null)).toBe(false);
	});

	it('explains a source in a hint only when the hint adds something', () => {
		expect(configSourceHint({ value: 'x', source: 'config.yaml' })).toEqual([]);
		expect(configSourceHint(null)).toEqual([]);
		expect(configSourceHint({ value: 'x', source: 'default' })[0]).toBe(
			'Not set in the config — using the default.'
		);
		expect(configSourceHint({ value: 'x', source: 'unset' })[0]).toBe('Not set in the config.');
		expect(configSourceHint({ value: 'x', source: 'env:PASEKA_NATS_URL' })[0]).toContain(
			'Editing the file will not change it'
		);
	});

	it('says the transport in three forms rather than showing a URL', () => {
		expect(
			configNatsHeadline({ url: { value: '', source: 'unset' }, subjectPrefix: { value: 'p', source: 'default' } })
		).toBe('NATS is not configured, so nothing is connected.');
		expect(
			configNatsHeadline({ url: { value: 'nats://x:4222', source: 'config.yaml' }, subjectPrefix: { value: 'p', source: 'default' } })
		).toContain('configured in the home config');
		expect(configNatsHeadline(null)).toContain('not configured');
		// The overridden case is named outright: an operator who edits the file while
		// the env var is set needs to be told the file is not consulted.
		expect(
			configNatsHeadline({ url: { value: 'nats://x:4222', source: 'env:PASEKA_NATS_URL' }, subjectPrefix: { value: 'p', source: 'default' } })
		).toContain('$PASEKA_NATS_URL');
	});

	it('names an adapter credential without ever printing a key', () => {
		expect(configApiKeyLabel(configAdapter({ apiKeyEnv: { value: 'CURSOR_API_KEY', source: 'default' }, apiKeySet: true }))).toBe(
			'CURSOR_API_KEY'
		);
		expect(configApiKeyLabel(configAdapter({ apiKeyEnv: { value: 'CURSOR_API_KEY', source: 'default' }, apiKeySet: false }))).toBe(
			'CURSOR_API_KEY (not set)'
		);
		expect(configApiKeyLabel(configAdapter({ apiKeyEnv: { value: '', source: 'unset' } }))).toBe('No key');
		expect(configApiKeyLabel(null)).toBe('No key');
	});

	it('reads a push mode as delivering or not', () => {
		expect(configNotifyEnabled('sound')).toBe(true);
		expect(configNotifyEnabled('silent')).toBe(true);
		expect(configNotifyEnabled('off')).toBe(false);
		// A blank mode is not a delivery: `??` alone would let the empty string
		// through and report a push nobody configured.
		expect(configNotifyEnabled('')).toBe(false);
		expect(configNotifyEnabled(null)).toBe(false);
	});

	it('names the gate in three forms, an absent one included', () => {
		// `telegram.Load` errors on a missing file and on `enabled: false`, so a page
		// that inherited that would render "switched off" as a failed read.
		expect(configTelegramHeadline(colonyConfig().telegram)).toContain('will push');
		expect(configTelegramHeadline(colonyConfig({ telegram: { ...colonyConfig().telegram, enabled: false } }).telegram)).toBe(
			'The gate is configured and switched off.'
		);
		expect(configTelegramHeadline(colonyConfig({ telegram: { ...colonyConfig().telegram, present: false } }).telegram)).toContain(
			'No telegram.yaml'
		);
		expect(configTelegramHeadline(null)).toContain('No telegram.yaml');
	});

	it('names the profile in force and says when there is none', () => {
		expect(configProfileLabel(colonyConfig())).toBe('No profile selected');
		expect(
			configProfileLabel(colonyConfig({ profile: { ...colonyConfig().profile, selected: { value: 'homelab', source: 'config.yaml' } } }))
		).toBe('homelab');
		expect(configProfileLabel(null)).toBe('No profile selected');
	});
});

describe('build stamp', () => {
	it('shows the whole line when the menu is labelled and the commit alone in the rail', () => {
		// The rail is 16 characters wide: a version and a sha together would overflow
		// it, and a truncated version is worse than a commit the operator recognises.
		expect(versionStamp(buildView(), true)).toBe('0.5.0+67730c4');
		expect(versionStamp(buildView(), false)).toBe('67730c4');
	});

	it('says nothing before the stamp arrives, because a dash would read as an answer', () => {
		expect(versionStamp(null, true)).toBe('');
		expect(versionStamp(null, false)).toBe('');
		// An unstamped build has no commit to abbreviate either.
		expect(versionStamp(buildView({ commit: undefined, shortCommit: undefined, display: 'dev' }), false)).toBe('');
	});

	it('carries the unabbreviated commit in the tooltip, because that is what gets pasted', () => {
		const tooltip = versionTooltip(buildView());
		expect(tooltip).toContain('0.5.0+67730c4');
		expect(tooltip).toContain('67730c4da70fbd912a575fe614e5e248c402fdf0');
		expect(tooltip).toContain('go1.25.1');
		// A release needs no warning, so it gets none.
		expect(tooltip).not.toContain('not a tagged release');
	});

	it('says which kind of build it is, and warns about a dirty one', () => {
		// Both notes are the reason the stamp exists: a report against a development
		// build is only actionable if the reader knows that before reading the log.
		const tooltip = versionTooltip(buildViewDev({ dirty: true }));
		expect(tooltip).toContain('not a tagged release');
		expect(tooltip).toContain('dirty tree');
		expect(versionTooltip(null)).toBe('');
	});
});

describe('skill formatting', () => {
	it('folds a state and its reason into one phrase that cannot lose the reason', () => {
		expect(skillStateLabel(skillRow())).toBe('ok');
		expect(skillStateLabel(skillRow({ state: 'invalid', reason: 'SKILL.md is missing' }))).toBe(
			'invalid: SKILL.md is missing'
		);
		expect(skillStateLabel({ state: 'disabled', reason: '' })).toBe('disabled');
		// An empty state from an older server is legible rather than blank.
		expect(skillStateLabel({ state: '', reason: '' })).toBe('unknown');
	});

	it('joins the resolved roles and dashes an unassigned skill', () => {
		expect(skillRolesLabel(['builder', 'docs'])).toBe('builder, docs');
		// The server expands patterns, so a `*` here would mean the resolver leaked
		// a pattern into the listing; the formatter must not invent one either.
		expect(skillRolesLabel([])).toBe('—');
		expect(skillRolesLabel(null)).toBe('—');
	});

	it('says provenance the way an operator reads it', () => {
		expect(skillProvenanceLabel('hand')).toBe('hand-written');
		expect(skillProvenanceLabel('proposal')).toBe('proposed');
		expect(skillProvenanceLabel('nuc')).toBe('nuc');
		expect(skillProvenanceLabel('')).toBe('hand-written');
	});

	it('names a trial destination and a refusal reason in the state cell', () => {
		expect(skillProposalStateLabel(skillProposal())).toBe('pending');
		expect(
			skillProposalStateLabel(skillProposal({ state: 'trialled', destination: 'trace-beta' }))
		).toBe('trialled: trace-beta');
		expect(skillProposalStateLabel(skillProposal({ state: 'refused', reason: 'not a procedure' }))).toBe(
			'refused: not a procedure'
		);
		// A reason or destination that is absent leaves the state word alone.
		expect(skillProposalStateLabel({ state: 'trialled', destination: '' })).toBe('trialled');
	});

	it('formats proposal times locally and dashes an absent one', () => {
		expect(skillProposalTimeLabel('2026-11-07T10:00:00Z')).toMatch(
			/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/
		);
		expect(skillProposalTimeLabel(undefined)).toBe('—');
	});

	it('gives the empty store and the empty proposal pane a sentence each', () => {
		expect(skillStoreHeadline(0)).toBe('No skill is in the store yet.');
		expect(skillStoreHeadline(1)).toContain('One procedure');
		expect(skillStoreHeadline(3)).toContain('3 procedures');
		expect(skillProposalsHeadline(0)).toBe('No proposal is on record.');
		expect(skillProposalsHeadline(1)).toContain('One proposal');
		expect(skillProposalsHeadline(2)).toContain('2 proposals');
	});
});
