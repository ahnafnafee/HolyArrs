<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	export type StatusFact = { k: string; icon?: IconName; v: string; title?: string };
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	// The Library tab's status card, the same for a movie, a show and an artist: what you have, what is happening, a few facts, one bar, and the buttons for it.
	import Icon from './Icon.svelte';
	import ProgressBar from './ProgressBar.svelte';
	import StatusDot from './StatusDot.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	let {
		kind,
		title,
		sub,
		pct = null,
		facts = [],
		warn,
		actions,
		fact,
		children
	}: {
		kind: 'have' | 'downloading' | 'failed' | 'missing';
		title: string;
		sub?: string;
		/** Downloading only: 0 to 100. */
		pct?: number | null;
		facts?: StatusFact[];
		/** A warning under the sub line, such as a file far from the runtime. */
		warn?: string;
		/** Buttons on the right: Search now, Choose a release. */
		actions?: Snippet;
		/** Replaces the icon of one chip. */
		fact?: Snippet<[StatusFact]>;
		/** Notices under the facts. */
		children?: Snippet;
	} = $props();
</script>

<h3 class="status-head">{t('ui.statusCard.heading')}</h3>
<section class="status {kind}" data-testid="status-card" data-kind={kind}>
	<div class="text">
		<p class="title"><StatusDot tone={kind} />{title}</p>
		{#if sub}<p class="sub">{sub}</p>{/if}
		{#if warn}<p class="warn" data-testid="length-off"><Icon name="alert" size={14} />{warn}</p>{/if}
		{@render children?.()}
		{#if facts.length}
			<p class="facts">{#each facts as f (f.k)}<span class="fact" title={f.title ?? f.v}>{#if fact}{@render fact(f)}{:else if f.icon}<Icon name={f.icon} size={13} />{/if}{f.v}</span>{/each}</p>
		{/if}
		{#if pct != null}<div class="sbar"><ProgressBar value={pct} size="sm" tone="neutral" label={t('discover.titleLibrary.downloadProgress')} /></div>{/if}
	</div>
	{#if actions}<div class="actions">{@render actions()}</div>{/if}
</section>

<style>
	.status-head { margin: 0 0 12px; font: 700 20px/1.2 var(--font-ui); letter-spacing: -.01em; }
	.status { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 16px; padding: 20px; border-radius: var(--r-panel); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); }
	.status.failed { background: color-mix(in srgb, var(--fail) 8%, var(--surface-1)); }
	.text { flex: 1 1 320px; min-width: 0; }
	.title { display: flex; align-items: center; gap: 10px; margin: 0; font: 700 22px/1.2 var(--font-ui); letter-spacing: -.01em; }
	.sub, .warn { margin: 6px 0 0 20px; font: 500 14px/1.4 var(--font-ui); }
	.sub { color: var(--text-muted); }
	.warn { display: flex; align-items: flex-start; gap: 6px; color: var(--fail-text); }
	.warn :global(svg) { flex: none; margin-top: 3px; }
	.facts { display: flex; flex-wrap: wrap; gap: 6px; margin: 12px 0 0 20px; }
	.fact { display: inline-flex; align-items: center; gap: 6px; max-width: 260px; height: 26px; padding: 0 10px; border-radius: calc(8px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text-muted); font: 600 12.5px/1 var(--font-ui); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.sbar { margin: 12px 0 0 20px; }
	.actions { display: flex; flex-wrap: wrap; gap: 8px; }
	.text :global(.notice) { margin: 8px 0 0 20px; }
	@media (max-width: 600px) { .status { padding: 18px; } .actions { width: 100%; } .actions > :global(*) { flex: 1; justify-content: center; } }
</style>
