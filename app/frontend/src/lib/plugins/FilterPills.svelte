<!-- The Indexers filters as one compact track, like the Downloads status pills: each field is a small pill (its name, or the choice when set);
     pressing it opens its choices inline, one field at a time. A long list (languages) keeps All + 4 in the row and the rest in a searchable menu. -->
<script lang="ts">
	import { tick } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';

	type Opt = { id: string; label: string; icon?: IconName; flag?: string; path?: string; sq?: string; n?: number };
	type Field = { id: string; label: string; icon?: IconName; few?: number; options: Opt[] };
	let { fields, picked = $bindable({}), testid }: { fields: Field[]; picked: Record<string, string>; testid: string } = $props();

	let openId = $state('');
	let moreOpen = $state(false);
	let moreTerm = $state('');
	let track = $state<HTMLElement>();
	let lvl0 = $state("0"); // start value; fit() then sets data-lvl directly

	const all = (): Opt => ({ id: 'all', label: t('plugins.tabAll') });
	const nowOf = (f: Field) => picked[f.id] ?? 'all';
	async function choose(f: Field, id: string) {
		const fromMenu = moreOpen;
		picked = { ...picked, [f.id]: id };
		moreOpen = false;
		if (!fromMenu) return;
		// The menu (and the focused button in it) is gone: go to the choice now in the row.
		await tick();
		track?.querySelector<HTMLElement>(`.pw[data-id="${f.id}"] .stab.on`)?.focus();
	}
	// All + at most `few`, the chosen one always among them.
	function front(f: Field) {
		if (!f.few || f.options.length <= f.few + 1) return f.options;
		const top = f.options.slice(0, f.few);
		const cur = f.options.find((o) => o.id === nowOf(f));
		return cur && !top.includes(cur) ? [...top.slice(0, f.few - 1), cur] : top;
	}
	function toggle(id: string) {
		openId = openId === id ? '' : id;
		moreOpen = false;
		moreTerm = '';
	}
	// Always one row. Steps down by measured fit (set as data-lvl straight on the track, so no extra render or flicker):
	// 0 full · 1 closed pills icon only · 2 open choices icon only · 3 tighter padding · 4 open choices scroll inside the track.
	function fit() {
		const el = track, host = el?.parentElement;
		if (!el || !host) return;
		const cs = getComputedStyle(host);
		const avail = host.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
		for (let l = 0; l <= 4; l++) {
			el.dataset.lvl = String(l);
			if (l === 4) break;
			// Full width the open choices will reach once the width animation ends.
			const wrap = el.querySelector<HTMLElement>('.pw.open .subwrap');
			const sub = wrap?.firstElementChild as HTMLElement | null;
			const extra = wrap && sub ? sub.scrollWidth - wrap.getBoundingClientRect().width : 0;
			if (el.scrollWidth + extra + 4 <= avail) break;
		}
	}
	$effect(() => {
		void openId; void picked;
		fit();
	});
	$effect(() => {
		const host = track?.parentElement;
		if (!host) return;
		const ro = new ResizeObserver(() => fit());
		ro.observe(host);
		return () => ro.disconnect();
	});
	function key(e: KeyboardEvent) {
		if (e.key !== 'Escape' || !openId) return;
		e.stopPropagation();
		const id = openId;
		if (moreOpen) moreOpen = false;
		else openId = '';
		track?.querySelector<HTMLElement>(`.pw[data-id="${id}"] .tab`)?.focus();
	}
	function outside(e: PointerEvent) {
		if (openId && track && !track.contains(e.target as Node)) { openId = ''; moreOpen = false; }
	}
</script>

