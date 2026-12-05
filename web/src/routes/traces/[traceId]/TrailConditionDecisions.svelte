<script lang="ts">
	import Section from '$lib/components/Section.svelte';
	import StatusBadge from '$lib/components/StatusBadge.svelte';
	import { formatDuration, formatTimestamp } from '$lib/format';
	import type { TraceStore } from '$lib/stores/trace.svelte';
	import type { ConditionDecision } from '$lib/api/types';

	let { store }: { store: TraceStore } = $props();

	const projection = $derived(store.conditions);
	const decisions = $derived(projection?.decisions ?? []);
	const skipped = $derived(decisions.filter((decision) => decision.verdict === 'skip').length);
	const note = $derived(
		store.conditionsError
			? 'unavailable'
			: projection === null
				? 'loading'
				: decisions.length === 0
					? 'none'
					: `${skipped} skipped · ${decisions.length} decision${decisions.length === 1 ? '' : 's'}`
	);

	/** The admission verdict is the badge; `run` reads as admitted, `skip` stays quiet, `error` pops. */
	function verdictStatus(verdict: string): string {
		switch (verdict) {
			case 'run':
				return 'ready';
			case 'skip':
				return 'skipped';
			default:
				return 'error';
		}
	}

	function eventLabel(decision: ConditionDecision): string {
		const event = decision.eventType || '—';
		const kind = decision.eventKind ? ` · ${decision.eventKind}` : '';
		const id = decision.eventId ? ` · ${decision.eventId}` : '';
		return `${event}${kind}${id}`;
	}

	/** stderr is where a predicate usually explains itself; stdout is the fallback. */
	function reason(decision: ConditionDecision): string {
		return (decision.stderrTail?.trim() || decision.stdoutTail?.trim() || '').replace(/\r?\n+$/, '');
	}

	function reasonLabel(decision: ConditionDecision): string {
		return decision.stderrTail?.trim() ? 'reason (stderr)' : 'reason (stdout)';
	}

	function flags(decision: ConditionDecision): string {
		const out: string[] = [];
		if (decision.timedOut) out.push('timed out');
		if (decision.signaled) out.push(decision.signal ? `signaled (${decision.signal})` : 'signaled');
		if (decision.truncated) out.push('output truncated');
		return out.join(', ');
	}
</script>

<Section id="trace-conditions" title="Condition decisions" {note}>
	{#if store.conditionsError}
		<p class="text-sm text-error" role="alert">{store.conditionsError}</p>
	{:else if projection === null}
		<p class="text-sm text-base-content/60">Loading condition decisions…</p>
	{:else if decisions.length === 0}
		<p class="text-sm text-base-content/60" data-condition-empty>
			No condition decisions recorded for this trail.
		</p>
	{:else}
		<ul class="space-y-2">
			{#each decisions as decision (decision.evaluationId)}
				<li
					class="rounded-box border border-base-300 px-3 py-2"
					data-condition-decision={decision.evaluationId}
				>
					<div class="flex flex-wrap items-start justify-between gap-2">
						<div class="min-w-0">
							<p class="text-sm font-medium">
								{decision.bee || '—'}
								<span class="text-xs text-base-content/50">· rule {decision.ruleIndex}</span>
							</p>
							<p class="truncate font-mono text-xs text-base-content/50">
								{eventLabel(decision)}
							</p>
							<p class="text-xs text-base-content/60">
								exit {decision.exitCode} · {formatDuration(decision.durationMs)} · workspace
								{decision.workspace || '—'}
								{#if decision.onError}· on_error {decision.onError}{/if}
							</p>
							{#if flags(decision)}
								<p class="text-xs text-warning">{flags(decision)}</p>
							{/if}
							{#if decision.error}
								<p class="text-xs text-error">error: {decision.error}</p>
							{/if}
						</div>
						<div class="flex shrink-0 flex-col items-end gap-1">
							<StatusBadge
								status={verdictStatus(decision.verdict)}
								label={decision.verdict}
							/>
							<span class="text-xs text-base-content/50">
								{formatTimestamp(decision.evaluatedAt)}
							</span>
						</div>
					</div>
					{#if reason(decision)}
						<div class="mt-2 border-t border-base-300 pt-2">
							<p class="text-xs text-base-content/50">{reasonLabel(decision)}</p>
							<pre class="whitespace-pre-wrap break-words font-mono text-xs text-base-content/70"
								>{reason(decision)}</pre
							>
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
	{#if projection && projection.warnings.length > 0}
		<ul class="mt-2 space-y-1 text-xs text-warning" data-condition-warnings>
			{#each projection.warnings as warning (`${warning.group}/${warning.kind}/${warning.detail}`)}
				<li>[{warning.group}/{warning.kind}] {warning.detail}</li>
			{/each}
		</ul>
	{/if}
</Section>
