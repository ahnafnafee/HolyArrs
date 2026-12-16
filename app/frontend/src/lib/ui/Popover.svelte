<script lang="ts">
	// Button that opens a floating panel placed to stay inside the viewport.
	import type { Snippet } from 'svelte';
	import Icon, { type IconName } from './Icon.svelte';
	import { popIn, popOut } from '../core/transitions.ts';
	import { press } from '../core/motion.ts';
	import { placePanel, placeSide } from './popover-place.ts';

	let {
		label,
		icon,
		text,
		trigger,
		variant = 'icon',
		align = 'start',
		placement = 'below',
		open = $bindable(false),
		haspopup = 'dialog',
		panelRole = 'dialog',
		width = 240,
		children,
		onopen,
		ontriggerkey,
		tabindex,
		portal = false,
		panelClass = '',
		beside
	}: {
		label: string;
		icon?: IconName;
		text?: string;
		trigger?: Snippet;
		variant?: 'icon' | 'button' | 'row';
		align?: 'start' | 'end';
		placement?: 'below' | 'above';
		open?: boolean;
		haspopup?: 'dialog' | 'menu' | 'listbox';
		panelRole?: 'dialog' | 'menu' | 'none';
		width?: number;
		children: Snippet<[() => void]>;
		onopen?: (panel: HTMLElement) => void;
		ontriggerkey?: (e: KeyboardEvent) => void;
		tabindex?: number;
		/** Moves the panel to the page's top level so a clipping or blurred parent cannot cut it off. */
		portal?: boolean;
		panelClass?: string;
		/** Opens beside this element (a menu row) instead of under the button, top aligned to it. */
		beside?: () => HTMLElement | null | undefined;
	} = $props();

	const id = $props.id();

	let root = $state<HTMLElement>();
	let button = $state<HTMLButtonElement>();
	let panel = $state<HTMLElement>();
	let pos = $state('');
	let flip = $state(false);
	let originX = $state<'left' | 'right'>('left');

	const origin = $derived(`${(placement === 'below') !== flip ? 'top' : 'bottom'} ${originX}`);
	const inside = (n: Node | null) => !!n && (!!root?.contains(n) || !!panel?.contains(n));

	// Outside click and Escape close it; focus moves into the panel on the next tick.
	$effect(() => {
		if (!open) return;
		const outside = (e: PointerEvent) => {
			if (!inside(e.target as Node)) close(false);
		};
		const esc = (e: KeyboardEvent) => {
			if (e.key === 'Escape') {
				e.preventDefault();
				e.stopPropagation();
				close();
			}
		};
		document.addEventListener('pointerdown', outside, true);
		document.addEventListener('keydown', esc, true);
		queueMicrotask(() => {
			if (!panel) return;
			if (onopen) onopen(panel);
			else if (panelRole === 'dialog') panel.querySelector<HTMLElement>('button:not([disabled]),a[href],input,[tabindex="0"]')?.focus({ preventScroll: true });
		});
		return () => {
			document.removeEventListener('pointerdown', outside, true);
			document.removeEventListener('keydown', esc, true);
		};
	});

	// Capture scroll so scrolling any parent keeps the panel next to its button.
	$effect(() => {
		if (!open || !panel) return;
		place();
		const again = () => place();
		window.addEventListener('scroll', again, true);
		window.addEventListener('resize', again);
		return () => {
			window.removeEventListener('scroll', again, true);
			window.removeEventListener('resize', again);
		};
	});

	export function close(returnFocus = true) {
		if (!open) return;
		open = false;
		if (returnFocus) button?.focus({ preventScroll: true });
	}
	function toggle() {
		open = !open;
	}
	function leave(e: FocusEvent) {
		const to = e.relatedTarget as Node | null;
		if (to && !inside(to)) close(false);
	}

	function toBody(node: HTMLElement) {
		if (!portal) return { destroy: () => {} };
		// Inside an open modal the page root sits under the dialog's top layer: lift the panel into the top layer too.
		// It stays inside the dialog in the DOM: anything outside an open modal is inert and cannot be clicked.
		const modal = node.parentElement?.closest('dialog[open]');
		(modal ?? document.body).appendChild(node);
		if (modal && 'showPopover' in node) { node.setAttribute('popover', 'manual'); node.showPopover(); }
		return { destroy: () => node.remove() };
	}

	// Flips to the roomier side, keeps 8px from the edges, follows the reading direction and offsets for a positioned parent.
	function place() {
		if (!button || !panel) return;
		const b = button.getBoundingClientRect();
		const vh = window.innerHeight;
		panel.style.maxHeight = '';
		const rtl = getComputedStyle(button).direction === 'rtl';
		const row = beside?.();
		if (row) {
			const sp = placeSide(row.getBoundingClientRect(), width, panel.offsetHeight, { width: document.documentElement.clientWidth, height: vh }, rtl);
			const so = panel.offsetParent && panel.offsetParent !== document.body && panel.offsetParent !== document.documentElement ? panel.offsetParent.getBoundingClientRect() : { left: 0, top: 0 };
			flip = false;
			originX = sp.originX;
			pos = `left: ${sp.left - so.left}px; top: ${sp.top - so.top}px;` + (sp.maxHeight === undefined ? '' : ` max-height: ${sp.maxHeight}px;`);
			return;
		}
		const p = placePanel(b, width, panel.offsetHeight, { width: document.documentElement.clientWidth, height: vh }, { align, placement, rtl });
		flip = p.up !== (placement === 'above');
		originX = p.originX;
		const op = panel.offsetParent;
		const o = op && op !== document.body && op !== document.documentElement ? op.getBoundingClientRect() : { left: 0, top: 0, bottom: vh };
		const cap = p.maxHeight === undefined ? '' : ` max-height: ${p.maxHeight}px;`;
		pos = (p.up ? `left: ${p.left - o.left}px; bottom: ${o.bottom - b.top + 6}px;` : `left: ${p.left - o.left}px; top: ${b.bottom - o.top + 6}px;`) + cap;
	}
