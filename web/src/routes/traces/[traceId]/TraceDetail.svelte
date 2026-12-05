<script lang="ts">
	import { base } from '$app/paths';
	import { goto } from '$app/navigation';
	import { Download, Zap } from 'lucide-svelte';
	import ArtifactViewModal from '$lib/components/ArtifactViewModal.svelte';
	import BeeRunDrawer from '$lib/components/BeeRunDrawer.svelte';
	import DetailRow from '$lib/components/DetailRow.svelte';
	import EnergyMeter from '$lib/components/EnergyMeter.svelte';
	import ExportTraceModal from '$lib/components/ExportTraceModal.svelte';
	import MetaList from '$lib/components/MetaList.svelte';
	import Section from '$lib/components/Section.svelte';
	import SignalCard from '$lib/components/SignalCard.svelte';
	import SplitButton from '$lib/components/SplitButton.svelte';
	import StatusBadge from '$lib/components/StatusBadge.svelte';
	import SessionLaunchDrawer from '../../sessions/SessionLaunchDrawer.svelte';
	import TrailConfigPanel from './TrailConfigPanel.svelte';
	import TrailConditionDecisions from './TrailConditionDecisions.svelte';
	import TrailForkPanel from './TrailForkPanel.svelte';
	import TrailConfigHistory from './TrailConfigHistory.svelte';
	import { createTraceStore, type TraceStore } from '$lib/stores/trace.svelte';
	import { toastStore, type ToastStore } from '$lib/stores/toast.svelte';
	import {
		consolePath,
		runDetailPath,
		sessionDetailPath,
		taskDetailPath,
		traceTimelinePath
	} from '$lib/navigation';
	import {
		artifactIsSkillProposal,
		artifactLabel,
		artifactMeta,
		artifactState,
		formatTimestamp,
		runMeta,
		runStateLabel,
		taskDispatchPendingLabel,
		taskMeta,
		taskPhaseLabel,
		taskPrimaryLabel,
		taskStatusLabel,
		traceAdmissionLabel,
		traceBees,
		traceFlags,
		tracePendingLabel,
		tracePrimaryLabel,
		traceStateBadge,
		trailStageLabel,
		usageRows
	} from '$lib/format';
	import type { MetaRow } from '$lib/format';
	import type { ArtifactView, RunBeeResult, Session } from '$lib/api/types';

	let {
		traceId,
		store = createTraceStore(),
		toasts = toastStore
	}: { traceId: string; store?: TraceStore; toasts?: ToastStore } = $props();

	$effect(() => {
		void store.load(traceId);
		store.start();
		return () => store.stop();
	});

	let viewing = $state<ArtifactView | null>(null);
	let running = $state(false);
	let launching = $state(false);
	let exporting = $state(false);

	/**
	 * The file is already saved when the export closes — the success toast is a
	 * receipt, and the trail page is where the download leaves the operator.
	 */
	function reportExported(filename: string): void {
		toasts.push('success', `Exported ${filename}`);
	}

	/**
	 * A run started from inside a trail joins that trail, so the toast names the bee
	 * rather than offering `Open trail` — the operator is already standing on the page
	 * it would navigate to. The run itself is watched under Runs.
	 *
	 * No `refresh()` here: a read in the same second would report a run that has not
	 * been written yet, and this page already polls, so the poll is what brings it in.
	 */
	function beeRan(result: RunBeeResult): void {
		toasts.push('success', `Run started on ${result.bee} — trail ${result.traceId}`);
	}

	/**
	 * A session is a live terminal, so the launch goes where it can be attached to —
	 * the same `onlaunched` contract the Sessions page follows. Staying here would
	 * leave the operator on the trail with no way to see what they just started.
	 */
	function sessionLaunched(session: Session): void {
		void goto(sessionDetailPath(base, session.sessionId));
	}

	/** The secondary action behind the split's chevron: the shared launch form. */
	const runActions = [{ label: 'Launch session', onselect: () => (launching = true) }];

	const detail = $derived(store.detail);
	const tasks = $derived(detail?.tasks ?? []);
	const runs = $derived(detail?.runs ?? []);
	const events = $derived(detail?.recentEvents ?? []);
	const worktree = $derived(detail?.worktree ?? null);
	const pullRequest = $derived(detail?.pullRequest ?? null);
	const usage = $derived(usageRows(detail?.usage));
	const flags = $derived(detail ? traceFlags(detail) : []);
	/** The one attention badge: active, or the open-failure count; quiet when healed. */
	const stateBadge = $derived(detail ? traceStateBadge(detail) : null);
	/** Work waiting behind the trail's pause: a label, not a task status. */
	const pending = $derived(detail ? tracePendingLabel(detail) : null);
	/** The collapsed block is a preview; the timeline is the full feed. */
	const previewEvents = $derived(events.slice(0, 8));
	const hiddenEvents = $derived(Math.max(0, events.length - previewEvents.length));

	const headline: MetaRow[] = $derived(
		detail
			? [
					{
						label: 'Trace',
						value: detail.traceId,
						mono: true,
						copy: true,
						// The copy button takes width, so the id truncates first; keep it readable.
						hint: [detail.traceId]
					},
					{ label: 'Last activity', value: formatTimestamp(detail.lastActivityAt) },
					{ label: 'Runs', value: String(detail.runCount) },
					{ label: 'Tasks', value: String(detail.taskCount) },
					{ label: 'Bees', value: traceBees(detail) },
					// The admission axis in words, beside the flags. A paused trail with a
					// waiting queue says both, because one is the reason and the other is
					// what it costs.
					{ label: 'Dispatch', value: traceAdmissionLabel(detail) },
					{ label: 'Flags', value: flags.length > 0 ? flags.join(', ') : '—' }
				]
			: []
	);

	/** A value an operator pastes elsewhere carries a copy button; a `—` never does. */
	const worktreeRows: MetaRow[] = $derived(
		worktree
			? [
					{
						label: 'Path',
						value: worktree.path,
						mono: true,
						hint: [worktree.path],
						copy: true
					},
					{ label: 'Branch', value: worktree.branch || '—', mono: Boolean(worktree.branch) },
					{
						label: 'Base SHA',
						value: worktree.baseSha || '—',
						mono: true,
						hint: worktree.baseSha ? [worktree.baseSha] : undefined,
						copy: Boolean(worktree.baseSha)
					},
					{ label: 'Created', value: formatTimestamp(worktree.createdAt) }
				]
			: []
	);

	const pullRequestRows: MetaRow[] = $derived(
		pullRequest?.url
			? [
					{
						label: 'Pull request',
						value: pullRequest.url,
						href: pullRequest.url,
						hint: [pullRequest.url, pullRequest.head ?? 'no head branch']
					}
				]
			: []
	);

	async function topUp(amount: number): Promise<void> {
		const ok = await store.topUp(amount);
		toasts.push(
			ok ? 'success' : 'error',
			ok ? `Honey reserve topped up by +${amount}` : (store.energyError || 'Top-up failed')
		);
	}
