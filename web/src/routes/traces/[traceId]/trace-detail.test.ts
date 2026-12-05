import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import TraceDetail from './TraceDetail.svelte';
import { createTraceStore, type TraceStore } from '$lib/stores/trace.svelte';
import { createToastStore, type ToastStore } from '$lib/stores/toast.svelte';
import { ApiError } from '$lib/api/client';
import { artifactView, bee, conditionDecision, conditionDecisions, eventFeedItem, session, traceDetail } from '../../../tests/fixtures';
import type {
	ArtifactView,
	ConditionDecisions,
	EnergyAddResult,
	TraceDetail as TraceDetailPayload
} from '$lib/api/types';

/**
 * A launch navigates, and a test renderer has no router: `goto` is recorded rather
 * than followed, so the test can assert the drawer went to the session it started.
 */
const goto = vi.fn(async () => {});
vi.mock('$app/navigation', () => ({
	goto: (...args: unknown[]) => goto(...(args as [])),
	replaceState: (url: string | URL, state: App.PageState) =>
		window.history.replaceState(state, '', url)
}));

const traceId = 'trace-01a0bd6963faa14f';

function harness(overrides: {
	detail?: () => Promise<TraceDetailPayload>;
	artifacts?: () => Promise<ArtifactView[]>;
	conditions?: () => Promise<ConditionDecisions>;
	topUpEnergy?: (traceId: string, amount: number) => Promise<EnergyAddResult>;
	awaitingTrailMs?: number;
} = {}) {
	const store = createTraceStore({
		loadTrace: overrides.detail ?? (async () => traceDetail()),
		loadArtifacts: overrides.artifacts ?? (async () => [artifactView()]),
		loadConditions: overrides.conditions ?? (async () => conditionDecisions()),
		topUpEnergy: overrides.topUpEnergy,
		pollIntervalMs: 0,
		awaitingTrailMs: overrides.awaitingTrailMs
	});
	const toasts = createToastStore(0);
	return { store, toasts };
}

/** The trail header: the back link, the title, the badges, and the summary. */
function header(): HTMLElement {
	return screen.getByRole('heading', { level: 1 }).closest('header') as HTMLElement;
}

/** One `Section` by its deep-link id, so a note in the title cannot break a name match. */
async function section(id: string): Promise<HTMLElement> {
	await waitFor(() => expect(document.querySelector(`#${id}`)).toBeInTheDocument());
	return document.querySelector(`#${id}`) as HTMLElement;
}

function renderDetail(
	overrides: Parameters<typeof harness>[0] = {}
): { store: TraceStore; toasts: ToastStore } {
	const props = harness(overrides);
	render(TraceDetail, { traceId, ...props });
	return props;
}

afterEach(() => {
	vi.unstubAllGlobals();
	goto.mockClear();
});

