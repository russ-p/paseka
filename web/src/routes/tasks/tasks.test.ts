import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import Tasks from './+page.svelte';
import TaskDetail from './[traceId]/[taskId]/TaskDetail.svelte';
import { createTaskStore } from '$lib/stores/task.svelte';
import { createToastStore, type ToastStore } from '$lib/stores/toast.svelte';
import { beeList, taskBoard, taskDetail, taskListItem } from '../../tests/fixtures';
import type { Bee, TaskBoard, TaskDetail as TaskDetailType } from '$lib/api/types';

function harness(
	board: TaskBoard = taskBoard(),
	details: TaskDetailType[] = [taskDetail(), taskDetail({ taskId: 'task-02' })]
) {
	const listTasks = vi.fn(async () => board);
	const getTask = vi.fn(async (traceId: string, taskId: string) => {
		const found = details.find((task) => task.traceId === traceId && task.taskId === taskId);
		if (!found) throw new Error('task not found');
		return found;
	});
	const store = createTaskStore({ listTasks, getTask, pollIntervalMs: 0 });
	const toasts = createToastStore(0);
	return { store, toasts, listTasks, getTask };
}

function stubFetch(handler: (url: string, init?: RequestInit) => Response): void {
	vi.stubGlobal(
		'fetch',
		vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => handler(String(input), init))
	);
}

