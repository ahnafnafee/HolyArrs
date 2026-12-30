<!-- Radio group shown as a pill with a sliding thumb. -->
<script lang="ts" generics="T extends string">
	import { untrack } from 'svelte';
	import Icon, { type IconName } from './Icon.svelte';

	let {
		options,
		value = $bindable(),
		label,
		size = 'md',
		testid,
		wrap = false,
		fit = false,
		announce,
		onchange
	}: {
		options: { value: T; label: string; icon?: IconName; disabled?: boolean }[];
		value: T;
		label: string;
		size?: 'sm' | 'md';
		testid?: string;
		/** Many names: each segment is as wide as its name and the bar wraps onto more rows instead of cutting one off. */
		wrap?: boolean;
		/** Size each segment to its label instead of equal-width columns, sharing leftover width evenly when stretched. */
		fit?: boolean;
		announce?: (label: string) => string;
		onchange?: (v: T) => void;
	} = $props();

	let said = $state('');
	let root = $state<HTMLDivElement>();
	let buttons: HTMLButtonElement[] = $state([]);
	let thumbRect = $state<{ x: number; y: number; w: number; h: number } | null>(null);
	let thumbReady = $state(false);

	// -1 means the value matches no option; the thumb hides then.
	const found = $derived(options.findIndex((o) => o.value === value));
	const index = $derived(Math.max(0, found));

	const thumbStyle = $derived(
		thumbRect
			? `inset:0 auto auto 0;width:${thumbRect.w}px;height:${thumbRect.h}px;transform:translate3d(${thumbRect.x}px,${thumbRect.y}px,0)`
			: undefined
	);

	function measure() {
		if (wrap || found < 0 || !root) {
			if (untrack(() => thumbRect) !== null) thumbRect = null;
			return;
		}
		const btn = buttons[index];
		if (!btn) return;
		const rr = root.getBoundingClientRect();
		const br = btn.getBoundingClientRect();
		if (!br.width || !br.height) return;
		const sx = root.offsetWidth ? rr.width / root.offsetWidth : 1;
		const sy = root.offsetHeight ? rr.height / root.offsetHeight : 1;
		const x = Math.round(((br.left - rr.left) / sx - root.clientLeft + root.scrollLeft) * 2) / 2;
		const y = Math.round(((br.top - rr.top) / sy - root.clientTop + root.scrollTop) * 2) / 2;
		const w = Math.round((br.width / sx) * 2) / 2;
		const h = Math.round((br.height / sy) * 2) / 2;
		const prev = untrack(() => thumbRect);
		if (prev && prev.x === x && prev.y === y && prev.w === w && prev.h === h) return;
		thumbRect = { x, y, w, h };
	}

	$effect(() => {
		void index;
		void found;
		void wrap;
		void fit;
		void options;
		void buttons.length;
		measure();
		if (untrack(() => thumbRect && !thumbReady) && typeof requestAnimationFrame !== 'undefined') {
			const id = requestAnimationFrame(() => {
				thumbReady = true;
			});
			return () => cancelAnimationFrame(id);
		}
	});

	$effect(() => {
		if (!root || wrap || typeof ResizeObserver === 'undefined') return;
		const ro = new ResizeObserver(() => measure());
		ro.observe(root);
		for (const btn of buttons) if (btn) ro.observe(btn);
		const fonts = typeof document !== 'undefined' ? document.fonts : undefined;
		fonts?.ready.then(() => measure());
		return () => ro.disconnect();
	});

	function pick(v: T) {
		if (v === value || options.find((o) => o.value === v)?.disabled) return;
		value = v;
		onchange?.(v);
		if (announce) said = announce(options.find((o) => o.value === v)?.label ?? '');
	}
	// Arrow keys wrap around; Home and End jump to the ends. Segments that cannot be picked are stepped over.
	function key(e: KeyboardEvent, i: number) {
		const n = options.length;
		const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' || e.key === 'Home' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' || e.key === 'End' ? -1 : 0;
		if (!step) return;
		e.preventDefault();
		let to = e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : (i + step + n) % n;
		for (let tries = 0; options[to].disabled && tries < n; tries++) to = (to + step + n) % n;
		if (options[to].disabled) return;
		pick(options[to].value);
		buttons[to]?.focus();
	}
</script>

