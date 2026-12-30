<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	/** One icon action of a row. On a phone every action moves into one menu. */
	export type RowAction = { key: string; icon: IconName; label: string; title?: string; onclick: () => void; disabled?: boolean; testid?: string };
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	// One row of a Library tab: a season of a show, an album of an artist. Opens to its children (episodes, tracks); the same shape for both.
	import Icon from './Icon.svelte';
	import Menu from './Menu.svelte';
	import ProgressBar from './ProgressBar.svelte';
	import RowIcon from './RowIcon.svelte';

	let {
		name,
		open = false,
		ontoggle,
		cover,
		note,
		count,
		countTone = '',
		pct = null,
		dim = false,
		lead,
		notes,
		extra,
		actions = [],
		actionsLabel,
		testid,
		children
	}: {
		name: string;
		open?: boolean;
		ontoggle: () => void;
		/** An album's cover. */
		cover?: string;
		/** The small line under the name. */
		note?: Snippet;
		count?: string;
		countTone?: 'full' | 'part' | 'none' | '';
		/** The row's own slim bar: how much is in the Library. */
		pct?: number | null;
		/** A row that is left out. */
		dim?: boolean;
		/** Before the row: the keep tick. */
		lead?: Snippet;
		/** After the count: downloading, failed, next air date. */
		notes?: Snippet;
		/** Before the icons, on wide screens only (the Include button). */
		extra?: Snippet;
		actions?: RowAction[];
		actionsLabel?: string;
		testid?: string;
		/** The open row's body: episodes, tracks. */
		children?: Snippet;
	} = $props();
	const items = $derived(actions.map((a) => ({ label: a.title ?? a.label, icon: a.icon, disabled: a.disabled, onselect: a.onclick })));
</script>

<section class="lrow" class:open class:dim data-testid={testid}>
	<div class="head">
		{@render lead?.()}
		<button type="button" class="main" aria-expanded={open} onclick={ontoggle}>
			{#if cover}<img class="cover" src={cover} alt="" loading="lazy" decoding="async" onerror={(e) => ((e.currentTarget as HTMLImageElement).style.visibility = 'hidden')} />{/if}
			<span class="name"><b>{name}</b>{#if note}<small>{@render note()}</small>{/if}</span>
			{#if count}<span class="count {countTone}" data-testid="row-count">{count}</span>{/if}
			{@render notes?.()}
			{#if pct != null}<span class="lbar"><ProgressBar value={pct} size="sm" tone="neutral" label={name} /></span>{/if}
			<span class="chev" aria-hidden="true"><Icon name="chevronDown" size={16} /></span>
		</button>
		{#if actions.length || extra}
			<span class="acts">
				{@render extra?.()}
				{#each actions as a (a.key)}<RowIcon icon={a.icon} label={a.label} title={a.title} disabled={a.disabled} data-testid={a.testid} onclick={a.onclick} />{/each}
			</span>
			{#if actions.length}<span class="menu"><Menu label={actionsLabel ?? name} {items} variant="icon" icon="more" align="end" width={240} /></span>{/if}
		{/if}
	</div>
	{#if open}<div class="body">{@render children?.()}</div>{/if}
</section>

<style>
	.lrow { border-radius: var(--r-panel); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); overflow: hidden; }
	.lrow.dim { opacity: .6; }
	.head { display: flex; align-items: center; gap: 8px; padding: 0 12px 0 20px; min-height: 66px; }
	.main { flex: 1; min-width: 0; display: flex; align-items: center; gap: 12px; min-height: 66px; padding: 4px 0; border: 0; background: none; color: var(--text); font: inherit; text-align: start; cursor: pointer; }
	.main:focus-visible { outline: none; box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	.cover { flex: none; width: 44px; height: 44px; border-radius: var(--r-sm); object-fit: cover; background: color-mix(in srgb, var(--text) 8%, transparent); }
	.name { display: grid; gap: 3px; min-width: 0; }
	.name b { font: 600 15px/1.2 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.name small { color: var(--text-muted); font: 500 13px/1.3 var(--font-ui); }
	.count { flex: none; display: inline-flex; align-items: center; justify-content: center; background: color-mix(in srgb, var(--text) 9%, transparent); color: var(--text);  white-space: nowrap; min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); font: var(--count-font); font-variant-numeric: tabular-nums; }
	.count.full { background: color-mix(in srgb, var(--ok) 16%, transparent); color: var(--ok-text); }
	.count.part { background: color-mix(in srgb, var(--wait) 16%, transparent); color: var(--wait-text); }
	.count.none { background: color-mix(in srgb, var(--fail) 14%, transparent); color: var(--fail-text); }
	.lbar { flex: none; width: 72px; }
	.chev { margin-inline-start: auto; display: grid; color: var(--text-muted); transition: transform var(--dur-fast) var(--ease-out); }
	.lrow.open .chev { transform: rotate(180deg); }
	.acts { display: flex; align-items: center; gap: 2px; }
	.menu { display: none; }
	.body { border-top: .5px solid color-mix(in srgb, var(--text) 8%, transparent); }
	/* Phones: the tick box and one menu (every action lives in it), so a thumb can't hit the wrong icon. */
	@media (max-width: 639px) {
		.acts { display: none; }
		.menu { display: inline-flex; }
		.menu :global(.trigger) { min-width: 36px; min-height: 36px; }
		.head { padding: 0 6px 0 10px; gap: 6px; }
		.lbar, .chev { display: none; }
		.cover { width: 40px; height: 40px; }
	}
</style>
