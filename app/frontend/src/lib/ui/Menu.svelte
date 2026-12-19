<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	export type MenuItem =
		| { kind?: 'item'; label: string; icon?: IconName; href?: string; onselect?: () => void; destructive?: boolean; disabled?: boolean; checked?: boolean; hint?: string; sub?: string; /** A switch at the row's end that flips on select; the menu stays open so the move shows. */ switch?: boolean; testid?: string }
		| { kind: 'separator' }
		| { kind: 'heading'; label: string };
</script>

<script lang="ts">
	// Dropdown menu with keyboard navigation, built on Popover.
	import Icon from './Icon.svelte';
	import Popover from './Popover.svelte';
	import type { Snippet } from 'svelte';

	let {
		label,
		items,
		icon,
		text,
		trigger,
		variant = 'icon',
		align = 'end',
		placement = 'below',
		width = 220,
		open = $bindable(false),
		tabindex,
		portal = true,
		panelClass = '',
		head
	}: {
		label: string;
		items: MenuItem[];
		icon?: IconName;
		text?: string;
		trigger?: Snippet;
		variant?: 'icon' | 'button' | 'row';
		align?: 'start' | 'end';
		placement?: 'below' | 'above';
		width?: number;
		open?: boolean;
		tabindex?: number;
		/** Moves the menu to the page's top level so a clipping or blurred parent cannot cut it off. */
		portal?: boolean;
		/** Extra class on the panel, for a surface that needs a denser menu. */
		panelClass?: string;
		/** Facts shown above the entries, such as who asked and how the last search went. */
		head?: Snippet;
	} = $props();

	// Set when the menu opens with ArrowUp so focus lands on the last entry.
	let startAtEnd = false;
	let pop = $state<ReturnType<typeof Popover>>();

	// Focus the checked entry if there is one, so a radio menu opens on the current value.
	function focusFirst(panel: HTMLElement) {
		const list = entries(panel);
		const first = startAtEnd ? list[list.length - 1] : (list.find((e) => e.getAttribute('aria-checked') === 'true') ?? list[0]);
		startAtEnd = false;
		first?.focus({ preventScroll: true });
	}
	function triggerKey(e: KeyboardEvent) {
		if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
		e.preventDefault();
		const panel = document.getElementById((e.currentTarget as HTMLElement).getAttribute('aria-controls') ?? '');
		if (open && panel) {
			const list = entries(panel);
			(e.key === 'ArrowUp' ? list[list.length - 1] : list[0])?.focus({ preventScroll: true });
			return;
		}
		startAtEnd = e.key === 'ArrowUp';
		open = true;
	}
	// Arrow keys wrap around; Tab closes the menu.
	function nav(e: KeyboardEvent) {
		const panel = e.currentTarget as HTMLElement;
		const list = entries(panel);
		const i = list.indexOf(document.activeElement as HTMLElement);
		let to = -1;
		if (e.key === 'ArrowDown') to = (i + 1) % list.length;
		else if (e.key === 'ArrowUp') to = (i - 1 + list.length) % list.length;
		else if (e.key === 'Home') to = 0;
		else if (e.key === 'End') to = list.length - 1;
		// Focus goes back to the menu button first, so Tab moves on from there and not from the top of the page.
		else if (e.key === 'Tab') pop?.close();
		if (to >= 0) {
			e.preventDefault();
			list[to]?.focus({ preventScroll: true });
		}
	}
	function pick(item: Extract<MenuItem, { label: string; kind?: 'item' }>, close: () => void) {
		if (item.disabled) return;
		if (item.switch === undefined) close();
		item.onselect?.();
	}

	// Disabled entries are skipped so keys never land on them.
	function entries(panel: HTMLElement) {
		return [...panel.querySelectorAll<HTMLElement>('[role^="menuitem"]:not([aria-disabled="true"])')];
	}
</script>

