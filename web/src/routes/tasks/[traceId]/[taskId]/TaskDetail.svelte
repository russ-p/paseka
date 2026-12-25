<script lang="ts">
	import { base } from '$app/paths';
	import { ChevronRight, Play, RotateCcw, Ban, SkipForward } from 'lucide-svelte';
	import MetaList from '$lib/components/MetaList.svelte';
	import Section from '$lib/components/Section.svelte';
	import StatusBadge from '$lib/components/StatusBadge.svelte';
	import { cancelTask, retryTask, skipTask, startTask } from '$lib/api/client';
	import {
		formatTimestamp,
		runStateLabel,
		taskDispatchPendingLabel,
		taskIdentityRows,
		taskPhaseLabel,
		taskRunMeta,
		taskStatusLabel,
		taskTitle
	} from '$lib/format';
	import {
		consolePath,
		reviewDetailPath,
		runDetailPath,
		taskDetailPath,
		traceDetailPath
	} from '$lib/navigation';
	import { createTaskStore, type TaskStore } from '$lib/stores/task.svelte';
	import { toastStore, type ToastStore } from '$lib/stores/toast.svelte';
	import ReviewActions from '$lib/components/ReviewActions.svelte';

	let {
		store = createTaskStore(),
		traceId = '',
		taskId = '',
		toasts = toastStore
	}: {
		store?: TaskStore;
		traceId?: string;
		taskId?: string;
		toasts?: ToastStore;
	} = $props();

	let acting = $state<'start' | 'retry' | null>(null);
	let retiring = $state<'cancel' | 'skip' | null>(null);
	let openClose = $state<'cancel' | 'skip' | null>(null);
	let closeReason = $state('');
	let actionError = $state('');

	$effect(() => {
		store.start();
		return () => store.stop();
	});

	$effect(() => {
		if (traceId && taskId) void store.select(traceId, taskId);
	});

	const task = $derived(store.current);
	const identityRows = $derived(taskIdentityRows(task, (id) => traceDetailPath(base, id)));

	/**
	 * A task has no `canStart` of its own once the detail is in hand — the board
	 * row's answer can be minutes old — so the button re-reads the row rather than
	 * re-deciding the rule, and reports the server's refusal as itself.
	 */
	/**
	 * The server answers `null` for a task no run has touched, and Go marshals a nil
	 * slice that way, so the list is normalised once here rather than at each of the
	 * three places that ask it how long it is.
	 */
	const linkedRuns = $derived(task?.runs ?? []);

	const row = $derived(store.row);
	/**
	 * The status comes from the board row when there is one. The detail is read once
	 * and the board is polled every five seconds, so a task approved in another tab
	 * would keep announcing itself as waiting for review here for as long as the page
	 * stayed open — the badge would disagree with the board it links back to.
	 */
	const status = $derived(row?.status ?? task?.status ?? '');
	/**
	 * The phase comes from the row for the same reason: it is the ledger's answer
	 * on the polled board, and the tag never replaces the status word beside it.
	 */
	const phase = $derived(row?.phase ?? task?.phase ?? '');
	/**
	 * The admission marker comes from the row for the same reason the status does:
	 * the board is what polls, and a task deferred by a trail's exhausted reserve
	 * still shows the lifecycle status it really has.
	 */
	const pendingDispatch = $derived(row?.pendingDispatch ?? task?.pendingDispatch ?? false);
	const pendingLabel = $derived(taskDispatchPendingLabel(pendingDispatch));
	/**
	 * The board row's answer when there is one — it is the thing the board itself
	 * renders, so a task approved in another tab stops offering the decision the
	 * moment the board stops offering it. A deep link has no row at all, and the
	 * fetched detail carries the same flags, so the answer falls back rather than
	 * failing closed: a task linked from a trail would otherwise have no way to be
	 * approved at all.
	 */
	const canStart = $derived(row?.canStart ?? task?.canStart ?? false);
	const canRetry = $derived(row?.canRetry ?? task?.canRetry ?? false);
	/**
	 * Only planned and ready work can be retired. The two flags come from the same
	 * ledger guard the CLI uses, so a running task never offers a cancel that the
	 * server would refuse (in-flight work is `paseka kill`).
	 */
	const canCancel = $derived(row?.canCancel ?? task?.canCancel ?? false);
	const canSkip = $derived(row?.canSkip ?? task?.canSkip ?? false);
	/**
	 * Both flags, not either. `ReviewActions` always renders approve and reject
	 * together, so offering it on a task the server lets you approve but not reject
	 * would put a button on screen that the server refuses — and the legacy required
	 * both as well.
	 */
	const reviewable = $derived(
		(row?.canApprove ?? task?.canApprove ?? false) &&
			(row?.canReject ?? task?.canReject ?? false)
	);

	/**
	 * Where the diff is read. The patch lives on the review route, and without this
	 * link the only way onto it from a gated task is to open the review queue and
	 * find this trail among the others by eye — which is the whole reason an
	 * operator reads a task here and then has to go looking for the change.
	 *
	 * The link lands on the **proposal**, not on the merge preview below it: the
	 * proposal is where the operator can tell that there is no branch on this
	 * machine, or nothing to merge, and its own header offers the way back here.
	 * Skipping a level for the shortcut would leave a task page one step from a
	 * preview whose only exits are `Back to review` and `All reviews`.
	 */
	const reviewHref = $derived(
		task ? reviewDetailPath(base, task.traceId, task.taskId) : ''
	);
	/**
	 * What the link is about — a destination — and what is behind it, which is not
	 * the same thing and changes with the gate. A final gate has a patch to read and
	 * notes to leave on it; a mid-trail review merges nothing, so it offers only the
	 * proposal. Promising a diff in the label would be a promise the second one
	 * cannot keep, and the diff `ReviewActions` shows for the PR title is a form
	 * field rather than a patch.
	 */
	const reviewLinkNote = $derived(
		task?.isFinal
			? 'the diff this gate merges, and the notes you can leave on it'
			: 'the proposal this gate is waiting on — nothing merges here'
	);

	async function act(action: 'start' | 'retry'): Promise<void> {
		if (!task) return;
		acting = action;
		actionError = '';
		try {
			const result =
				action === 'start'
					? await startTask(task.traceId, task.taskId)
					: await retryTask(task.traceId, task.taskId);
			toasts.push(
				'success',
				result.message ?? (action === 'start' ? 'Task started' : 'Task started again')
			);
			await store.refresh();
			await store.select(task.traceId, task.taskId);
		} catch (cause) {
			actionError = cause instanceof Error ? cause.message : String(cause);
		} finally {
			acting = null;
		}
	}

	/**
	 * Retiring is terminal, so the verb opens a one-question confirmation rather
	 * than firing on the first click. The reason is optional for the Console (the
	 * server records its own default), and the form stays open on failure with
	 * what the operator wrote.
	 */
	async function retire(action: 'cancel' | 'skip'): Promise<void> {
		if (!task || retiring !== null) return;
		retiring = action;
		actionError = '';
		try {
			const reason = closeReason.trim();
			const close = reason === '' ? {} : { reason };
			const result =
				action === 'cancel'
					? await cancelTask(task.traceId, task.taskId, close)
					: await skipTask(task.traceId, task.taskId, close);
			toasts.push(
				'success',
				result.message ?? `Task ${action === 'cancel' ? 'cancelled' : 'skipped'}`
			);
			openClose = null;
			closeReason = '';
			await store.refresh();
			await store.select(task.traceId, task.taskId);
		} catch (cause) {
			actionError = cause instanceof Error ? cause.message : String(cause);
		} finally {
			retiring = null;
		}
	}

	function settled(outcome: { tone: 'success' | 'warning'; message: string }): void {
		toasts.push(outcome.tone, outcome.message);
		void store.refresh();
		void store.select(task?.traceId ?? '', task?.taskId ?? '');
	}