describe('tasks board', () => {
	it('renders one column per status, in the order the server sent', async () => {
		const { store } = harness();
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		const labels = screen
			.getAllByRole('region')
			.map((region) => region.getAttribute('aria-label'))
			.filter((label): label is string => label !== null);
		expect(labels).toEqual(['ready tasks', 'waiting review tasks', 'failed tasks']);
	});

	it('says the waiting-review status in words, since the raw name is unreadable', async () => {
		const { store } = harness();
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('waiting review tasks')).toBeInTheDocument());

		expect(screen.getByText('waiting review')).toBeInTheDocument();
		expect(screen.queryByText('waiting_review')).not.toBeInTheDocument();
	});

	it('tags a closing card with its phase without touching the status column', async () => {
		// A closing card is still planned/running/blocked/failed: the phase is a
		// second badge, not a composite status word.
		const { store } = harness(
			taskBoard({
				groups: [
					{
						status: 'running',
						tasks: [
							taskListItem({
								taskId: 'closing-1',
								title: 'Review the trail',
								status: 'running',
								phase: 'closing',
								canStart: false
							})
						]
					}
				],
				taskCounts: { running: 1 }
			})
		);
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('running tasks')).toBeInTheDocument());

		const column = screen.getByLabelText('running tasks');
		const tag = within(column).getByText('closing');
		expect(tag.className).toContain('badge-ghost');
		// The status word still names the column; the tag sits below it on the card.
		expect(within(column).getByText('running')).toBeInTheDocument();
	});

	it('leaves a work card untagged, because work is every ordinary row', async () => {
		const { store } = harness(
			taskBoard({ groups: [taskBoard().groups[0]], taskCounts: { ready: 1 } })
		);
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		expect(within(screen.getByLabelText('ready tasks')).queryByText('work')).not.toBeInTheDocument();
	});

	it('names each column in the topbar\'s panel style and badges the count', async () => {
		const { store } = harness();
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		const column = screen.getByLabelText('ready tasks');
		const title = within(column).getByText('ready');
		// The console already has one pattern for naming a small panel of state, and a
		// second one here would read as two different ideas about the same thing.
		expect(title.className).toBe(
			'text-xs font-semibold tracking-wide text-base-content/60 uppercase'
		);
		// The count is the badge, and it is toned by the status so moving the status
		// word out of a badge and into the title costs the colour nothing.
		const count = within(column).getByText('1');
		expect(count.className).toContain('badge');
		expect(count.className).toContain('badge-success');
	});

	it('uses the server count, not the number of cards it happened to render', async () => {
		// The board is capped by the trace window, so a count can be larger than what
		// arrived, and the header is where an operator would notice that.
		const { store } = harness(
			taskBoard({
				groups: [{ status: 'ready', tasks: [taskListItem()] }],
				taskCounts: { ready: 42 }
			})
		);
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		expect(within(screen.getByLabelText('ready tasks')).getByText('42')).toBeInTheDocument();
	});

	it('links every card to its own task page', async () => {
		const { store } = harness();
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		const card = screen.getByRole('link', { name: /Wire the export format flag/ });
		expect(card).toHaveAttribute(
			'href',
			'/tasks/trace-01a0bd6963faa14f/task-01'
		);
	});

	it('shows what a card cannot hold in a column: bee, sector, dependencies, runs', async () => {
		const { store } = harness();
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('failed tasks')).toBeInTheDocument());

		const column = screen.getByLabelText('failed tasks');
		// The second line is who and how much; the dependency is its own badge, so it
		// is not printed on both.
		expect(within(column).getByText('builder · api · 3 runs')).toBeInTheDocument();
		expect(within(column).getByText('after task-01')).toBeInTheDocument();
	});

	it('keeps a deferred task in its true column and gives skipped its own quiet column', async () => {
		const { store } = harness(
			taskBoard({
				groups: [
					{
						status: 'ready',
						tasks: [
							taskListItem({
								taskId: 'ready-1',
								title: 'Wait for honey',
								status: 'ready',
								pendingDispatch: true
							})
						]
					},
					{
						status: 'waiting_review',
						tasks: [
							taskListItem({
								taskId: 'review-1',
								title: 'Review the seam',
								status: 'waiting_review',
								phase: 'merge',
								review: 'final',
								pendingDispatch: true,
								canStart: false,
								canApprove: true,
								canReject: true,
								canDiscard: true
							})
						]
					},
					{
						status: 'skipped',
						tasks: [
							taskListItem({
								taskId: 'skipped-1',
								title: 'Superseded tick',
								status: 'skipped',
								canStart: false
							})
						]
					}
				],
				taskCounts: { ready: 1, waiting_review: 1, skipped: 1 },
				pendingDispatches: 2
			})
		);
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('skipped tasks')).toBeInTheDocument());

		// The queue belongs to the trails, so it is stated once above the columns
		// instead of becoming a task status or a column of its own.
		expect(screen.getByText('2 dispatches pending')).toBeInTheDocument();

		// A deferred task keeps the column its true status puts it in, with the
		// admission marker as a quiet aside.
		const ready = screen.getByLabelText('ready tasks');
		expect(within(ready).getByText('Wait for honey')).toBeInTheDocument();
		expect(within(ready).getByText('dispatch pending')).toBeInTheDocument();
		expect(within(screen.getByLabelText('waiting review tasks')).getByText('dispatch pending')).toBeInTheDocument();

		// `skipped` is neither a failure nor a completion: its column is neutral.
		const skipped = screen.getByLabelText('skipped tasks');
		expect(within(skipped).getByText('Superseded tick')).toBeInTheDocument();
		expect(within(skipped).getByText('1').className).toContain('badge-neutral');
	});

	it('does not repeat the id on a card whose title already is its id', async () => {
		const { store } = harness(
			taskBoard({
				groups: [
					{
						status: 'ready',
						tasks: [taskListItem({ title: 'trace-01a0bd6963faa14f', taskId: 'trace-01a0bd6963faa14f' })]
					}
				],
				taskCounts: { ready: 1 }
			})
		);
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		const card = screen.getByRole('link');
		// Once as the title; the id line would be the same string again.
		expect(within(card).getAllByText('trace-01a0bd6963faa14f')).toHaveLength(1);
	});

	it('badges the server\'s own eligibility answer rather than deciding it', async () => {
		const { store } = harness();
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		expect(screen.getByText('startable')).toBeInTheDocument();
		expect(screen.getByText('retryable')).toBeInTheDocument();
		// A gated task waiting on a human says so on its card, not only on its page.
		const gated = screen.getByLabelText('waiting review tasks');
		expect(within(gated).getByText('final review')).toBeInTheDocument();
	});

	it('bounds each column and scrolls it, because a colony is mostly history', async () => {
		// This colony keeps 29 completed tasks beside one ready one. An unbounded
		// column turns the board into a ribbon of history with the work at the top, and
		// the header count is what still says how much a scrolling column holds.
		// The class is on every column, so the one the fixture happens to fill is
		// enough to hold it.
		const { store } = harness();
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		const list = within(screen.getByLabelText('ready tasks')).getByRole('list');
		expect(list.className).toContain('overflow-y-auto');
		expect(list.className).toContain('max-h-');
	});

	it('leaves out a status the colony has no tasks in, rather than an empty column', async () => {
		const { store } = harness(
			taskBoard({ groups: [taskBoard().groups[0]], taskCounts: { ready: 1 } })
		);
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		expect(screen.queryByLabelText('failed tasks')).not.toBeInTheDocument();
	});

	it('says what an empty board means instead of showing an empty grid', async () => {
		const { store } = harness(taskBoard({ groups: [], taskCounts: {} }));
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByText('No tasks yet')).toBeInTheDocument());

		expect(screen.getByText('Create one to get started.')).toBeInTheDocument();
	});

	it('renders two trails that both call a task `_review`', async () => {
		// The board is colony-wide and `_review` is the default rework task id, so
		// duplicate task ids across trails are ordinary rather than a fixture's
		// mistake. Keyed on the task id alone, Svelte throws and renders nothing.
		const rework = taskListItem({ taskId: '_review', title: 'Rework the review' });
		const { store } = harness(
			taskBoard({
				groups: [
					{
						status: 'ready',
						tasks: [rework, { ...rework, traceId: 'trace-019f8d632b01bb1f' }]
					}
				],
				taskCounts: { ready: 2 }
			})
		);
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		const links = within(screen.getByLabelText('ready tasks')).getAllByRole('link');
		expect(links.map((link) => link.getAttribute('href'))).toEqual([
			'/tasks/trace-01a0bd6963faa14f/_review',
			'/tasks/trace-019f8d632b01bb1f/_review'
		]);
	});

	it('renders a board whose taskCounts came back null', async () => {
		// A colony with no tasks at all answers with a null map rather than `{}`, for
		// the same nil-value reason, and the header count is read from it.
		const { store } = harness(taskBoard({ groups: [taskBoard().groups[0]], taskCounts: null }));
		render(Tasks, { store });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());

		// Falls back to what actually rendered, which is honest: a missing count is
		// better than a crash and better than a fabricated zero.
		expect(within(screen.getByLabelText('ready tasks')).getByText('1')).toBeInTheDocument();
	});

	it('reports a board that could not be read', async () => {
		const listTasks = vi.fn(async () => {
			throw new Error('colony root unreadable');
		});
		const store = createTaskStore({ listTasks, getTask: async () => taskDetail(), pollIntervalMs: 0 });
		render(Tasks, { store });

		await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('colony root unreadable'));
	});
});