<div bind:this={root} class="ui-seg {size}" class:wrap class:fit class:measured={!!thumbRect} class:ready={thumbReady} class:none={found < 0} role="radiogroup" aria-label={label} data-testid={testid} style="--n: {options.length}; --i: {index}">
	<span class="thumb" aria-hidden="true" style={thumbStyle}></span>
	{#each options as o, i (o.value)}
		<button bind:this={buttons[i]} type="button" role="radio" aria-checked={o.value === value} aria-disabled={o.disabled || undefined} tabindex={o.value === value || (found < 0 && i === 0) ? 0 : -1} onclick={() => pick(o.value)} onkeydown={(e) => key(e, i)}>
			{#if o.icon}<Icon name={o.icon} size={16} />{/if}<span data-label={o.label}>{o.label}</span>
		</button>
	{/each}
</div>
{#if announce}<span class="sr-only" aria-live="polite">{said}</span>{/if}

<style>
	.ui-seg { --seg-pad: 3px; position: relative; flex: none; display: inline-grid; grid-auto-flow: column; grid-auto-columns: 1fr; padding: var(--seg-pad); border-radius: var(--r-btn); background: var(--surface-2); isolation: isolate; max-width: 100%; }
	.thumb { position: absolute; z-index: -1; top: var(--seg-pad); bottom: var(--seg-pad); inset-inline-start: var(--seg-pad); width: calc((100% - var(--seg-pad) * 2) / var(--n)); border-radius: max(0px, calc(var(--r-btn) - var(--seg-pad))); background: var(--seg-thumb); box-shadow: 0 1px 2px rgb(0 0 0 / 12%), 0 0 0 .5px rgb(0 0 0 / 4%); transform: translateX(calc(100% * var(--i) * var(--dir, 1))); transition: transform var(--dur) var(--ease-spring); }
	.measured:not(.ready) .thumb { transition: none; }
	.measured.ready .thumb { transition: transform var(--dur) var(--ease-spring), width var(--dur) var(--ease-spring), height var(--dur) var(--ease-spring); }
	button { display: inline-flex; align-items: center; justify-content: center; gap: 6px; min-height: 30px; padding: 4px 14px; border-radius: max(0px, calc(var(--r-btn) - var(--seg-pad))); color: var(--text-muted); font: var(--t-subhead); font-size: 14px; line-height: 1.2; text-align: center; white-space: normal; transition: color var(--dur-fast) var(--ease-out); }
	.sm button { min-height: 28px; padding: 3px 12px; font-size: 13px; }
	/* Each segment is as wide as its words; when space runs out the words wrap to a second line, never cut off with dots. */
	button { min-width: min-content; }
	.none .thumb { opacity: 0; }
	/* Reserve bold width on every label so picking never shifts sibling columns or resizes the bar. */
	button span { display: inline-flex; flex-direction: column; align-items: center; overflow-wrap: normal; }
	button span::after { content: attr(data-label); height: 0; line-height: 0; overflow: hidden; visibility: hidden; font-weight: 600; }
	/* Fixed bar: a name stays on one line, so CJK names never break per character; the wrap bar handles long sets. */
	.ui-seg:not(.wrap) button span { white-space: nowrap; }
	.fit { display: inline-flex; }
	.fit button { flex: 1 0 auto; }
	@media (max-width: 420px) { button { padding: 4px 10px; font-size: 13px; } .sm button { padding: 3px 10px; font-size: 13px; } }
	/* Wrapping bar: no sliding thumb, the picked segment carries the fill itself. */
	.wrap { display: flex; flex-wrap: wrap; gap: 4px 0; }
	.wrap .thumb { display: none; }
	.wrap button { flex: 1 0 auto; max-width: 100%; }
	.wrap button[aria-checked='true'] { background: var(--seg-thumb); box-shadow: 0 1px 2px rgb(0 0 0 / 12%), 0 0 0 .5px rgb(0 0 0 / 4%); }
	button[aria-disabled='true'] { opacity: 0.45; cursor: default; }
	button[aria-checked='true'] { color: var(--text); font-weight: 600; }
	/* Unpicked segments lighten under the mouse, like the other tab bars. */
	@media (hover: hover) { button:not([aria-checked='true'], [aria-disabled='true']):hover { color: var(--text); } }
	button:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	/* A fit bar may scroll sideways, which cuts off anything outside it: its ring is drawn inside the segment. */
	.fit button:focus-visible { box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	/* Only the picked segment takes focus in a wrapping bar: it shows the ring over its own fill. */
	.wrap button[aria-checked='true']:focus-visible { box-shadow: var(--focus-ring), 0 1px 2px rgb(0 0 0 / 12%); }
	@media (pointer: coarse) { button { min-height: 38px; } .sm button { min-height: 34px; } :is(.wrap, .fit) button { min-width: 44px; } }
	/* Larger invisible hit area for touch. */
	@media (max-width: 767px) and (pointer: coarse) {
		button { position: relative; }
		button::after { content: ''; position: absolute; inset-inline: 0; top: 50%; height: var(--seg-hit, 44px); transform: translateY(-50%); }
	}
</style>
