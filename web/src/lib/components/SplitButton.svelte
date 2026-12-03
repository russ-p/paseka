<script lang="ts">
	import { tick } from 'svelte';
	import type { ComponentType, SvelteComponent } from 'svelte';
	import { ChevronDown } from 'lucide-svelte';

	interface SplitMenuItem {
		label: string;
		onselect: () => void;
	}

	let {
		id,
		label,
		icon,
		menuLabel,
		items,
		onprimary
	}: {
		/** The primary segment's id, when a page has a test or deep-link hook for it. */
		id?: string;
		/** The primary action's visible name, which is also its accessible name. */
		label: string;
		/** A lucide glyph for the primary action; the chevron is the component's own. */
		icon?: ComponentType<SvelteComponent<{ class?: string; strokeWidth?: number | string }>>;
		/** Names the secondary segment and the menu it opens — never an icon alone. */
		menuLabel: string;
		items: SplitMenuItem[];
		onprimary: () => void;
	} = $props();

	let open = $state(false);
	let root = $state<HTMLDivElement>();
	let trigger = $state<HTMLButtonElement>();
	let menu = $state<HTMLUListElement>();

	const Icon = $derived(icon);

	/**
	 * The menu is a transient popup, so it owns no state of its own beyond `open`:
	 * Escape returns focus to the segment that opened it, the way `Modal` does, and
	 * an outside pointer press dismisses it without stealing focus back.
	 */
	function close(returnFocus: boolean): void {
		if (!open) return;
		open = false;
		if (returnFocus) trigger?.focus();
	}

	function toggle(): void {
		if (open) close(false);
		else open = true;
	}

	function choose(item: SplitMenuItem): void {
		close(true);
		item.onselect();
	}

	/** The primary segment is still the same action when the menu happens to be open. */
	function runPrimary(): void {
		close(false);
		onprimary();
	}

	function menuButtons(): HTMLButtonElement[] {
		return Array.from(menu?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]') ?? []);
	}

	function triggerKeydown(event: KeyboardEvent): void {
		if (event.key === 'ArrowDown') {
			event.preventDefault();
			open = true;
		} else if (event.key === 'Escape' && open) {
			event.preventDefault();
			close(true);
		}
	}

	function menuKeydown(event: KeyboardEvent): void {
		if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			close(true);
			return;
		}
		if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return;
		const entries = menuButtons();
		if (entries.length === 0) return;
		event.preventDefault();
		const current = entries.indexOf(document.activeElement as HTMLButtonElement);
		let next = 0;
		if (event.key === 'End') next = entries.length - 1;
		else if (event.key === 'ArrowDown') next = current < 0 ? 0 : (current + 1) % entries.length;
		else if (event.key === 'ArrowUp')
			next = current < 0 ? entries.length - 1 : (current - 1 + entries.length) % entries.length;
		entries[next]?.focus();
	}

	/** Opening moves focus into the menu, so a keyboard operator lands on its entries. */
	$effect(() => {
		if (!open) return;
		void tick().then(() => menuButtons()[0]?.focus());
	});

	/** A press anywhere else dismisses the menu; focus is not pulled back. */
	$effect(() => {
		if (!open) return;
		function onPointerDown(event: PointerEvent): void {
			if (root?.contains(event.target as Node)) return;
			open = false;
		}
		document.addEventListener('pointerdown', onPointerDown);
		return () => document.removeEventListener('pointerdown', onPointerDown);
	});
</script>

<div class="relative" bind:this={root}>
	<div class="join">
		<button {id} type="button" class="btn btn-primary btn-sm join-item" onclick={runPrimary}>
			{#if Icon}
				<Icon class="h-4 w-4" strokeWidth={2.5} />
			{/if}
			{label}
		</button>
		<button
			bind:this={trigger}
			type="button"
			class="btn btn-primary btn-sm join-item px-2"
			aria-label={menuLabel}
			aria-haspopup="menu"
			aria-expanded={open}
			onclick={toggle}
			onkeydown={triggerKeydown}
		>
			<ChevronDown class="h-4 w-4" strokeWidth={2.5} />
		</button>
	</div>

	{#if open}
		<ul
			bind:this={menu}
			class="menu absolute right-0 z-30 mt-1 w-48 rounded-box border border-base-300 bg-base-100 p-1 shadow-lg"
			role="menu"
			aria-label={menuLabel}
			onkeydown={menuKeydown}
		>
			{#each items as item (item.label)}
				<li role="none">
					<button
						type="button"
						role="menuitem"
						class="w-full text-left"
						onclick={() => choose(item)}
					>
						{item.label}
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>