describe('new task drawer', () => {
	async function openDrawer(bees: Bee[] = beeList()) {
		stubFetch((url) => {
			if (url === '/api/bees') return new Response(JSON.stringify(bees));
			return new Response('{}');
		});
		const { store, toasts, listTasks } = harness();
		render(Tasks, { store, toasts });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());
		await userEvent.click(screen.getByRole('button', { name: /New task/ }));
		await waitFor(() => expect(screen.getByLabelText('New task')).toBeInTheDocument());
		return { store, toasts, listTasks };
	}

	it('offers the colony\'s bees, with a placeholder for the required one', async () => {
		await openDrawer();

		const select = screen.getByLabelText('Bee') as HTMLSelectElement;
		expect(screen.getByRole('option', { name: /Select a bee/ })).toBeInTheDocument();
		expect(within(select).getByRole('option', { name: /builder — cursor/ })).toBeInTheDocument();
		// Nothing is preselected, because dispatching a task to an arbitrary bee is not
		// a guess the console should make.
		expect(select.value).toBe('');
		expect(
			screen.getByText(/Starts the task as soon as it is created/)
		).toBeInTheDocument();
	});

	it('keeps Create disabled until a title or a body and a bee are both there', async () => {
		await openDrawer();

		const create = screen.getByRole('button', { name: 'Create' });
		expect(create).toBeDisabled();

		await userEvent.type(screen.getByLabelText('Title'), 'Do the thing');
		expect(create).toBeDisabled();

		await userEvent.selectOptions(screen.getByLabelText('Bee'), 'builder');
		expect(create).toBeEnabled();
	});

	it('accepts a body with no title, because the server does', async () => {
		await openDrawer();

		await userEvent.type(screen.getByLabelText('Body'), 'Fix the retry test.');
		await userEvent.selectOptions(screen.getByLabelText('Bee'), 'builder');

		expect(screen.getByRole('button', { name: 'Create' })).toBeEnabled();
	});

	it('lists the selected bee\'s own intents', async () => {
		await openDrawer();

		const intent = screen.getByLabelText('Intent') as HTMLSelectElement;
		// A bee with no selected declares nothing, so the list is empty rather than
		// every intent the colony knows.
		expect(within(intent).queryAllByRole('option')).toHaveLength(1);

		await userEvent.selectOptions(screen.getByLabelText('Bee'), 'builder');

		expect(within(intent).getByRole('option', { name: 'implementation' })).toBeInTheDocument();
		expect(within(intent).getByRole('option', { name: 'debugging' })).toBeInTheDocument();
	});

	it('says what each review policy means, because the three values are not self-evident', async () => {
		await openDrawer();

		expect(screen.getByText(/The bee finishes and the work is yours/)).toBeInTheDocument();
		await userEvent.selectOptions(screen.getByLabelText('Review'), 'final');
		expect(screen.getByText(/needs your sign-off/)).toBeInTheDocument();
	});

	it('sends only the fields the operator filled', async () => {
		let sent: Record<string, unknown> = {};
		stubFetch((url, init) => {
			if (url === '/api/bees') return new Response(JSON.stringify(beeList()));
			sent = JSON.parse(String(init?.body ?? '{}'));
			return new Response(
				JSON.stringify({ traceId: 'trace-1', taskId: 'task-01', bee: 'builder', autorun: true })
			);
		});
		const { store, toasts } = harness();
		render(Tasks, { store, toasts });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());
		await userEvent.click(screen.getByRole('button', { name: /New task/ }));
		await waitFor(() => expect(screen.getByLabelText('New task')).toBeInTheDocument());

		await userEvent.type(screen.getByLabelText('Title'), '  Do the thing  ');
		await userEvent.selectOptions(screen.getByLabelText('Bee'), 'builder');
		await userEvent.click(screen.getByLabelText('Start immediately'));
		await userEvent.click(screen.getByRole('button', { name: 'Create and start' }));

		await waitFor(() => expect(screen.queryByLabelText('New task')).not.toBeInTheDocument());
		expect(sent).toEqual({
			title: 'Do the thing',
			body: '',
			bee: 'builder',
			review: 'none',
			autorun: true
		});
		expect(toasts.items.at(-1)?.message).toBe('Task task-01 created and started');
	});

	it('splits a dependency list on commas and spaces', async () => {
		let sent: Record<string, unknown> = {};
		stubFetch((url, init) => {
			if (url === '/api/bees') return new Response(JSON.stringify(beeList()));
			sent = JSON.parse(String(init?.body ?? '{}'));
			return new Response(
				JSON.stringify({ traceId: 'trace-1', taskId: 'task-01', bee: 'builder' })
			);
		});
		const { store, toasts } = harness();
		render(Tasks, { store, toasts });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());
		await userEvent.click(screen.getByRole('button', { name: /New task/ }));
		await waitFor(() => expect(screen.getByLabelText('New task')).toBeInTheDocument());

		await userEvent.type(screen.getByLabelText('Title'), 'Do the thing');
		await userEvent.selectOptions(screen.getByLabelText('Bee'), 'builder');
		await userEvent.type(screen.getByLabelText('Depends on'), 'task-01, task-02  task-03');
		await userEvent.click(screen.getByRole('button', { name: 'Create' }));

		await waitFor(() => expect(sent.dependsOn).toEqual(['task-01', 'task-02', 'task-03']));
	});

	it('reports a create that the server refused, in its own words', async () => {
		stubFetch((url) => {
			if (url === '/api/bees') return new Response(JSON.stringify(beeList()));
			return new Response('task dependencies are not completed\n', { status: 400 });
		});
		const { store, toasts } = harness();
		render(Tasks, { store, toasts });
		await waitFor(() => expect(screen.getByLabelText('ready tasks')).toBeInTheDocument());
		await userEvent.click(screen.getByRole('button', { name: /New task/ }));
		await waitFor(() => expect(screen.getByLabelText('New task')).toBeInTheDocument());

		await userEvent.type(screen.getByLabelText('Title'), 'Do the thing');
		await userEvent.selectOptions(screen.getByLabelText('Bee'), 'builder');
		await userEvent.click(screen.getByRole('button', { name: 'Create' }));

		await waitFor(() =>
			expect(screen.getByRole('alert')).toHaveTextContent('task dependencies are not completed')
		);
		// The drawer stays open, because the operator's input is still the thing they
		// need to fix.
		expect(screen.getByLabelText('New task')).toBeInTheDocument();
	});

	it('explains an empty bee list rather than offering a form that cannot be filled', async () => {
		await openDrawer([]);

		expect(screen.getByText(/No launchable bees/)).toBeInTheDocument();
		expect(screen.queryByLabelText('Title')).not.toBeInTheDocument();
	});

	it('closes on Escape without creating anything', async () => {
		await openDrawer();

		await userEvent.keyboard('{Escape}');

		await waitFor(() => expect(screen.queryByLabelText('New task')).not.toBeInTheDocument());
	});
});