</script>

<div class="ui-pop" bind:this={root} onfocusout={leave}>
	<button
		bind:this={button}
		class="trigger {variant}"
		type="button"
		{tabindex}
		aria-label={variant === 'icon' || trigger ? label : undefined}
		title={variant === 'icon' && !trigger ? label : undefined}
		aria-haspopup={haspopup}
		aria-expanded={open}
		aria-controls={id}
		onclick={toggle}
		onkeydown={ontriggerkey}
		use:press={variant === 'icon' ? 'round' : 'button'}
	>
		{#if trigger}{@render trigger()}{:else}
			{#if icon}<Icon name={icon} size={variant === 'icon' ? 19 : 17} />{/if}
			{#if variant !== 'icon'}<span>{text ?? label}</span><Icon name="chevronDown" size={14} />{/if}
		{/if}
	</button>
	{#if open}
		<div
			bind:this={panel}
			{id}
			use:toBody
			onfocusout={portal ? leave : undefined}
			class="panel {panelClass}"
			tabindex="-1"
			role={panelRole === 'none' ? undefined : panelRole}
			aria-label={label}
			style="width: {width}px; {pos} transform-origin: {origin}"
			in:popIn
			out:popOut
		>
			{@render children(() => close())}
		</div>
	{/if}
</div>

<style>
	.ui-pop { position: relative; display: inline-flex; }
	.trigger { display: inline-flex; align-items: center; gap: 6px; color: var(--text); }
	.trigger:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.icon { width: 36px; height: 36px; justify-content: center; border-radius: 50%; color: var(--text-muted); }
	.icon:hover, .icon[aria-expanded='true'] { background: var(--surface-3); color: var(--text); }
	.button { flex: none; white-space: nowrap; min-height: 36px; padding: 0 12px 0 14px; border-radius: var(--r-btn); background: var(--surface-2); font: var(--t-headline); font-size: 15px; }
	.button:hover { background: var(--surface-3); }
	.row { width: 100%; min-height: 44px; padding: 6px 8px; border-radius: var(--r-btn); text-align: start; }
	.row:hover, .row[aria-expanded='true'] { background: var(--surface-3); }
	/* Fixed so scroll containers cannot clip it. */
	.panel {
		position: fixed; z-index: 70; max-width: calc(100vw - 24px); max-height: min(70dvh, 480px); overflow: auto; overscroll-behavior: contain;
		--menu-r: calc(10px * var(--radius-scale, 1));
		padding: 4px; border-radius: var(--menu-r); color: var(--text); border: 1px solid var(--line);
		/* Solid even when a theme's surfaces are see-through: the surface sits on the page colour. */
		background: linear-gradient(var(--surface-1), var(--surface-1)), var(--bg, Canvas);
		box-shadow: 0 8px 24px -8px rgb(0 0 0 / .35), 0 2px 6px -2px rgb(0 0 0 / .2);
	}
	.panel:focus { outline: none; }
	/* The popover attribute is added at run time, so the selector is global. */
	.panel:global([popover]) { margin: 0; inset: auto; }
	:global(html[data-tint]) .panel { background: color-mix(in srgb, var(--tint-bg, #1d1d22) 86%, #fff); color: #fff; }
	@media (pointer: coarse) { .icon { width: 44px; height: 44px; } .button { min-height: 44px; } }
</style>
