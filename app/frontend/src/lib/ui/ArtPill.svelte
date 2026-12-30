<script lang="ts" module>
	export type ArtTone = 'plain' | 'ok' | 'info' | 'wait' | 'fail';
</script>

<script lang="ts">
	// A small frosted pill for text, an icon or a progress ring over artwork.
	import Icon, { type IconName } from './Icon.svelte';

	let {
		text,
		icon,
		tone = 'plain',
		percent,
		label,
		compact = false,
		testid
	}: {
		text: string;
		icon?: IconName;
		tone?: ArtTone;
		percent?: number;
		label?: string;
		compact?: boolean;
		testid?: string;
	} = $props();
	// Keep the ring inside 0 to 100.
	const pct = $derived(percent === undefined ? undefined : Math.max(0, Math.min(100, percent)));
	// Ring length for radius 7, used to draw the filled arc.
	const C = 2 * Math.PI * 7;
</script>

<span class="ui-art-pill {tone}" class:compact class:glyph={!!icon || pct !== undefined} role={label ? 'img' : undefined} aria-label={label} title={label} data-testid={testid}>
	{#if pct !== undefined}
		<svg class="g ring" viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
			<circle cx="12" cy="12" r="7" fill="none" stroke="currentColor" stroke-opacity="0.28" stroke-width="2.4" />
			<circle cx="12" cy="12" r="7" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-dasharray="{(pct / 100) * C} {C}" transform="rotate(-90 12 12)" />
		</svg>
	{:else if icon}
		<span class="g"><Icon name={icon} size={16} stroke={2} /></span>
	{/if}
	<span class="w" aria-hidden={label ? 'true' : undefined}>{text}</span>
</span>

<style>
	/* Frosted so it stays readable over any artwork. */
	.ui-art-pill {
		--tint: var(--on-art);
		display: inline-flex;
		align-items: center;
		gap: 5px;
		max-width: 100%;
		color: var(--on-art);
		white-space: nowrap;
		background: var(--on-art-scrim-mid);
		box-shadow: inset 0 0 0 1px var(--on-art-ring), inset 0 0.5px 0 var(--on-art-fill), 0 1px 3px var(--on-art-scrim-none);
		-webkit-backdrop-filter: blur(14px) saturate(160%);
		backdrop-filter: blur(14px) saturate(160%);
		height: var(--pill-h);
		padding: var(--pill-pad);
		border-radius: var(--pill-r);
		font: var(--pill-font);
		font-variant-numeric: tabular-nums;
	}
	.glyph { padding-left: 7px; }
	.g { display: grid; place-items: center; width: 16px; height: 16px; flex: none; color: var(--tint); }
	.w { line-height: var(--pill-h); overflow: hidden; text-overflow: ellipsis; }
	.ok { --tint: var(--ok-on-art); }
	.info { --tint: var(--info-on-art); }
	.wait { --tint: var(--wait-on-art); }
	.fail { --tint: var(--fail-on-art); }
	/* Compact keeps only the glyph in a round chip. */
	.compact.glyph { width: 28px; height: 28px; padding: 0; justify-content: center; }
	.compact.glyph .w { display: none; }
</style>