describe('task detail', () => {
	async function openTask(traceId = 'trace-01a0bd6963faa14f', taskId = 'task-01') {
		const h = harness();
		render(TaskDetail, { store: h.store, traceId, taskId, toasts: h.toasts });
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());
		return h;
	}

	it('names the task with what it is for, and badges its status', async () => {
		await openTask();

		expect(
			await screen.findByRole('heading', { name: 'Wire the export format flag' })
		).toBeInTheDocument();
		expect(screen.getByText('ready')).toBeInTheDocument();
	});

	it('marks a deferred dispatch beside the status instead of replacing it', async () => {
		const h = harness(
			taskBoard({
				groups: [
					{
						status: 'ready',
						tasks: [taskListItem({ pendingDispatch: true })]
					}
				],
				taskCounts: { ready: 1 },
				pendingDispatches: 1
			}),
			[taskDetail({ pendingDispatch: true })]
		);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-01',
			toasts: h.toasts
		});

		expect(await screen.findByText('ready')).toHaveClass('badge-success');
		expect(screen.getByText('dispatch pending')).toBeInTheDocument();
	});

	it('tags a merge task with its phase beside the status', async () => {
		// The phase rides on the polled board row, and the status word stays the badge
		// that says where the task sits.
		await openTask('trace-01a0bd6963faa14f', 'task-02');

		expect(await screen.findByText('waiting review')).toBeInTheDocument();
		const tag = screen.getByText('merge');
		expect(tag.className).toContain('badge-ghost');
	});

	it('links back to the board and out to the trail', async () => {
		await openTask();

		expect(screen.getByRole('link', { name: '← Tasks' })).toHaveAttribute('href', '/tasks');
		const identity = screen.getByLabelText('Task identity');
		const trail = within(identity).getByRole('link', { name: 'trace-01a0bd6963faa14f' });
		expect(trail).toHaveAttribute('href', '/traces/trace-01a0bd6963faa14f');
	});

	it('folds the body, because reading a task is about what it did', async () => {
		await openTask();

		const body = await screen.findByText('Body');
		const details = body.closest('details');
		expect(details).not.toBeNull();
		expect(details).not.toHaveAttribute('open');
		// Folded, not absent: the text is in the document and the operator can open it.
		expect(screen.getByText(/Add an --format flag/)).toBeInTheDocument();
	});

	it('offers cancel and skip only for a planned or ready task, and posts the chosen status', async () => {
		const h = harness(
			taskBoard({
				groups: [
					{
						status: 'planned',
						tasks: [
							taskListItem({
								status: 'planned',
								canStart: false,
								canCancel: true,
								canSkip: true
							})
						]
					}
				],
				taskCounts: { planned: 1 }
			}),
			[taskDetail({ status: 'planned', canStart: false, canCancel: true, canSkip: true })]
		);
		const posted: Array<{ url: string; body: string }> = [];
		stubFetch((url, init) => {
			posted.push({ url, body: String(init?.body ?? '') });
			return new Response('{"traceId":"trace-01a0bd6963faa14f","taskId":"task-01","status":"cancelled"}');
		});
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-01',
			toasts: h.toasts
		});

		expect(
			await screen.findByText('Stops this task; dependents keep their dependencies.')
		).toBeInTheDocument();
		expect(screen.getByText('Skips this task; dependents keep their dependencies.')).toBeInTheDocument();
		await userEvent.click(await screen.findByRole('button', { name: /Cancel…/ }));
		await userEvent.type(screen.getByLabelText('Reason (optional)'), 'superseded by the new plan');
		await userEvent.click(screen.getByRole('button', { name: 'Cancel task' }));
		await waitFor(() =>
			expect(posted.some((p) => p.url.endsWith('/cancel'))).toBe(true)
		);
		expect(
			posted.some((p) => p.url.endsWith('/cancel') && p.body.includes('superseded by the new plan'))
		).toBe(true);
		await userEvent.click(screen.getByRole('button', { name: /Skip…/ }));
		await userEvent.click(screen.getByRole('button', { name: 'Skip task' }));
		await waitFor(() => expect(posted.some((p) => p.url.endsWith('/skip'))).toBe(true));
	});

	it('offers no retire action on a task that is already in flight', async () => {
		const h = harness(taskBoard(), [taskDetail({ status: 'running', canStart: false })]);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-01',
			toasts: h.toasts
		});

		await screen.findByRole('heading', { name: 'Wire the export format flag' });
		expect(screen.queryByRole('button', { name: /Cancel/ })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: /Skip/ })).not.toBeInTheDocument();
	});

	it('says where the ledger answered from, because disk and JetStream are different facts', async () => {
		await openTask();

		const identity = await screen.findByLabelText('Task identity');
		expect(within(identity).getByText('jetstream kv')).toBeInTheDocument();
	});

	it('links each linked run to its own page with its outcome', async () => {
		await openTask();

		const runs = await screen.findByLabelText('Linked runs');
		const link = within(runs).getByRole('link', { name: /builder/ });
		expect(link).toHaveAttribute(
			'href',
			'/runs/trace-01a0bd6963faa14f/run-02'
		);
		expect(within(runs).getByText('completed')).toBeInTheDocument();
	});

	it('says a task with no runs has not been picked up yet', async () => {
		const h = harness(taskBoard(), [taskDetail({ runs: [] })]);
		render(TaskDetail, { store: h.store, traceId: 'trace-01a0bd6963faa14f', taskId: 'task-01' });

		expect(
			await screen.findByText("No runs yet. A task's runs appear once a bee picks this task up.")
		).toBeInTheDocument();
	});

	it('survives a null runs list, which is what the server sends for one', async () => {
		// A task planned by a planner and never dispatched answers with `runs: null`,
		// because `TaskDetailView.Runs` has no `omitempty` and Go marshals a nil
		// slice that way. The fixture default was `[]`, so this shape was invisible
		// until a real task with no runs was opened — and it took the whole page down
		// with it, because the render asked the list for its length.
		const h = harness(taskBoard(), [taskDetail({ runs: null })]);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-01',
			toasts: h.toasts
		});

		expect(await screen.findByText(/No runs yet/)).toBeInTheDocument();
		// The rest of the page survived, which is the point: a null list is an empty
		// list, not a broken page.
		expect(screen.getByLabelText('Task identity')).toBeInTheDocument();
		expect(screen.getByText('Add an --format flag to `paseka export`.')).toBeInTheDocument();
	});

	it('offers Start only when the server says the task is eligible', async () => {
		const { store } = harness();
		render(TaskDetail, {
			store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-01',
			toasts: createToastStore(0)
		});
		await waitFor(() => expect(store.detailLoading).toBe(false));

		expect(screen.getByRole('button', { name: /Start/ })).toBeInTheDocument();
		expect(screen.getByText('Starts this task.')).toBeInTheDocument();
		expect(screen.queryByRole('button', { name: /Retry/ })).not.toBeInTheDocument();
	});

	it('starts a task on Start and then refreshes the board', async () => {
		const calls: string[] = [];
		stubFetch((url) => {
			calls.push(url);
			return new Response(JSON.stringify({ traceId: 'trace-1', taskId: 'task-01', message: 'Published' }));
		});
		const h = harness();
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-01',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());

		await userEvent.click(screen.getByRole('button', { name: /Start/ }));

		await waitFor(() =>
			expect(calls).toContain('/api/traces/trace-01a0bd6963faa14f/tasks/task-01/start')
		);
		// The board row decides eligibility, so a start that changes it has to be
		// re-read rather than leaving a button that would now be refused.
		await waitFor(() => expect(h.listTasks.mock.calls.length).toBeGreaterThan(1));
		expect(h.toasts.items.at(-1)?.message).toBe('Published');
	});

	it('shows the server\'s refusal of a start as itself', async () => {
		stubFetch(() => new Response('task dependencies are not completed\n', { status: 400 }));
		const h = harness();
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-01',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());

		await userEvent.click(screen.getByRole('button', { name: /Start/ }));

		await waitFor(() =>
			expect(screen.getByRole('alert')).toHaveTextContent('task dependencies are not completed')
		);
	});

	it('says a task that is not there, and offers the board back', async () => {
		const h = harness(taskBoard(), []);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-99',
			toasts: h.toasts
		});

		expect(await screen.findByText('Task not found')).toBeInTheDocument();
		expect(screen.getByRole('link', { name: 'All tasks' })).toHaveAttribute('href', '/tasks');
	});

	it('hides the review actions from a task no human is waiting on', async () => {
		await openTask();

		expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
		// The way to the diff belongs to the same gate, so a task nobody waits on
		// does not offer it either.
		expect(screen.queryByRole('link', { name: /review/i })).not.toBeInTheDocument();
	});

	it('links a gated task straight to its own review, so the diff needs no trip through the queue', async () => {
		// The patch lives on the review route, and the queue is the only other way
		// onto it — where this trail is one row among the others, found by eye. The
		// task page is where the operator reads the task, so the link belongs here.
		const h = harness(
			taskBoard({
				groups: [
					{
						status: 'waiting_review',
						tasks: [
							taskListItem({
								taskId: 'task-06',
								status: 'waiting_review',
								review: 'final',
								isFinal: true,
								canStart: false,
								canApprove: true,
								canReject: true
							})
						]
					}
				],
				taskCounts: { waiting_review: 1 }
			}),
			[
				taskDetail({
					taskId: 'task-06',
					status: 'waiting_review',
					review: 'final',
					isFinal: true,
					canApprove: true,
					canReject: true
				})
			]
		);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-06',
			toasts: h.toasts
		});

		expect(
			await screen.findByRole('link', { name: /open review/i })
		).toHaveAttribute('href', '/reviews/trace-01a0bd6963faa14f/task-06');
		// The diff is behind the door, not on this page: the label names the
		// destination and says so in the same words, rather than wearing a diff glyph
		// that promises a patch an operator will only find one page later.
		expect(screen.getByText(/the diff this gate merges/)).toBeInTheDocument();
	});

	it('does not promise a diff on a mid-trail gate, which merges nothing', async () => {
		// A final gate has a patch behind it. A review that is not the trail's last
		// merges nothing, so its route carries no Changes section at all.
		const h = harness(
			taskBoard({
				groups: [
					{
						status: 'waiting_review',
						tasks: [
							taskListItem({
								taskId: 'task-05',
								status: 'waiting_review',
								review: 'required',
								isFinal: false,
								canStart: false,
								canApprove: true,
								canReject: true
							})
						]
					}
				],
				taskCounts: { waiting_review: 1 }
			}),
			[
				taskDetail({
					taskId: 'task-05',
					status: 'waiting_review',
					review: 'required',
					isFinal: false,
					canApprove: true,
					canReject: true
				})
			]
		);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-05',
			toasts: h.toasts
		});

		expect(await screen.findByRole('link', { name: /open review/i })).toHaveAttribute(
			'href',
			'/reviews/trace-01a0bd6963faa14f/task-05'
		);
		expect(screen.getByText(/nothing merges here/)).toBeInTheDocument();
		expect(screen.queryByText(/the diff this gate merges/)).not.toBeInTheDocument();
	});

	it('offers the decision on a deep link, from the task detail rather than no board row', async () => {
		// A task linked from a trail or a run is not on the board, so there is no row
		// to ask. The fetched detail carries the same flags, and failing closed here
		// would leave a gated task with no way to be approved at all — the one thing a
		// review gate must never do.
		const h = harness(
			taskBoard(),
			[taskDetail({ taskId: 'task-42', canApprove: true, canReject: true, review: 'final' })]
		);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-42',
			toasts: h.toasts
		});

		expect(await screen.findByRole('button', { name: 'Approve…' })).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Reject…' })).toBeInTheDocument();
	});

	it('hides the decision when only one half of it is allowed, rather than offering a refusal', async () => {
		// `ReviewActions` renders Approve and Reject together, so offering it on a task
		// the ledger lets you approve but not reject would put a button on screen that
		// the server refuses. The legacy required both as well.
		const h = harness(
			taskBoard({
				groups: [
					{
						status: 'waiting_review',
						tasks: [
							taskListItem({
								taskId: 'task-04',
								status: 'waiting_review',
								canStart: false,
								canApprove: true,
								canReject: false
							})
						]
					}
				],
				taskCounts: { waiting_review: 1 }
			}),
			[taskDetail({ taskId: 'task-04', canApprove: true, canReject: false, review: 'final' })]
		);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-04',
			toasts: h.toasts
		});

		await waitFor(() => expect(h.getTask).toHaveBeenCalled());
		expect(screen.queryByRole('button', { name: 'Approve…' })).not.toBeInTheDocument();
		expect(screen.queryByRole('button', { name: 'Reject…' })).not.toBeInTheDocument();
		// The task is still readable; only the decision is withheld.
		expect(screen.getByText('Wire the export format flag')).toBeInTheDocument();
	});

	it('collapses the review form until asked, and keeps Reject to one box', async () => {
		// The task page offers Approve and Reject, as the legacy task tab did.
		// Request changes, which starts a rework task and carries an annotated
		// comment packet, belongs to the merge preview where the lines are.
		const h = harness();
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-02',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());
		// The badge reads the polled board row, not the once-read detail, so a task
		// approved elsewhere stops saying it is waiting within one poll.
		expect(await screen.findByText('waiting review')).toBeInTheDocument();

		expect(screen.queryByLabelText('Approval summary')).not.toBeInTheDocument();
		await userEvent.click(screen.getByRole('button', { name: 'Approve…' }));

		expect(screen.getByLabelText('Approval summary')).toBeInTheDocument();
		// Not a PR-delivered task, so there is nothing to title.
		expect(screen.queryByLabelText('PR title')).not.toBeInTheDocument();

		await userEvent.click(screen.getByRole('button', { name: 'Reject…' }));

		expect(screen.getByLabelText('Feedback')).toBeInTheDocument();
		expect(screen.queryByLabelText('Approval summary')).not.toBeInTheDocument();
	});

	it('asks for the PR fields only when the task delivers as a pull request', async () => {
		// `pull_request` is `colony.DeliveryPullRequest`. An earlier version compared
		// against `pr`, which no delivery is ever equal to, so these fields silently
		// never appeared on a colony that publishes them.
		// A final gate is the only thing with a branch to publish, so `isFinal` is part
		// of the condition and not decoration.
		const h = harness(taskBoard(), [
			taskDetail({ taskId: 'task-02', isFinal: true, delivery: 'pull_request' })
		]);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-02',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());
		// The toggle names the action it will take, not the generic verb.
		await userEvent.click(await screen.findByRole('button', { name: 'Open PR…' }));

		expect(screen.getByLabelText('PR title')).toBeInTheDocument();
		expect(screen.getByLabelText('PR body')).toBeInTheDocument();
		expect(screen.getByLabelText('Open as draft')).toBeInTheDocument();
		expect(screen.getByLabelText('Run git hooks on push')).toBeInTheDocument();
		// The verb says what it will do, and says "Open" until a PR exists.
		expect(screen.getByRole('button', { name: 'Open PR…' })).toBeInTheDocument();
	});

	it('offers the commit message on a final merge, and no PR fields', async () => {
		const h = harness(taskBoard(), [
			taskDetail({ taskId: 'task-02', isFinal: true, delivery: 'local_merge' })
		]);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-02',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());
		await userEvent.click(await screen.findByRole('button', { name: 'Approve…' }));

		expect(screen.getByLabelText('Commit message')).toBeInTheDocument();
		expect(screen.queryByLabelText('PR title')).not.toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Approve' })).toBeInTheDocument();
	});

	it('says Update PR once the task already has one', async () => {
		const h = harness(taskBoard(), [
			taskDetail({
				taskId: 'task-02',
				isFinal: true,
				delivery: 'pull_request',
				pullRequest: { url: 'https://forge.example/paseka/12', number: 12, state: 'open' }
			})
		]);
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-02',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());

		expect(await screen.findByRole('button', { name: 'Update PR…' })).toBeInTheDocument();
	});

	it('approves with a summary and no commit message of its own', async () => {
		let sent: Record<string, unknown> = {};
		stubFetch((url, init) => {
			if (url.endsWith('/approve')) {
				sent = JSON.parse(String(init?.body ?? '{}'));
				return new Response(JSON.stringify({ traceId: 'trace-1', taskId: 'task-02' }));
			}
			return new Response('{}');
		});
		const h = harness();
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-02',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());
		await userEvent.click(await screen.findByRole('button', { name: 'Approve…' }));

		await userEvent.type(screen.getByLabelText('Approval summary'), 'Checked the flag path.');
		await userEvent.click(screen.getByRole('button', { name: 'Approve' }));

		await waitFor(() => expect(sent.summary).toBe('Checked the flag path.'));
		// An empty optional field is left out rather than sent blank, so the server
		// keeps its own default for it.
		expect(sent).not.toHaveProperty('mergeMessage');
	});

	it('rejects with feedback and says a rework task was created', async () => {
		stubFetch((url) => {
			if (url.endsWith('/reject')) {
				return new Response(
					JSON.stringify({ traceId: 'trace-1', taskId: 'task-02', reworkTaskId: 'task-05' })
				);
			}
			return new Response('{}');
		});
		const h = harness();
		render(TaskDetail, {
			store: h.store,
			traceId: 'trace-01a0bd6963faa14f',
			taskId: 'task-02',
			toasts: h.toasts
		});
		await waitFor(() => expect(h.getTask).toHaveBeenCalled());
		await userEvent.click(await screen.findByRole('button', { name: 'Reject…' }));

		await userEvent.type(screen.getByLabelText('Feedback'), 'The flag needs a default.');
		await userEvent.click(screen.getByRole('button', { name: 'Reject' }));

		await waitFor(() =>
			expect(h.toasts.items.at(-1)?.message).toBe('Rework task task-05 created')
		);
	});
});