describe('trace detail', () => {
	it('heads the page with the trail title, a way back, and a way into the timeline', async () => {
		renderDetail();

		expect(await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 })).toBeInTheDocument();
		expect(screen.getByRole('link', { name: '← Traces' })).toHaveAttribute('href', '/traces');
		expect(screen.getByRole('link', { name: 'Open timeline' })).toHaveAttribute(
			'href',
			`/timeline?trace=${traceId}`
		);
		expect(screen.getByText(/Move adapter construction behind one interface/)).toBeInTheDocument();
	});

	it('shares one desktop row between the identity block and the honey reserve', async () => {
		renderDetail();

		const trail = await section('trace-trail');
		const honey = await section('trace-honey');
		// jsdom does not lay out, so the contract is the grid wrapper, not the geometry.
		const row = trail.parentElement as HTMLElement;
		expect(row).toBe(honey.parentElement);
		expect(row.className).toContain('grid-cols-1');
		expect(row.className).toContain('lg:grid-cols-3');
		// Two thirds to identity, one third to the reserve.
		expect(trail.className).toContain('lg:col-span-2');
		expect(honey.className).not.toContain('col-span');
	});

	it('summarises the trail in the Trail block rather than a header panel', async () => {
		renderDetail();

		const block = await section('trace-trail');
		expect(within(block).getByText(traceId)).toBeInTheDocument();
		expect(within(block).getByText('builder')).toBeInTheDocument();
		expect(within(block).getByText('4')).toBeInTheDocument();
		expect(within(block).getByText('2')).toBeInTheDocument();
	});

	it('offers the trail id and the worktree coordinates on the clipboard', async () => {
		// What is copyable is what an operator pastes elsewhere: the trail id into
		// a CLI, the worktree path and base SHA into a shell. A count has no use
		// off the page, so the honey reserve carries no copy button.
		const user = userEvent.setup();
		const writeText = vi.fn(async () => {});
		Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
		renderDetail();
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });

		const trail = await section('trace-trail');
		await user.click(within(trail).getByRole('button', { name: 'Copy trace' }));

		expect(writeText).toHaveBeenCalledWith(traceId);
		expect(within(trail).getByRole('button', { name: 'Trace copied' })).toBeInTheDocument();
		expect(
			within(await section('trace-honey')).queryByRole('button', { name: /^Copy/ })
		).not.toBeInTheDocument();

		const worktree = await section('trace-worktree');
		// Branch and Created are read here and used nowhere else.
		expect(within(worktree).getAllByRole('button', { name: /^Copy/ })).toHaveLength(2);
		await user.click(within(worktree).getByRole('button', { name: 'Copy path' }));
		await user.click(within(worktree).getByRole('button', { name: 'Copy base sha' }));

		expect(writeText).toHaveBeenCalledWith('.paseka/worktrees/trace-01a0bd6963faa14f');
		expect(writeText).toHaveBeenCalledWith('03cd2afb188522ea31ae662dc9d7300883a7f531');
		expect(within(worktree).getByRole('button', { name: 'Base SHA copied' })).toBeInTheDocument();
	});

	it('offers no copy button for a worktree that has no base SHA', async () => {
		renderDetail({
			detail: async () =>
				traceDetail({
					worktree: {
						traceId,
						path: '.paseka/worktrees/trace-01a0bd6963faa14f',
						baseSha: '',
						branch: 'paseka/trace-01a0bd6963faa14f',
						createdAt: '2026-09-25T17:38:00Z'
					}
				})
		});
		await screen.findByText('8 / 12');
		await userEvent.setup().click(screen.getByText('Worktree'));

		const worktree = await section('trace-worktree');
		expect(within(worktree).getByRole('button', { name: 'Copy path' })).toBeInTheDocument();
		expect(within(worktree).queryByRole('button', { name: 'Copy base sha' })).not.toBeInTheDocument();
		expect(within(worktree).getAllByRole('button', { name: /^Copy/ })).toHaveLength(1);
	});

	it('badges the standing flag and speaks up only when the trail has news', async () => {
		const { unmount } = render(TraceDetail, {
			traceId,
			...harness({ detail: async () => traceDetail({ standing: true, hasActive: false, hasFailures: false }) })
		});
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		expect(within(header()).getByText('standing')).toBeInTheDocument();
		expect(within(header()).queryByText('active')).not.toBeInTheDocument();
		unmount();

		renderDetail();
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		expect(within(header()).getByText('active')).toBeInTheDocument();
	});

	it('labels the header with the open-failure count and keeps a record problem as a detail flag', async () => {
		const { unmount } = render(TraceDetail, {
			traceId,
			...harness({
				detail: async () =>
					traceDetail({ hasActive: false, hasFailures: true, openFailures: 2, recordProblem: true })
			})
		});
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		// Both axes: the count is the badge and the integrity problem is not a
		// second header badge.
		expect(within(header()).getByText('2 failures')).toHaveClass('badge-error');
		expect(within(header()).queryByText('record error')).not.toBeInTheDocument();
		// The Trail block's Flags row carries both, the count first.
		expect(await section('trace-trail')).toHaveTextContent('2 failures, record error');
		unmount();

		// A record-only trail names the integrity problem in its badge.
		renderDetail({
			detail: async () =>
				traceDetail({ hasActive: false, hasFailures: true, openFailures: 0, recordProblem: true })
		});
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		expect(within(header()).getByText('record error')).toHaveClass('badge-error');
		expect(await section('trace-trail')).toHaveTextContent('record error');
	});

	it('stays quiet in the header for a healed trail and keeps a quiet resolved hint in its flags', async () => {
		renderDetail({
			detail: async () => traceDetail({ hasActive: false, hasFailures: true, openFailures: 0 })
		});
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });

		// The historical flag is no longer a badge anywhere on the page.
		expect(within(header()).queryByText(/failure/)).not.toBeInTheDocument();
		expect(within(header()).queryByText('record error')).not.toBeInTheDocument();

		const block = await section('trace-trail');
		expect(block).toHaveTextContent('resolved failures');
		// The hint is ordinary text, never a badge and never the failure colour.
		const hint = within(block).getByText('resolved failures');
		expect(hint).not.toHaveClass('badge');
		expect(hint).not.toHaveClass('badge-error');
		expect(hint).not.toHaveClass('text-error');
	});

	it('offers the honey top-ups and reports the outcome through a toast', async () => {
		const user = userEvent.setup();
		const topUpEnergy = vi.fn(async () => ({
			traceId,
			amount: 5,
			energyBudget: 12,
			energyRemaining: 12,
			energyAdded: 5,
			energyAllocated: 12,
			lowEnergy: false
		}));
		const { toasts } = renderDetail({ topUpEnergy });

		expect(await screen.findByText('8 / 12')).toBeInTheDocument();
		await user.click(screen.getByRole('button', { name: '+5' }));

		await waitFor(() => expect(topUpEnergy).toHaveBeenCalledWith(traceId, 5));
		expect(toasts.items[0]).toMatchObject({ tone: 'success', message: 'Honey reserve topped up by +5' });
		expect(await screen.findByText('12 / 12')).toBeInTheDocument();
	});

	it('keeps the reserve on screen and toasts the reason when a top-up fails', async () => {
		const user = userEvent.setup();
		const { toasts } = renderDetail({
			topUpEnergy: async () => {
				throw new Error('honey reserve not configured');
			}
		});

		await screen.findByText('8 / 12');
		await user.click(screen.getByRole('button', { name: '+1' }));

		await waitFor(() => expect(toasts.items).toHaveLength(1));
		expect(toasts.items[0]).toMatchObject({ tone: 'error', message: 'honey reserve not configured' });
		expect(screen.getByText('8 / 12')).toBeInTheDocument();
	});

	it('opens a comb file in a modal and reads its body on demand', async () => {
		const user = userEvent.setup();
		const fetchMock = vi.fn(
			async () => new Response(JSON.stringify({ ref: 'notes.md', contentHtml: '<p>Seam body</p>' }))
		);
		vi.stubGlobal('fetch', fetchMock);
		renderDetail();

		await user.click(await screen.findByRole('button', { name: 'View' }));

		expect(await screen.findByRole('dialog', { name: 'Adapter seam notes' })).toBeInTheDocument();
		await waitFor(() => expect(screen.getByText('Seam body')).toBeInTheDocument());
		expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('ref='), undefined);
	});

	it('separates an announced comb file from a staged one', async () => {
		renderDetail({
			artifacts: async () => [
				artifactView({ ref: 'notes.md', title: 'Notes' }),
				artifactView({ ref: 'raw.bin', title: 'Raw', announced: false, staged: true })
			]
		});

		expect(await screen.findByText('announced')).toBeInTheDocument();
		expect(screen.getByText('staged')).toBeInTheDocument();
	});

	it('lists a folded proposal bundle as one row that leads to Skills', async () => {
		renderDetail({
			artifacts: async () => [
				artifactView({
					ref: '.paseka/runs/trace-01a0bd6963faa14f/artifacts/skill-proposals/paseka-release',
					artifactKind: 'skill-proposal',
					title: 'paseka-release',
					skill: 'paseka-release',
					files: 2,
					bytes: 2048
				})
			]
		});

		const block = await section('trace-artifacts');
		expect(within(block).getByText('paseka-release')).toBeInTheDocument();
		expect(within(block).getByText(/2 files/)).toBeInTheDocument();
		// The decision lives on Skills, so the row links there rather than opening a
		// preview that could never approve anything.
		expect(within(block).getByRole('link', { name: 'Review' })).toHaveAttribute(
			'href',
			'/skills'
		);
		expect(within(block).queryByRole('button', { name: 'View' })).not.toBeInTheDocument();
	});

	it('reports an unreadable comb apart from the trail', async () => {
		renderDetail({
			artifacts: async () => {
				throw new Error('comb is gone');
			}
		});

		const block = await section('trace-artifacts');
		expect(within(block).getByText('comb is gone')).toBeInTheDocument();
		expect(screen.getByRole('heading', { name: 'Refactor the adapter seam', level: 1 })).toBeInTheDocument();
	});

	it('says so for an empty comb', async () => {
		renderDetail({ artifacts: async () => [] });

		expect(await screen.findByText('No trail artifacts in the comb.')).toBeInTheDocument();
	});

	it('sizes each comb file in the list, so one the preview will refuse is legible first', async () => {
		renderDetail();

		const block = await section('trace-artifacts');
		// The size sits on the meta line the list already prints, so a file above the
		// preview cap is measurable without opening it and finding out.
		expect(within(block).getByText(/3 KiB/)).toBeInTheDocument();
	});

	it('waits for a cued trail instead of reporting the 404 as a failure', async () => {
		renderDetail({
			detail: async () => {
				throw new ApiError('trace not found', 404);
			}
		});

		// The id is already in the address bar, so the page can name what it is waiting
		// for; and the wording says why, which is the whole point: nothing failed, and the
		// operator's own cue is on its way.
		const waiting = await screen.findByRole('status');
		expect(waiting).toHaveTextContent('cued but not picked up yet');
		expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent(traceId);
		expect(screen.queryByRole('alert')).not.toBeInTheDocument();
		// Skeletons stand in for a payload on its way; this is not one.
		expect(document.querySelector('[aria-busy="true"]')).toBeNull();
	});

	it('fills the page in when the trail arrives, with the waiting notice gone', async () => {
		let answered = false;
		const { store } = renderDetail({
			detail: async () => {
				if (!answered) throw new ApiError('trace not found', 404);
				return traceDetail();
			}
		});
		await screen.findByRole('status');

		answered = true;
		await store.refresh();

		await waitFor(() =>
			expect(screen.getByRole('heading', { name: 'Refactor the adapter seam', level: 1 })).toBeInTheDocument()
		);
		expect(screen.queryByRole('status')).not.toBeInTheDocument();
	});

	it('stops waiting, because a wrong id and an unclaimed cue are the same dead end', async () => {
		const { store } = renderDetail({
			detail: async () => {
				throw new ApiError('trace not found', 404);
			},
			// Past the deadline on the first read, so this is a failure rather than a wait.
			awaitingTrailMs: 0
		});

		expect(await screen.findByRole('alert')).toHaveTextContent('No trail with this id');
		expect(screen.queryByRole('status')).not.toBeInTheDocument();
		expect(store.awaitingTrail).toBe(false);
	});

	it('lists the tasks and runs with their state badges', async () => {
		renderDetail();

		const tasks = await section('trace-tasks');
		expect(within(tasks).getByText('Introduce the Adapter interface')).toBeInTheDocument();
		expect(within(tasks).getByText('task-a1 · builder')).toBeInTheDocument();
		expect(within(tasks).getByText('completed')).toBeInTheDocument();
		// The row speaks the board's words: `waiting_review` is a wire value, not a label.
		expect(within(tasks).getByText('waiting review')).toBeInTheDocument();
		expect(within(tasks).queryByText('waiting_review')).not.toBeInTheDocument();

		const runs = await section('trace-runs');
		expect(within(runs).getByText('run-04 · task-01')).toBeInTheDocument();
		expect(within(runs).getByText(/1\.2k in · 340 out · 800 cache/)).toBeInTheDocument();
	});

	it('shows a skipped reaction with its Bee, event, rule, verdict, exit, duration, and reason', async () => {
		renderDetail({
			conditions: async () =>
				conditionDecisions({
					decisions: [
						conditionDecision({
							bee: 'presenter',
							ruleIndex: 2,
							verdict: 'skip',
							exitCode: 1,
							durationMs: 42,
							eventType: 'MUTATION',
							eventKind: 'code.proposal.isolated',
							eventId: 'evt-proposal',
							stderrTail: 'diff is 120 lines, below the 20000-line threshold\n'
						})
					]
				})
		});

		const conditions = await section('trace-conditions');
		const row = conditions.querySelector('[data-condition-decision="cond-skip-1"]') as HTMLElement;
		expect(row).toHaveTextContent('presenter');
		expect(row).toHaveTextContent('MUTATION · code.proposal.isolated · evt-proposal');
		expect(row).toHaveTextContent('rule 2');
		expect(row).toHaveTextContent('skip');
		expect(row).toHaveTextContent('exit 1');
		expect(row).toHaveTextContent('42ms');
		expect(row).toHaveTextContent('diff is 120 lines, below the 20000-line threshold');
		expect(within(row).getByText('skip')).toHaveClass('badge-neutral');
	});

	it('says explicitly when the trail recorded no condition decisions', async () => {
		renderDetail({ conditions: async () => conditionDecisions() });

		const conditions = await section('trace-conditions');
		expect(within(conditions).getByText('No condition decisions recorded for this trail.')).toBeInTheDocument();
		expect(within(conditions).getByText('none')).toBeInTheDocument();
	});

	it('keeps a paused trail\'s task statuses true, and badges skipped beside blocked', async () => {
		renderDetail({
			detail: async () =>
				traceDetail({
					hasActive: false,
					paused: true,
					pauseReason: 'Honey reserve exhausted',
					pendingCount: 2,
					tasks: [
						{
							taskId: 'ready-1',
							title: 'Wait for honey',
							status: 'ready',
							phase: 'work',
							bee: 'builder',
							pending: true
						},
						{
							taskId: 'review-1',
							title: 'Review the seam',
							status: 'waiting_review',
							phase: 'work',
							bee: 'guard'
						},
						{
							taskId: 'skipped-1',
							title: 'Superseded tick',
							status: 'skipped',
							phase: 'work',
							bee: 'builder'
						},
						{
							taskId: 'blocked-1',
							title: 'Legacy honey block',
							status: 'blocked',
							phase: 'work',
							bee: 'builder'
						}
					]
				})
		});

		// The pause and the queue belong to the trail, so they sit in its header.
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		expect(within(header()).getByText('paused')).toHaveClass('badge-warning');
		expect(within(header()).getByText('2 pending')).toBeInTheDocument();

		const tasks = await section('trace-tasks');
		const row = (taskId: string) =>
			tasks.querySelector(`[data-key="${taskId}"]`) as HTMLElement;

		// A deferred dispatch does not rewrite the task: `ready` stays ready, with the
		// admission marker beside it rather than in place of it.
		expect(within(row('ready-1')).getByText('ready')).toHaveClass('badge-success');
		expect(within(row('ready-1')).getByText('dispatch pending')).toBeInTheDocument();
		// Energy exhaustion never hides a task that is waiting on a human.
		expect(within(row('review-1')).getByText('waiting review')).toHaveClass('badge-warning');
		// `skipped` is its own quiet status, not an error and not a completion.
		expect(within(row('skipped-1')).getByText('skipped')).toHaveClass('badge-neutral');
		// Legacy honey-blocked rows keep their old meaning and still render.
		expect(within(row('blocked-1')).getByText('blocked')).toHaveClass('badge-error');
	});

	it('tags a non-work task with its phase and leaves a work row untagged', async () => {
		// Phase is a second axis: the status stays the lifecycle word and the tag
		// beside it says the row is the wrap-up or the merge gate.
		renderDetail({
			detail: async () =>
				traceDetail({
					stage: 'closing',
					tasks: [
						{ taskId: 'task-a1', title: 'Introduce the Adapter interface', status: 'completed', phase: 'work', bee: 'builder' },
						{ taskId: 'closing-1', title: 'Review the trail', status: 'running', phase: 'closing', bee: 'builder' }
					]
				})
		});

		const tasks = await section('trace-tasks');
		expect(within(tasks).getByText('closing')).toBeInTheDocument();
		expect(within(tasks).queryByText('work')).not.toBeInTheDocument();
		// The status is still rendered for the closing row.
		expect(within(tasks).getByText('running')).toBeInTheDocument();
	});

	it('shows the derived stage beside the attention flags', async () => {
		// A trail at the gate has no active run, so the only badge that says why it
		// is still worth opening is the stage.
		renderDetail({ detail: async () => traceDetail({ hasActive: false, hasFailures: false, stage: 'gate' }) });

		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		const stage = within(header()).getByText('gate');
		expect(stage).toHaveAttribute('data-trail-stage', 'gate');
	});

	it('links every task and run row to its own page', async () => {
		// Both blocks used to be inert, which was the right call while their routes
		// were placeholders: a row that promises a destination and dead-ends is worse
		// than one that only shows state. Now that both exist, every row leads
		// somewhere.
		renderDetail();
		await screen.findByText('Introduce the Adapter interface');

		const tasks = await section('trace-tasks');
		const runs = await section('trace-runs');
		expect(within(tasks).getAllByRole('link')[0]).toHaveAttribute(
			'href',
			expect.stringContaining('/tasks/trace-01a0bd6963faa14f/') as unknown as string
		);
		expect(within(runs).getAllByRole('link')[0]).toHaveAttribute(
			'href',
			expect.stringContaining('/runs/trace-01a0bd6963faa14f/') as unknown as string
		);
	});

	it('says so for a trail with no tasks, runs, or events', async () => {
		renderDetail({
			detail: async () => traceDetail({ tasks: null, runs: null, recentEvents: null, worktree: undefined })
		});

		expect(await screen.findByText('No tasks in this trail.')).toBeInTheDocument();
		expect(screen.getByText('No runs in this trail.')).toBeInTheDocument();
		expect(screen.getByText('No recent events.')).toBeInTheDocument();
	});

	it('hides the worktree and usage blocks when the trail has neither', async () => {
		renderDetail({
			detail: async () => traceDetail({ worktree: undefined, usage: undefined })
		});

		await screen.findByText('8 / 12');
		expect(screen.queryByRole('heading', { name: 'Worktree' })).not.toBeInTheDocument();
		expect(screen.queryByRole('heading', { name: 'LLM usage' })).not.toBeInTheDocument();
	});

	it('collapses the worktree, usage, configuration, history, and the event feed by default', async () => {
		renderDetail({
			detail: async () => traceDetail({
				usage: {
					inputTokens: 5000,
					outputTokens: 800,
					cacheReadTokens: 12000,
					cacheWriteTokens: 0,
					runCountWithUsage: 3
				}
			})
		});

		await screen.findByText('8 / 12');
		const worktree = screen.getByText('Worktree').closest('details');
		const events = screen.getByText(/Recent events/).closest('details');
		expect(worktree).not.toHaveAttribute('open');
		expect(events).not.toHaveAttribute('open');
		expect(await section('trace-usage')).not.toHaveAttribute('open');
		expect(await section('trace-config')).not.toHaveAttribute('open');
		expect(await section('trace-config-history')).not.toHaveAttribute('open');
	});

	it('orders the detail around what the operator opened the trail for', async () => {
		renderDetail({
			detail: async () => traceDetail({
				usage: {
					inputTokens: 5000,
					outputTokens: 800,
					cacheReadTokens: 12000,
					cacheWriteTokens: 0,
					runCountWithUsage: 3
				}
			})
		});
		await screen.findByText('8 / 12');

		const trail = await section('trace-trail');
		const usage = await section('trace-usage');
		expect(usage.previousElementSibling).toBe(trail.parentElement);

		const config = await section('trace-config');
		expect(config.previousElementSibling).toBe(usage);

		const artifacts = await section('trace-artifacts');
		expect(artifacts.previousElementSibling).toBe(config);

		const tasks = await section('trace-tasks');
		expect(tasks.previousElementSibling).toBe(artifacts);

		const runs = await section('trace-runs');
		expect(runs.previousElementSibling).toBe(tasks);

		const conditions = await section('trace-conditions');
		expect(conditions.previousElementSibling).toBe(runs);

		const worktree = await section('trace-worktree');
		expect(worktree.previousElementSibling).toBe(conditions);

		const events = await section('trace-events');
		expect(events.previousElementSibling).toBe(worktree);

		const history = await section('trace-config-history');
		expect(history.previousElementSibling).toBe(events);
		expect(history.nextElementSibling).toBeNull();
	});

	it('places the fork panel between configuration and artifacts when the trail forks', async () => {
		renderDetail({
			detail: async () => traceDetail({
				forkOf: 'trace-01a0bd6963faa14f',
				forkId: 'trace-01a0bd6963faa150'
			})
		});
		await screen.findByText('8 / 12');

		const config = await section('trace-config');
		const fork = await section('trace-fork');
		const artifacts = await section('trace-artifacts');
		expect(fork.previousElementSibling).toBe(config);
		expect(artifacts.previousElementSibling).toBe(fork);
	});

	it('previews the event feed and points the rest at the timeline', async () => {
		const user = userEvent.setup();
		const many = Array.from({ length: 12 }, (_, index) =>
			eventFeedItem({ id: `event-${index}`, summary: `Event number ${index}` })
		);
		renderDetail({ detail: async () => traceDetail({ recentEvents: many }) });

		await user.click(await screen.findByText(/Recent events/));

		expect(screen.getByText('Event number 0')).toBeInTheDocument();
		expect(screen.getByText('Event number 7')).toBeInTheDocument();
		expect(screen.queryByText('Event number 8')).not.toBeInTheDocument();
		expect(screen.getByText('4 older events on the timeline.')).toBeInTheDocument();
	});

	it('renders skeletons before the trail lands and an alert when it cannot', async () => {
		const { container, unmount } = render(TraceDetail, {
			traceId,
			...harness({
				detail: async () => {
					throw new Error('request failed: 404');
				}
			})
		});
		await waitFor(() => expect(container.ownerDocument.body).toHaveTextContent('request failed: 404'));
		expect(screen.getByRole('alert')).toBeInTheDocument();
		unmount();

		let release: ((value: TraceDetailPayload) => void) | undefined;
		const gate = new Promise<TraceDetailPayload>((resolve) => (release = resolve));
		const pending = render(TraceDetail, { traceId, ...harness({ detail: () => gate }) });
		await waitFor(() => expect(pending.container.querySelectorAll('.skeleton').length).toBeGreaterThan(0));
		release?.(traceDetail());
	});

	it('runs a bee on this trail, and says so without offering the trail back', async () => {
		const user = userEvent.setup();
		let reads = 0;
		const { toasts } = renderDetail({
			detail: async () => {
				reads += 1;
				return traceDetail();
			}
		});
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });

		const runs: string[] = [];
		const bodies: unknown[] = [];
		vi.stubGlobal(
			'fetch',
			vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
				const url = String(input);
				if (url === '/api/bees?scope=colony') {
					return new Response(JSON.stringify([bee(), bee({ role: 'sweeper', adapter: 'script', intents: null, interactive: false })]), {
						status: 200,
						headers: { 'Content-Type': 'application/json' }
					});
				}
				runs.push(url);
				if (init?.body) bodies.push(JSON.parse(String(init.body)));
				return new Response(JSON.stringify({ traceId, bee: 'sweeper' }), {
					status: 201,
					headers: { 'Content-Type': 'application/json' }
				});
			})
		);

		const before = reads;
		// The header action is a split control: the primary segment runs a bee, and
		// the chevron is a separate, separately named button for the other action.
		const primary = screen.getByRole('button', { name: 'Run bee' });
		const more = screen.getByRole('button', { name: 'More run actions' });
		expect(primary).toHaveAttribute('id', 'trace-run-bee');
		expect(more).toHaveAttribute('aria-haspopup', 'menu');
		expect(more).toHaveAttribute('aria-expanded', 'false');
		expect(more).not.toBe(primary);
		await user.click(primary);
		await user.selectOptions(await screen.findByLabelText('Bee'), 'sweeper');
		// A run started from inside a trail joins that trail: the field arrives
		// prefilled, so the operator does not retype an id the page is already named by.
		expect(screen.getByLabelText('Trail ID')).toHaveValue(traceId);
		await user.click(screen.getByRole('button', { name: 'Run' }));

		await waitFor(() => expect(runs).toEqual([`/api/bees/sweeper/run`]));
		expect(bodies[0]).toEqual({ body: '', traceId });

		const toast = toasts.items[0];
		expect(toast?.tone).toBe('success');
		expect(toast?.message).toBe(`Run started on sweeper — trail ${traceId}`);
		// The operator is already standing on the trail an `Open trail` action would
		// navigate to, so the toast names the run instead of offering the way back.
		expect(toast?.action).toBeUndefined();
		// Launching reads nothing. This page polls, so the poll is what brings the new
		// run in — a read in the same second would only report a run the server has
		// not written yet.
		expect(reads).toBe(before);
	});

	it('opens the shared launch form from the split menu, prefilled with this trail, and goes to the session', async () => {
		const user = userEvent.setup();
		const posts: unknown[] = [];
		vi.stubGlobal(
			'fetch',
			vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
				const url = String(input);
				if (url === '/api/bees') {
					return new Response(JSON.stringify([bee()]), {
						status: 200,
						headers: { 'Content-Type': 'application/json' }
					});
				}
				if (url === '/api/invites') {
					return new Response(JSON.stringify([]), {
						status: 200,
						headers: { 'Content-Type': 'application/json' }
					});
				}
				if (url === '/api/sessions' && init?.method === 'POST') {
					if (init.body) posts.push(JSON.parse(String(init.body)));
					return new Response(JSON.stringify(session({ sessionId: 'agent-new', traceId })), {
						status: 201,
						headers: { 'Content-Type': 'application/json' }
					});
				}
				return new Response('not found', { status: 404 });
			})
		);
		renderDetail();
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });

		const more = screen.getByRole('button', { name: 'More run actions' });
		await user.click(more);

		const menu = await screen.findByRole('menu', { name: 'More run actions' });
		expect(more).toHaveAttribute('aria-expanded', 'true');
		await user.click(within(menu).getByRole('menuitem', { name: 'Launch session' }));

		const drawer = await screen.findByRole('dialog', { name: 'Launch session' });
		const trail = within(drawer).getByLabelText('Trail ID');
		// The shared form arrives prefilled with this trail, and stays editable: the
		// operator can clear it to start a fresh trail rather than a second one.
		expect(trail).toHaveValue(traceId);
		await user.clear(trail);
		expect(trail).toHaveValue('');
		await user.type(trail, traceId);

		await user.type(within(drawer).getByLabelText('Task'), 'Watch the seam');
		await user.click(within(drawer).getByRole('button', { name: 'Launch session' }));

		await waitFor(() => expect(goto).toHaveBeenCalledWith('/sessions/agent-new'));
		// The prefill is what was actually launched, not only what the field showed.
		expect(posts[0]).toMatchObject({ bee: 'builder', body: 'Watch the seam', traceId });
	});

	it('opens and closes the split menu by keyboard, returning focus to its trigger', async () => {
		const user = userEvent.setup();
		renderDetail();
		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });

		const more = screen.getByRole('button', { name: 'More run actions' });
		more.focus();
		await user.keyboard('{Enter}');

		const menu = await screen.findByRole('menu', { name: 'More run actions' });
		expect(more).toHaveAttribute('aria-expanded', 'true');
		// Opening moves focus to the first real button, so the menu is usable
		// without a pointer.
		await waitFor(() =>
			expect(document.activeElement).toBe(
				within(menu).getByRole('menuitem', { name: 'Launch session' })
			)
		);

		await user.keyboard('{Escape}');

		expect(screen.queryByRole('menu')).not.toBeInTheDocument();
		expect(more).toHaveAttribute('aria-expanded', 'false');
		expect(document.activeElement).toBe(more);
	});

	it('exports the trail from the header and toasts the receipt', async () => {
		const user = userEvent.setup();
		const createObjectURL = vi.fn(() => 'blob:mock/paseka');
		const revokeObjectURL = vi.fn();
		vi.stubGlobal('URL', { createObjectURL, revokeObjectURL });
		const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
		vi.stubGlobal(
			'fetch',
			vi.fn(async (input: RequestInfo | URL) => {
				const url = String(input);
				if (url.includes('/export')) {
					const markdown = url.includes('format=md');
					return new Response(new TextEncoder().encode('report'), {
						status: 200,
						headers: {
							'Content-Disposition': `attachment; filename="paseka-export-demo-trail.${
								markdown ? 'md' : 'html'
							}"`
						}
					});
				}
				return new Response('not found', { status: 404 });
			})
		);
		const props = harness({});
		const toasts = props.toasts;
		render(TraceDetail, { traceId, ...props });

		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		await user.click(screen.getByRole('button', { name: 'Export' }));

		const dialog = await screen.findByRole('dialog');
		expect(dialog).toHaveTextContent('Export trail');
		await user.click(within(dialog).getByRole('radio', { name: 'Markdown' }));
		await user.click(within(dialog).getByRole('checkbox', { name: /Colony config/ }));
		await user.click(within(dialog).getByRole('button', { name: 'Export' }));

		await waitFor(() => expect(toasts.items).toHaveLength(1));
		expect(toasts.items[0]).toMatchObject({
			tone: 'success',
			message: 'Exported paseka-export-demo-trail.md'
		});
		// The download really started: the bytes were handed to a blob URL that was
		// then revoked, and the dialog closed itself after the save began.
		expect(createObjectURL).toHaveBeenCalledTimes(1);
		expect(click).toHaveBeenCalledTimes(1);
		expect(revokeObjectURL).toHaveBeenCalledWith('blob:mock/paseka');
		await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
	});

	it('reports a failed export as an error toast', async () => {
		const user = userEvent.setup();
		vi.stubGlobal('fetch', vi.fn(async () => new Response('trace not found', { status: 404 })));
		const props = harness({});
		const toasts = props.toasts;
		render(TraceDetail, { traceId, ...props });

		await screen.findByRole('heading', { name: 'Refactor the adapter seam', level: 1 });
		await user.click(screen.getByRole('button', { name: 'Export' }));

		const dialog = await screen.findByRole('dialog');
		await user.click(within(dialog).getByRole('button', { name: 'Export' }));

		// The modal's own alert carries the reason, so the page never hides it in a
		// toast; there is nothing to toast because nothing was exported.
		expect(await within(dialog).findByRole('alert')).toHaveTextContent('trace not found');
		expect(toasts.items).toHaveLength(0);
		expect(screen.getByRole('dialog')).toBeInTheDocument();
	});
});