</script>

<svelte:head>
	<title>Task {taskId || ''} · Queen Console</title>
</svelte:head>

<div class="space-y-6">
	<header class="min-w-0 space-y-1">
		<a class="link text-xs text-base-content/60" href={consolePath(base, '/tasks')}>← Tasks</a>
		<div class="flex flex-wrap items-center gap-2">
			<h1 class="text-2xl font-bold">{task ? taskTitle(task) : taskId || 'Task'}</h1>
			{#if task}
				<StatusBadge status={status} label={taskStatusLabel(status)} />
				{#if pendingLabel}
					<span class="badge badge-ghost badge-sm badge-outline">
						{pendingLabel}
					</span>
				{/if}
				{#if taskPhaseLabel(phase)}
					<span class="badge badge-ghost badge-sm badge-outline">{taskPhaseLabel(phase)}</span>
				{/if}
				{#if row?.review && row.review !== 'none'}
					<span class="badge badge-ghost badge-sm">{row.review} review</span>
				{/if}
			{/if}
		</div>
		{#if task}
			<p class="text-base-content/70">
				<span class="font-mono">{task.taskId}</span>
				{#if task.bee}for {task.bee}{/if}
				{#if task.sector}in {task.sector}{/if}
			</p>
		{/if}
	</header>

	{#if store.lastError}
		<div class="alert alert-error" role="alert"><span>{store.lastError}</span></div>
	{/if}
	{#if actionError}
		<div class="alert alert-error" role="alert"><span>{actionError}</span></div>
	{/if}

	{#if store.detailError && !task}
		<div class="card bg-base-100 shadow-sm">
			<div class="card-body items-center py-16 text-center">
				<h2 class="card-title text-xl">Task not found</h2>
				<p class="text-base-content/70">
					No task <span class="font-mono">{taskId}</span> on trail
					<span class="font-mono">{traceId}</span>. It may have been removed from the ledger, or the
					ids may be mistyped.
				</p>
				<a class="btn btn-sm mt-2" href={consolePath(base, '/tasks')}>All tasks</a>
			</div>
		</div>
	{:else if store.detailLoading && !task}
		<div class="space-y-3" aria-busy="true">
			<span class="skeleton block h-8 w-1/2"></span>
			<span class="skeleton block h-40 w-full"></span>
		</div>
	{:else if task}
		<!-- Start and Retry are the two things an operator does to a task that is
		     sitting still, so they sit above the detail rather than inside it, and
		     they appear only when the server says the task is eligible. -->
		{#if canStart || canRetry}
			<div class="flex flex-wrap items-center gap-2">
				{#if canStart}
					<button
						id="task-start"
						type="button"
						class="btn btn-primary btn-sm"
						disabled={acting !== null}
						onclick={() => void act('start')}
					>
						<Play class="h-4 w-4" strokeWidth={2.5} />
						{acting === 'start' ? 'Starting…' : 'Start'}
					</button>
				{/if}
				{#if canRetry}
					<button
						id="task-retry"
						type="button"
						class="btn btn-sm"
						disabled={acting !== null}
						onclick={() => void act('retry')}
					>
						<RotateCcw class="h-4 w-4" strokeWidth={2.5} />
						{acting === 'retry' ? 'Retrying…' : 'Retry'}
					</button>
				{/if}
				<span class="flex flex-wrap gap-x-2 text-xs text-base-content/50">
					{#if canStart}
						<span>Starts this task.</span>
					{/if}
					{#if canRetry}
						<span>Starts this task again after a failed attempt.</span>
					{/if}
				</span>
			</div>
		{/if}

		<!-- A planned or ready task is the one an operator can still retire without
		     killing the trail. Running work keeps `paseka kill`; a task waiting on
		     human review keeps its review actions. -->
		{#if canCancel || canSkip}
			<div class="flex flex-wrap items-center gap-2">
				{#if canCancel}
					<button
						id="task-cancel"
						type="button"
						class="btn btn-warning btn-outline btn-sm"
						aria-expanded={openClose === 'cancel'}
						onclick={() => (openClose = openClose === 'cancel' ? null : 'cancel')}
					>
						<Ban class="h-4 w-4" strokeWidth={2.5} />
						Cancel…
					</button>
				{/if}
				{#if canSkip}
					<button
						id="task-skip"
						type="button"
						class="btn btn-sm"
						aria-expanded={openClose === 'skip'}
						onclick={() => (openClose = openClose === 'skip' ? null : 'skip')}
					>
						<SkipForward class="h-4 w-4" strokeWidth={2.5} />
						Skip…
					</button>
				{/if}
				<span class="flex flex-wrap gap-x-2 text-xs text-base-content/50">
					{#if canCancel}
						<span>Stops this task; dependents keep their dependencies.</span>
					{/if}
					{#if canSkip}
						<span>Skips this task; dependents keep their dependencies.</span>
					{/if}
				</span>
			</div>
			{#if openClose}
				<form
					class="space-y-2 rounded-box border border-base-300 p-3"
					onsubmit={(event) => {
						event.preventDefault();
						void retire(openClose!);
					}}
				>
					<p class="text-sm">
						{openClose === 'cancel'
							? 'Cancel this task without running it? The trail keeps everything else.'
							: 'Skip this task as deliberately superseded? It will not run.'}
					</p>
					<label class="fieldset-legend" for="task-close-reason">Reason (optional)</label>
					<input
						id="task-close-reason"
						class="input input-bordered input-sm w-full"
						bind:value={closeReason}
						placeholder="why this task is retired"
					/>
					<div class="flex flex-wrap gap-2">
						<button
							type="submit"
							class="btn btn-warning btn-sm"
							disabled={retiring !== null}
						>
							{retiring === openClose
								? openClose === 'cancel'
									? 'Cancelling…'
									: 'Skipping…'
								: openClose === 'cancel'
									? 'Cancel task'
									: 'Skip task'}
						</button>
						<button type="button" class="btn btn-sm" onclick={() => (openClose = null)}>
							Keep it
						</button>
					</div>
				</form>
			{/if}
		{/if}

		<Section id="task-identity" title="Task">
			<MetaList rows={identityRows} label="Task identity" columns={2} />
		</Section>

		<!-- The body is the literal prompt, often long, and reading a task is about
		     what it did — so it is folded, like the run's. -->
		{#if task.body}
			<Section
				id="task-body"
				title="Body"
				note="what the bee is handed"
				collapsible
				open={false}
			>
				<pre
					class="max-h-96 overflow-auto rounded-box bg-base-200/50 p-3 font-mono text-xs whitespace-pre-wrap">{task.body}</pre
				>
			</Section>
		{/if}

		{#if task.summary}
			<Section id="task-summary" title="Summary" note="as the bee wrote it" collapsible open={false}>
				<pre
					class="max-h-96 overflow-auto rounded-box bg-base-200/50 p-3 font-mono text-xs whitespace-pre-wrap">{task.summary}</pre
				>
			</Section>
		{/if}

		{#if task.traceSummary}
			<Section
				id="task-trace-summary"
				title="Trail summary"
				note="the whole trail, at the final gate"
			>
				<p class="text-sm whitespace-pre-wrap">{task.traceSummary}</p>
			</Section>
		{/if}

		<Section
			id="task-runs"
			title="Linked runs"
			note={linkedRuns.length > 0 ? `${linkedRuns.length} recorded` : undefined}
		>
			{#if linkedRuns.length === 0}
				<p class="text-base-content/70">
					No runs yet. A task's runs appear once a bee picks this task up.
				</p>
			{:else}
				<ul class="space-y-2" aria-label="Linked runs">
					{#each linkedRuns as run (run.agentId)}
						<li>
							<a
								class="flex flex-wrap items-center gap-2 rounded-box bg-base-100 p-3 shadow-sm transition-colors hover:bg-base-200"
								href={runDetailPath(base, task.traceId, run.agentId)}
							>
								<span class="min-w-0">
									<span class="block text-sm font-medium">{run.bee || run.agentId}</span>
									<span class="block font-mono text-xs text-base-content/60">{run.agentId}</span>
									{#if taskRunMeta(run) !== ''}
										<span class="block text-xs text-base-content/50">{taskRunMeta(run)}</span>
									{/if}
								</span>
								<span class="ml-auto">
									<StatusBadge status={run.runStatus ?? ''} label={runStateLabel(run.runStatus ?? '')} />
								</span>
							</a>
						</li>
					{/each}
				</ul>
			{/if}
		</Section>

		<!-- Approve and reject live here rather than only on the review queue: this is
		     where a task is read, and a gated task that could not be answered from the
		     page it is read on would be a step backwards from the legacy console. The
		     PR fields are collapsed under Approve, and Reject stays one box.
		     Reading is the other half of the decision and it lives on the review
		     route, so the way there sits with the buttons rather than being left to a
		     trip through the queue. -->
		{#if reviewable}
			<Section id="task-review" title="Review" note="this task is waiting on you">
				<div class="mb-3 flex flex-wrap items-center gap-2">
					<a class="btn btn-sm" href={reviewHref}>
						Open review
						<ChevronRight class="h-4 w-4" strokeWidth={2.5} />
					</a>
					<span class="text-xs text-base-content/50">{reviewLinkNote}</span>
				</div>
				<ReviewActions {task} onsettled={settled} />
			</Section>
		{/if}
	{/if}
</div>