{#snippet pic(o: Opt)}{#if o.icon}<Icon name={o.icon} size={14} />{:else if o.flag}<svg class="flag" viewBox="0 0 30 20" aria-hidden="true">{@html o.flag}</svg>{:else if o.path}<svg class="path" viewBox="0 0 24 24" aria-hidden="true">{@html o.path}</svg>{:else if o.sq}<span class="sq {o.sq}" aria-hidden="true"></span>{/if}{/snippet}

<svelte:window onpointerdown={outside} />
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="fp" data-lvl={lvl0} bind:this={track} role="group" aria-label={t('plugins.filter')} onkeydown={key} ontransitionend={(e) => e.propertyName === 'grid-template-columns' && fit()} data-testid="{testid}-drops">
	{#each fields as f (f.id)}
		{@const now = nowOf(f)}
		{@const cur = f.options.find((o) => o.id === now)}
		{@const open = openId === f.id}
		{@const shown = front(f)}
		{@const rest = f.options.filter((o) => !shown.includes(o))}
		<div class="pw" class:open class:set={!!cur} class:hp={!!(cur ? cur.icon || cur.flag || cur.path || cur.sq : f.icon)} data-id={f.id}>
			<button type="button" class="tab" aria-expanded={open} aria-label="{f.label}: {cur?.label ?? t('plugins.tabAll')}" title={cur ? `${f.label}: ${cur.label}` : f.label} onclick={() => toggle(f.id)} data-testid="{testid}-pill" data-key={f.id}>
				{#if cur}{@render pic(cur)}<span class="lb">{cur.label}</span>{:else}{#if f.icon}<Icon name={f.icon} size={14} />{/if}<span class="lb">{f.label}</span>{/if}
			</button>
			<div class="subwrap" inert={!open}>
				<div class="subin">
					{#each [all(), ...shown] as o (o.id)}
						<button type="button" class="stab" class:on={now === o.id} class:ic={o.icon || o.flag || o.path || o.sq} aria-pressed={now === o.id} title={o.label} onclick={() => choose(f, o.id)}>{@render pic(o)}<span class="sl">{o.label}</span></button>
					{/each}
					{#if rest.length}
						<button type="button" class="stab more" aria-expanded={moreOpen} aria-haspopup="true" onclick={() => { moreOpen = !moreOpen; moreTerm = ''; }} data-testid="{testid}-more">{t('plugins.languageMore', { n: rest.length })}</button>
					{/if}
				</div>
			</div>
			{#if open && moreOpen && rest.length}
				{@const q = moreTerm.trim().toLowerCase()}
				<div class="pop" data-testid="{testid}-more-menu">
					<!-- svelte-ignore a11y_autofocus -->
					<input type="search" bind:value={moreTerm} placeholder={t('plugins.searchLanguages')} aria-label={t('plugins.searchLanguages')} autofocus />
					<div class="plist">
						{#each rest.filter((o) => !q || o.label.toLowerCase().includes(q) || o.id.includes(q)) as o (o.id)}
							<button type="button" class:on={now === o.id} aria-pressed={now === o.id} onclick={() => choose(f, o.id)}>{@render pic(o)}<span class="pl">{o.label}</span>{#if o.n != null}<b>{o.n}</b>{/if}</button>
						{:else}
							<p class="none">{t('discover.catalog.nothingMatches')}</p>
						{/each}
					</div>
				</div>
			{/if}
		</div>
	{/each}
</div>

<style>
	.fp { grid-column: 1 / -1; justify-self: start; display: flex; flex-wrap: nowrap; align-items: center; gap: 2px; width: max-content; max-width: 100%; height: 36px; padding: 2px; border-radius: var(--r-btn); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); box-sizing: border-box; }
	.pw { position: relative; display: inline-flex; flex: none; align-items: center; min-width: 0; max-width: 100%; border-radius: calc(var(--r-btn) - 2px); }
	.pw.open { background: var(--surface-3, var(--surface-2)); }
	.tab { display: inline-flex; align-items: center; flex: none; gap: 6px; height: 32px; padding: 0 11px; border: 0; border-radius: calc(var(--r-btn) - 2px); background: none; color: color-mix(in srgb, var(--text) 76%, var(--bg)); font: var(--t-footnote); white-space: nowrap; cursor: pointer; }
	.tab:hover, .pw.open .tab { color: var(--text); }
	.pw.set .tab { color: var(--accent-text, var(--text)); font-weight: 600; }
	.tab:focus-visible, .stab:focus-visible, .pop button:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.subwrap { display: grid; grid-template-columns: 0fr; opacity: 0; min-width: 0; transition: grid-template-columns 200ms var(--ease-out), opacity 200ms var(--ease-out); }
	.pw.open .subwrap { grid-template-columns: 1fr; opacity: 1; }
	.subin { display: flex; align-items: center; gap: 2px; min-width: 0; overflow: hidden; white-space: nowrap; }
	.pw.open .subin { padding: 0 2px 0 4px; border-left: 1px solid var(--line-strong); }
	.stab { display: inline-flex; align-items: center; flex: none; gap: 5px; height: 28px; padding: 0 9px; border: 0; border-radius: calc(var(--r-btn) - 4px); background: none; color: color-mix(in srgb, var(--text) 80%, var(--bg)); font: var(--t-footnote); white-space: nowrap; cursor: pointer; }
	.stab:hover { color: var(--text); }
	.stab.on { background: color-mix(in srgb, var(--text) 10%, transparent); color: var(--text); }
	.stab.more { color: var(--text-muted); }
	.fp:not([data-lvl="0"]) .pw.hp:not(.open) .lb { display: none; }
	.fp:not([data-lvl="0"]) .pw.hp:not(.open) .tab { padding: 0 9px; }
	.fp[data-lvl="2"] .stab.ic .sl, .fp[data-lvl="3"] .stab.ic .sl, .fp[data-lvl="4"] .stab.ic .sl { display: none; }
	.fp[data-lvl="2"] .stab.ic { padding: 0 7px; }
	.fp[data-lvl="3"] .tab, .fp[data-lvl="4"] .tab { padding: 0 8px; gap: 4px; }
	.fp[data-lvl="3"] .pw.hp:not(.open) .tab, .fp[data-lvl="4"] .pw.hp:not(.open) .tab { padding: 0 7px; }
	.fp[data-lvl="3"] .stab, .fp[data-lvl="4"] .stab { padding: 0 6px; }
	.fp[data-lvl="4"] .pw.open { flex: 0 1 auto; }
	.fp[data-lvl="4"] .pw.open .subin { overflow-x: auto; scrollbar-width: none; overscroll-behavior-x: contain; -webkit-mask-image: linear-gradient(to right, #000 calc(100% - 18px), transparent); mask-image: linear-gradient(to right, #000 calc(100% - 18px), transparent); }
	.fp[data-lvl="4"] .pw.open .subin::-webkit-scrollbar { display: none; }
	.flag { flex: none; width: 18px; height: 12px; border-radius: 2px; }
	.path { flex: none; width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
	.sq { flex: none; width: 9px; height: 9px; border-radius: 2px; background: #b7b0a2; }
	.sq.up { background: #2fbf71; } .sq.limited { background: #e0a91b; } .sq.down { background: var(--red, #d22f25); }
	.pop { position: absolute; top: calc(100% + 6px); right: 0; z-index: 30; display: grid; gap: 4px; width: 240px; max-width: calc(100vw - 24px); padding: 6px; border-radius: 12px; background: var(--surface-1); box-shadow: 0 0 0 1px var(--line), 0 8px 24px rgb(0 0 0 / 0.2); }
	.pop input { height: 32px; padding: 0 10px; border: 0; border-radius: 8px; background: var(--surface-2); color: var(--text); font: var(--t-footnote); }
	.pop input:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.plist { display: grid; max-height: 320px; overflow-y: auto; overscroll-behavior: contain; }
	.pop button { display: flex; align-items: center; gap: 8px; height: 32px; padding: 0 8px; border: 0; border-radius: 8px; background: none; color: var(--text); font: var(--t-footnote); text-align: left; cursor: pointer; }
	.pop button:hover { background: var(--surface-2); }
	.pop button.on { background: var(--accent-soft); }
	.pop .pl { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.pop b { color: var(--text-muted); font-weight: 500; font-variant-numeric: tabular-nums; }
	.none { margin: 0; padding: 8px; color: var(--text-muted); font: var(--t-footnote); }
	@media (max-width: 480px) { .pop { left: 0; right: auto; width: min(280px, calc(100vw - 32px)); } }
	@media (prefers-reduced-motion: reduce) { .subwrap { transition: none; } }
</style>
