<script lang="ts">
	import { changed } from './sheet-form.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Chip list with a text box that turns typed words into tags, and a list of tags already in use under it.
	import { onMount, tick } from 'svelte';
	import Chip from './Chip.svelte';
	import { addTags, suggestTags, tagsInUse } from './tags.ts';
	import { popIn, popOut } from '../core/transitions.ts';
	import { placePanel } from './popover-place.ts';

	let {
		id,
		value = $bindable([]),
		disabled = false,
		describedby,
		testid = 'tags'
	}: { id: string; value?: string[]; disabled?: boolean; describedby?: string; testid?: string } = $props();

	let text = $state('');
	let known = $state<string[]>([]);
	// The list opens on a click, on typing or on Arrow Down, never on Tab alone; active is the option Arrow keys are on (-1: none, so Enter keeps the typed words).
	let open = $state(false);
	let active = $state(-1);
	let input = $state<HTMLInputElement>();
	let panel = $state<HTMLElement>();
	let pos = $state('');

	const offered = $derived(suggestTags(known, value, text));
	const shown = $derived(open && !disabled && offered.length > 0);
	const listId = $derived(`${id}-known`);

	onMount(() => {
		void tagsInUse().then((ts) => (known = ts.map((t) => t.label)));
	});

	// Blur and comma also commit so a half typed tag is never lost.
	function commit() {
		if (!text.trim()) return;
		value = addTags(value, text);
		text = '';
	}
	// A tag added or taken off with a press counts as a change, like typing one.
	const said = () => changed(input?.parentElement);
	function pick(tag: string) {
		value = addTags(value, tag);
		said();
		text = '';
		close();
	}
	function close() {
		open = false;
		active = -1;
	}
	// isComposing guard stops Enter from committing mid IME input.
	function key(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			const n = offered.length;
			if (!n) return;
			const down = e.key === 'ArrowDown';
			if (!shown) {
				open = true;
				active = down ? 0 : n - 1;
			} else active = active < 0 ? (down ? 0 : n - 1) : (active + (down ? 1 : -1) + n) % n;
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (shown && offered[active]) pick(offered[active]);
			else {
				commit();
				close();
			}
		} else if (e.key === ',') {
			e.preventDefault();
			commit();
		} else if (e.key === 'Escape' && shown) {
			// Only the list closes; a sheet around the box stays open.
			e.preventDefault();
			e.stopPropagation();
			close();
		} else if (e.key === 'Backspace' && !text && value.length) {
			value = value.slice(0, -1);
			said();
		}
	}

	// Fixed, like Popover's panel, so a scrolling sheet or card cannot clip it; it follows the box when a parent scrolls.
	function place() {
		if (!input || !panel) return;
		const b = input.getBoundingClientRect();
		const vh = window.innerHeight;
		panel.style.maxHeight = '';
		const rtl = getComputedStyle(input).direction === 'rtl';
		const p = placePanel(b, b.width, panel.offsetHeight, { width: document.documentElement.clientWidth, height: vh }, { rtl });
		const op = panel.offsetParent;
		const o = op && op !== document.body && op !== document.documentElement ? op.getBoundingClientRect() : { left: 0, top: 0, bottom: vh };
		const cap = p.maxHeight === undefined ? '' : ` max-height: ${p.maxHeight}px;`;
		pos = `width: ${b.width}px; left: ${p.left - o.left}px; ` + (p.up ? `bottom: ${o.bottom - b.top + 6}px;` : `top: ${b.bottom - o.top + 6}px;`) + cap;
	}
	$effect(() => {
		if (!shown || !panel) return;
		void offered.length;
		place();
		window.addEventListener('scroll', place, true);
		window.addEventListener('resize', place);
		return () => {
			window.removeEventListener('scroll', place, true);
			window.removeEventListener('resize', place);
		};
	});
	// Keep the option the Arrow keys are on in view.
	$effect(() => {
		if (active < 0 || !panel) return;
		void tick().then(() => panel?.querySelector(`#${CSS.escape(`${listId}-${active}`)}`)?.scrollIntoView({ block: 'nearest' }));
	});
</script>

<div class="ti" data-testid={testid}>
	{#if value.length}
		<div class="chips" role="group" aria-label={t('ui.tagInput.tags')}>
			{#each value as t (t)}<Chip label={t} onremove={disabled ? undefined : () => ((value = value.filter((x) => x !== t)), said())} />{/each}
		</div>
	{/if}
	<input
		{id}
		bind:this={input}
		class="input"
		type="text"
		role="combobox"
		aria-expanded={shown}
		aria-controls={shown ? listId : undefined}
		aria-autocomplete="list"
		aria-activedescendant={shown && active >= 0 ? `${listId}-${active}` : undefined}
		bind:value={text}
		onkeydown={key}
		oninput={() => {
			// A comma ends the tag like Enter does, and the list closes so it does not cover what comes next.
			if (text.includes(',')) {
				commit();
				close();
				return;
			}
			open = true;
			active = -1;
		}}
		onclick={() => (open = true)}
		onblur={() => {
			commit();
			close();
		}}
		{disabled}
		autocomplete="off"
		spellcheck="false"
		maxlength="60"
		placeholder={value.length ? t('ui.tagInput.addAnother') : t('ui.tagInput.typeATag')}
		aria-describedby={describedby}
		data-testid="{testid}-input"
	/>
	{#if shown}
		<!-- A press on an option keeps focus in the box, so blur does not commit the half typed words first. -->
		<div bind:this={panel} id={listId} class="list" role="listbox" aria-label={t('ui.tagInput.tags')} style={pos} in:popIn out:popOut data-testid="{testid}-suggestions">
			{#each offered as tag, i (tag)}
				<div id="{listId}-{i}" class="opt" class:on={i === active} role="option" aria-selected={i === active} tabindex="-1" onpointerdown={(e) => e.preventDefault()} onclick={() => pick(tag)} onkeydown={(e) => e.key === 'Enter' && pick(tag)}>{tag}</div>
			{/each}
		</div>
	{/if}
</div>

<style>
	.ti { display: grid; gap: 8px; }
	.chips { display: flex; flex-wrap: wrap; gap: 6px; }
	/* The same panel as Popover and Menu. */
	.list {
		position: fixed; z-index: 70; max-width: calc(100vw - 24px); max-height: min(40dvh, 264px); overflow: auto; overscroll-behavior: contain;
		padding: 6px; border-radius: calc(14px * var(--radius-scale, 1)); background: var(--surface-1); color: var(--text);
		box-shadow: var(--shadow-lift), 0 0 0 1px light-dark(var(--line), transparent);
	}
	:global(html[data-tint]) .list { background: color-mix(in srgb, var(--tint-bg, #1d1d22) 86%, #fff); color: #fff; }
	.opt { display: flex; align-items: center; min-height: 36px; padding-inline: 10px; border-radius: calc(8px * var(--radius-scale, 1)); font: var(--t-callout); font-size: 15px; cursor: pointer; overflow-wrap: anywhere; }
	.opt:hover { background: var(--surface-3); }
	.opt.on { background: var(--surface-3); box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text) 35%, transparent); }
	@media (pointer: coarse) { .opt { min-height: 44px; } }
</style>