<Popover bind:this={pop} {label} icon={icon ?? (variant === 'icon' ? 'more' : undefined)} {text} {trigger} {variant} {align} {placement} {width} {tabindex} {portal} {panelClass} bind:open haspopup="menu" panelRole="none" onopen={focusFirst} ontriggerkey={triggerKey}>
	{#snippet children(close)}
		{#if head}<div class="head">{@render head()}</div>{/if}
		<div class="ui-menu" role="menu" aria-label={label} tabindex="-1" onkeydown={nav}>
			{#each items as item, i (i)}
				{#if item.kind === 'separator'}
					<div class="sep" role="separator"></div>
				{:else if item.kind === 'heading'}
					<div class="heading" role="presentation">{item.label}</div>
				{:else if item.href && !item.disabled}
					<a class="item" class:danger={item.destructive} role="menuitem" tabindex="-1" href={item.href} onclick={() => pick(item, close)}>
						<span class="ic">{#if item.icon}<Icon name={item.icon} size={17} />{/if}</span><span class="grow">{item.label}{#if item.sub}<small class="sub">{item.sub}</small>{/if}</span>{#if item.hint}<kbd>{item.hint}</kbd>{/if}
					</a>
				{:else}
					<button
						class="item"
						class:danger={item.destructive}
						type="button"
						role={item.switch !== undefined ? 'menuitemcheckbox' : item.checked === undefined ? 'menuitem' : 'menuitemradio'}
						aria-checked={item.switch !== undefined ? item.switch : item.checked === undefined ? undefined : item.checked}
						data-testid={item.testid}
						aria-disabled={item.disabled || undefined}
						tabindex="-1"
						onclick={() => pick(item, close)}
					>
						<span class="ic">{#if item.checked}<Icon name="check" size={17} />{:else if item.icon}<Icon name={item.icon} size={17} />{/if}</span><span class="grow">{item.label}{#if item.sub}<small class="sub">{item.sub}</small>{/if}</span>{#if item.hint}<kbd>{item.hint}</kbd>{/if}{#if item.switch !== undefined}<span class="sw" class:on={item.switch} aria-hidden="true"><i></i></span>{/if}
					</button>
				{/if}
			{/each}
		</div>
	{/snippet}
</Popover>

<style>
	/* A menu with a facts block: icons, the person's picture and text all sit on one 20px column and one left edge. */
	:global(.panel.meta) .ic { width: 20px; }
	:global(.panel.meta) .ic :global(svg) { width: 20px; height: 20px; }
	:global(.panel.meta) .item { gap: 12px; min-height: 40px; }
	.sw { flex: none; position: relative; width: 40px; height: 24px; margin-inline-start: 4px; border-radius: var(--r-pill); background: var(--surface-3); transition: background var(--dur-fast) var(--ease-out); }
	.sw i { position: absolute; inset-block-start: 3px; inset-inline-start: 3px; width: 18px; height: 18px; border-radius: 50%; background: #fff; transition: inset-inline-start var(--dur-fast) var(--ease-out); box-shadow: 0 1px 2px rgb(0 0 0 / .3); }
	.sw.on { background: var(--ok, #3ccf7a); }
	.sw.on i { inset-inline-start: 19px; }
	.ui-menu { display: flex; flex-direction: column; outline: none; }
	/* One inset (the panel's 4px padding) for rows, headings and dividers, so text, highlight and lines share one edge. */
	.item { display: flex; align-items: center; gap: 8px; width: 100%; min-height: 32px; padding-inline: 8px; border-radius: calc(var(--menu-r) - 4px); color: var(--text); font: 400 13.5px/1.25 var(--font-ui); text-align: start; }
	.item:hover, .item:focus-visible { background: var(--surface-2); outline: none; box-shadow: none; }
	.item:focus-visible { box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	.item[aria-disabled='true'] { opacity: var(--disabled-opacity); cursor: not-allowed; }
	.danger { color: var(--fail-text); }
	.ic { width: 16px; display: grid; place-items: center; color: var(--text-muted); flex: none; }
	.ic :global(svg) { width: 16px; height: 16px; }
	.danger .ic { color: inherit; }
	/* Long labels wrap onto a second line instead of being cut. */
	.grow { flex: 1; min-width: 0; padding-block: 4px; overflow-wrap: break-word; }
	.sep { height: 1px; margin: 4px 0; border-radius: 1px; background: var(--line); }
	/* Lines up with item labels past the 16px icon column (8 + 16 + 8). */
	.heading { padding-block: 8px 2px; padding-inline: 32px 8px; color: var(--text-muted); font: 600 11px/1.3 var(--font-ui); }
	.heading:first-child { padding-top: 4px; }
	kbd { color: var(--text-muted); font: var(--t-footnote); }
	/* Minimum touch target size. */
	@media (pointer: coarse) { .item { min-height: 44px; } }
	/* A second line under an item's name, such as an order's season and episode counts. */
	.sub { display: block; margin-top: 2px; color: var(--text-muted); font: 400 12px/1.3 var(--font-ui); }
</style>