</script>

<svelte:head>
	<title>{detail ? tracePrimaryLabel(detail) : 'Trace'} · Queen Console</title>
</svelte:head>

<div class="space-y-6">
	<header class="space-y-3">
		<a class="link text-sm text-base-content/60" href={consolePath(base, '/traces')}>← Traces</a>
		<div class="flex flex-wrap items-start justify-between gap-3">
			<div class="min-w-0 space-y-2">
				{#if store.showSkeletons}
					<span class="skeleton block h-8 w-2/3"></span>
				{:else}
					<h1 class="text-3xl font-bold" data-trace-heading={traceId}>
						{detail ? tracePrimaryLabel(detail) : traceId}
					</h1>
				{/if}
				{#if detail}
					<div class="flex flex-wrap items-center gap-2">
						{#if detail.standing}
							<StatusBadge status="standing" label="standing" />
						{/if}
						{#if detail.forkOf}
							<StatusBadge status="fork" label="experiment fork" />
						{/if}
						{#if detail.configPolicy === 'pinned'}
							<StatusBadge status="pinned" label="pinned" />
						{/if}
						<!-- The energy pause belongs to the whole trail, so it is badged here and
						     never written onto a task. The pending count is the work waiting
						     behind that pause. -->
						{#if detail.paused}
							<StatusBadge status="paused" label="paused" />
						{/if}
						{#if pending}
							<StatusBadge status="pending" label={pending} />
						{/if}
						{#if stateBadge}
							<StatusBadge status={stateBadge.status} label={stateBadge.label} />
						{/if}
						<!-- The stage is the ledger's phase machine, not a run state: `closing`
						     can sit beside `active`, and `gate` appears precisely when nothing is
						     running. Quiet, because the flag beside it is the loud one. -->
						{#if trailStageLabel(detail.stage)}
							<span
								class="badge badge-ghost badge-sm badge-outline"
								data-trail-stage={detail.stage}
							>
								{trailStageLabel(detail.stage)}
							</span>
						{/if}
					</div>
				{/if}
			</div>
			<div class="flex items-center gap-2">
				{#if detail}
					<a class="btn btn-sm" href={traceTimelinePath(base, traceId)}>Open timeline</a>
				{/if}
				<button
					id="trace-export"
					type="button"
					class="btn btn-sm"
					onclick={() => (exporting = true)}
				>
					<Download class="h-4 w-4" strokeWidth={2.5} />
					Export
				</button>
				<SplitButton
					id="trace-run-bee"
					label="Run bee"
					icon={Zap}
					menuLabel="More run actions"
					items={runActions}
					onprimary={() => (running = true)}
				/>
			</div>
		</div>
		{#if detail?.summary}
			<p class="max-w-3xl text-base-content/70">{detail.summary}</p>
		{/if}
	</header>

	{#if store.lastError}
		<div class="alert alert-error" role="alert"><span>{store.lastError}</span></div>
	{/if}

	<!-- Not an error and not skeletons: the cue is on the bus and the trail will be here
	     when a bee takes it. The skeletons are wrong for it — nothing failed, and there is
	     no payload to stand in for — and so is a 404, which would read as the operator's
	     own cue having failed. -->
	{#if store.awaitingTrail}
		<div class="alert alert-info" role="status">
			<span>
				<span class="loading loading-spinner loading-xs" aria-hidden="true"></span>
				This trail has been cued but not picked up yet. It will appear here as soon as a
				bee starts on it.
			</span>
		</div>
	{/if}

	{#if store.showSkeletons}
		<div class="space-y-3" aria-busy="true">
			<span class="skeleton block h-3 w-full"></span>
			<span class="skeleton block h-3 w-2/3"></span>
			<span class="skeleton block h-24 w-full"></span>
		</div>
	{:else if detail}
		<!-- Identity and the honey reserve answer "what is this trail" together, so they share a row on desktop. -->
		<div class="grid grid-cols-1 gap-4 lg:grid-cols-3">
			<Section id="trace-trail" title="Trail" class="lg:col-span-2">
				<MetaList rows={headline} label="Trail" />
			</Section>

			<Section id="trace-honey" title="Honey reserve">
				<EnergyMeter energy={detail} pending={store.topUpPending} error={store.energyError} ontopup={topUp} />
			</Section>
		</div>

		{#if usage.length > 0}
			<Section id="trace-usage" title="LLM usage" note={`${detail.usage?.runCountWithUsage ?? 0} runs reported`} collapsible open={false}>
				<MetaList rows={usage} label="LLM usage" />
			</Section>
		{/if}

		<TrailConfigPanel {store} />
		<TrailForkPanel {store} />

		<Section
			id="trace-artifacts"
			title="Trail artifacts"
			note={store.artifacts.length > 0 ? `${store.artifacts.length} in the comb` : undefined}
		>
			{#if store.artifactsError}
				<p class="text-sm text-error" role="alert">{store.artifactsError}</p>
			{:else if store.artifacts.length === 0}
				<p class="text-sm text-base-content/60">No trail artifacts in the comb.</p>
			{:else}
				<ul class="space-y-2">
					{#each store.artifacts as artifact (artifact.ref)}
						{@const proposal = artifactIsSkillProposal(artifact)}
						<DetailRow
							title={artifactLabel(artifact)}
							meta={artifactMeta(artifact)}
							detail={proposal ? 'Proposed skill — approve, refuse, or trial it in Skills.' : undefined}
							dataKey={artifact.ref}
						>
							{#snippet side()}
								<StatusBadge status={artifactState(artifact)} label={artifactState(artifact)} />
								{#if proposal}
									<a class="btn btn-ghost btn-xs" href={consolePath(base, '/skills')}>Review</a>
								{:else}
									<button
										type="button"
										class="btn btn-ghost btn-xs"
										onclick={() => (viewing = artifact)}
									>
										View
									</button>
								{/if}
							{/snippet}
						</DetailRow>
					{/each}
				</ul>
			{/if}
		</Section>

		<Section id="trace-tasks" title="Tasks" note={tasks.length > 0 ? String(tasks.length) : undefined}>
			{#if tasks.length === 0}
				<p class="text-sm text-base-content/60">No tasks in this trail.</p>
			{:else}
				<ul class="space-y-2">
					{#each tasks as task (task.taskId)}
						{@const taskPending = taskDispatchPendingLabel(task.pending)}
						<DetailRow
							title={taskPrimaryLabel(task)}
							meta={taskMeta(task)}
							href={taskDetailPath(base, detail.traceId, task.taskId)}
							dataKey={task.taskId}
						>
							{#snippet side()}
								<!-- The same label the board uses, so `waiting_review` stops being the
								     one status that prints with an underscore on this page. The status
								     stays true even while the trail has not admitted the dispatch. -->
								<StatusBadge status={task.status} label={taskStatusLabel(task.status)} />
								{#if taskPending}
									<span class="badge badge-ghost badge-sm badge-outline">
										{taskPending}
									</span>
								{/if}
								{#if taskPhaseLabel(task.phase)}
									<span class="badge badge-ghost badge-sm badge-outline">{taskPhaseLabel(task.phase)}</span>
								{/if}
							{/snippet}
						</DetailRow>
					{/each}
				</ul>
			{/if}
		</Section>

		<Section id="trace-runs" title="Runs" note={runs.length > 0 ? String(runs.length) : undefined}>
			{#if runs.length === 0}
				<p class="text-sm text-base-content/60">No runs in this trail.</p>
			{:else}
				<ul class="space-y-2">
					{#each runs as run (run.agentId)}
						<DetailRow
							title={run.bee || run.agentId}
							meta={run.taskId ? `${run.agentId} · ${run.taskId}` : run.agentId}
							detail={runMeta(run)}
							href={runDetailPath(base, run.traceId, run.agentId)}
							dataKey={run.agentId}
						>
							{#snippet side()}
								<StatusBadge status={run.state} label={runStateLabel(run.state)} />
							{/snippet}
						</DetailRow>
					{/each}
				</ul>
			{/if}
		</Section>

		<TrailConditionDecisions {store} />

		{#if worktree}
			<Section id="trace-worktree" title="Worktree" collapsible open={false}>
				<MetaList rows={worktreeRows} label="Worktree" />
				{#if pullRequestRows.length > 0}
					<MetaList rows={pullRequestRows} label="Pull request" />
				{/if}
			</Section>
		{/if}

		<Section
			id="trace-events"
			title="Recent events"
			note={events.length > 0 ? `last ${events.length}` : undefined}
			collapsible
			open={false}
		>
			{#if events.length === 0}
				<p class="text-sm text-base-content/60">No recent events.</p>
			{:else}
				<ul class="space-y-2">
					{#each previewEvents as event (event.id)}
						<SignalCard signal={event} showTrace={false} />
					{/each}
				</ul>
				{#if hiddenEvents > 0}
					<p class="mt-2 text-xs text-base-content/50">
						{hiddenEvents} older {hiddenEvents === 1 ? 'event' : 'events'} on the timeline.
					</p>
				{/if}
			{/if}
		</Section>

		<TrailConfigHistory {store} />
	{/if}
</div>

<ArtifactViewModal
	open={viewing !== null}
	{traceId}
	artifact={viewing}
	onclose={() => (viewing = null)}
/>

<BeeRunDrawer
	open={running}
	{traceId}
	onclose={() => (running = false)}
	onran={beeRan}
/>

<SessionLaunchDrawer
	open={launching}
	initialTraceId={traceId}
	onclose={() => (launching = false)}
	onlaunched={sessionLaunched}
/>

<ExportTraceModal
	open={exporting}
	{traceId}
	onclose={() => (exporting = false)}
	onexported={reportExported}
/>
