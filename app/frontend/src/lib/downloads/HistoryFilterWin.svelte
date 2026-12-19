<script lang="ts">
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	// The History Filter window: a rail of Event, Type, Who, When and Indexer with the current choice under each, one pane at a time on the right, and a bottom sheet with tabs on a phone. Every pick is written to the address, so the list and the chips follow it.
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { dateLabel, searchSteps, toggleStep, typeLabels, whenFrom, whenOf, whenSpans, whoLabels, type MediaType, type SearchState, type Who } from './history-search.ts';
	import { stepGroups, toggleId } from './history-filter.ts';

	let {
		open = $bindable(false),
		phone,
		st,
		members,
		sources,
		srcIds,
		people,
		me,
		active,
		total,
		counted,
		problem,
		set,
		onclear
	}: {
		open: boolean;
		phone: boolean;
		st: SearchState;
		members: number[];
		sources: { id: number; name: string }[];
		srcIds: number[];
		people: Map<number, string>;
		me?: number;
		/** How many filters are on. */
		active: number;
		/** The server's count for the list; only trusted when nothing narrows the rows after they load. */
		total: number;
		counted: boolean;
		problem: string;
		set: (change: Record<string, string | undefined>) => void;
		onclear: () => void;
	} = $props();

	const group = (id: string) => t('downloads.hf.group.' + id);
	const stepLabel = (key: string) => searchSteps.find((s) => s.key === key)?.label ?? key;

	// The rail: the Indexer item shows only to people who can see the Indexer list.
	let sec = $state('event');
	const names = $derived(srcIds.map((id) => sources.find((s) => s.id === id)?.name).filter((n): n is string => !!n));
	const when = $derived(whenOf(st.from, st.to));
	// A picked range reads as short dates ("Dec 12 – Dec 16"); a span back from now keeps its own name.
	const short = (d: string) => new Intl.DateTimeFormat(appLocale(), { month: 'short', day: 'numeric' }).format(new Date(d + 'T12:00:00'));
	const rangeText = $derived(st.from && st.to ? `${short(st.from)} – ${short(st.to)}` : when === 'custom' && st.from ? t('downloads.hs.from', { date: short(st.from) }) : dateLabel(st.from, st.to));
	const rail = $derived<{ id: string; icon: IconName; label: string; note: string; on: boolean }[]>([
		{ id: 'event', icon: 'download', label: t('downloads.hpage.step'), note: st.steps.length ? t('downloads.hf.selected', { n: st.steps.length }) : t('downloads.hf.anyEvent'), on: st.steps.length > 0 },
		{ id: 'type', icon: 'film', label: t('downloads.hpage.type'), note: st.type ? typeLabels[st.type] : t('downloads.hpage.all'), on: !!st.type },
		{ id: 'who', icon: 'user', label: t('downloads.hpage.who'), note: members.length ? t(members.length === 1 ? 'downloads.hf.oneMember' : 'downloads.hf.nMembers', { n: members.length }) : st.who ? whoLabels[st.who] : t('downloads.hf.everyone'), on: !!st.who || members.length > 0 },
		{ id: 'when', icon: 'calendar', label: t('downloads.hpage.when'), note: when === 0 ? t('downloads.hs.allTime') : rangeText, on: when !== 0 },
		...(sources.length ? [{ id: 'indexer', icon: 'source' as IconName, label: t('downloads.hpage.source'), note: names.length ? names.join(', ') : t('downloads.hf.anyIndexer'), on: srcIds.length > 0 }] : [])
	]);
	$effect(() => {
		if (!rail.some((r) => r.id === sec)) sec = 'event';
	});
	function railKeys(e: KeyboardEvent) {
		const k = e.key;
		if (!['ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(k)) return;
		const ids = rail.map((r) => r.id);
		const i = ids.indexOf(sec);
		const to = k === 'Home' ? 0 : k === 'End' ? ids.length - 1 : (i + (k === 'ArrowDown' || k === 'ArrowRight' ? 1 : -1) + ids.length) % ids.length;
		e.preventDefault();
		sec = ids[to];
		(e.currentTarget as HTMLElement).querySelector<HTMLElement>(`#hf-tab-${ids[to]}`)?.focus();
	}

	// Event: every step in one list, ticks on the right.
	const allKeys = stepGroups.flatMap((g) => g.steps.map((s) => s.key));
	const allOn = $derived(allKeys.every((k) => st.steps.includes(k)));

	// Type.
	const types = $derived<{ value: MediaType; label: string; sub: string; icon: IconName }[]>([
		{ value: '', label: t('downloads.hpage.all'), sub: t('downloads.hf.type.all'), icon: 'library' },
		{ value: 'movies', label: typeLabels.movies, sub: t('downloads.hf.type.movies'), icon: 'film' },
		{ value: 'shows', label: typeLabels.shows, sub: t('downloads.hf.type.shows'), icon: 'tv' },
		{ value: 'music', label: typeLabels.music, sub: t('downloads.hf.type.music'), icon: 'music' }
	]);

	// Who: a kind, then (for Members) ticked people.
	const kinds = $derived((Object.keys(whoLabels) as Who[]).map((k) => ({ value: k, label: whoLabels[k] })));
	let mq = $state('');
	const everyone = $derived([...people].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name)));
	const shownPeople = $derived(everyone.filter((p) => p.name.toLowerCase().includes(mq.trim().toLowerCase())));
	const palette = ['#a550d8', '#3fa7a0', '#d49a3a', '#5b8def', '#4caf7a', '#c26fb0'];
	const tint = (name: string) => palette[[...name].reduce((n, c) => n + c.charCodeAt(0), 0) % palette.length];
	function pickKind(v: Who) {
		set({ who: v || undefined, member: undefined });
	}
	function pickMember(id: number) {
		set({ who: 'people', member: toggleId(members, id) });
	}

	// When: presets, then a two-month range calendar. The first click starts a range (shown at once, to now), the second ends it.
	const loc = $derived(appLocale());
	const today = $derived(ymd(new Date()));
	let pending = $state<string | null>(null);
	let view = $state<{ y: number; m: number }>({ y: 0, m: 0 });
	let seeded = false;
	$effect(() => {
		if (!open) {
			seeded = false;
			pending = null;
			return;
		}
		if (seeded) return;
		seeded = true;
		const at = new Date((st.to ?? st.from ?? ymd(new Date())) + 'T12:00:00');
		const left = phone ? at : new Date(at.getFullYear(), at.getMonth() - 1, 1);
		view = { y: left.getFullYear(), m: left.getMonth() };
	});
	function ymd(d: Date) {
		return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
	}
	const months = $derived((phone ? [0] : [0, 1]).map((add) => new Date(view.y, view.m + add, 1)));
	const cells = (first: Date) => {
		const lead = (first.getDay() + 6) % 7;
		const n = new Date(first.getFullYear(), first.getMonth() + 1, 0).getDate();
		return { lead, days: Array.from({ length: n }, (_, i) => ymd(new Date(first.getFullYear(), first.getMonth(), i + 1))) };
	};
	const monthName = (d: Date) => new Intl.DateTimeFormat(loc, { month: 'long', year: 'numeric' }).format(d);
	const weekdays = $derived(Array.from({ length: 7 }, (_, i) => new Intl.DateTimeFormat(loc, { weekday: 'narrow' }).format(new Date(2024, 0, 1 + i))));
	const dayName = (d: string) => new Intl.DateTimeFormat(loc, { dateStyle: 'long' }).format(new Date(d + 'T12:00:00'));
	const rangeEnd = $derived(st.from ? (pending ? st.from : (st.to ?? today)) : '');
	function step(by: number) {
		const d = new Date(view.y, view.m + by, 1);
		view = { y: d.getFullYear(), m: d.getMonth() };
	}
	function pickDay(d: string) {
		if (!pending) {
			pending = d;
			set({ from: d, to: undefined });
		} else {
			const a = pending < d ? pending : d;
			const b = pending < d ? d : pending;
			pending = null;
			set({ from: a, to: b });
		}
	}
	let customOpen = $state(false);
	const spanValue = $derived(customOpen || when === 'custom' ? 'custom' : String(when));
	const spans = $derived([...whenSpans.map((w) => ({ value: String(w.days), label: w.label })), { value: 'custom', label: t('downloads.hf.customRange') }]);
	function pickSpan(v: string) {
		pending = null;
		if (v === 'custom') {
			customOpen = true;
			return;
		}
		customOpen = false;
		const days = Number(v);
		set({ from: days ? whenFrom(days) : undefined, to: undefined });
	}

	// Indexer: a searchable checklist; one tick sends that Indexer to the server, several are matched by name here.
	let xq = $state('');
	const shownSources = $derived(sources.filter((s) => s.name.toLowerCase().includes(xq.trim().toLowerCase())));

	const showText = $derived(counted ? t(total === 1 ? 'downloads.hf.showOne' : 'downloads.hf.show', { n: total.toLocaleString() }) : t('downloads.hf.showAny'));
	const paneTitle = $derived(rail.find((r) => r.id === sec));
</script>

{#snippet tick(on: boolean, round = false)}
	<span class="bx" class:round aria-hidden="true">{#if on}{#if round}<i></i>{:else}<Icon name="check" size={13} stroke={2.4} />{/if}{/if}</span>
{/snippet}

<Sheet bind:open title={t('downloads.hpage.filter')} description={active ? t('downloads.hf.active', { count: active }) : undefined} size="lg" placement={phone ? 'bottom' : 'center'}>
	<div class="fs two" data-testid="history-filter-win">
		<!-- svelte-ignore a11y_interactive_supports_focus -->
		<div class="rail" role="tablist" aria-orientation={phone ? 'horizontal' : 'vertical'} aria-label={t('downloads.hpage.filter')} onkeydown={railKeys}>
			{#each rail as r (r.id)}
				<button type="button" class="ri" class:cur={sec === r.id} class:set={r.on} role="tab" id="hf-tab-{r.id}" aria-selected={sec === r.id} aria-controls="hf-pane" tabindex={sec === r.id ? 0 : -1} onclick={() => (sec = r.id)} data-testid="history-f-tab" data-key={r.id}>
					<Icon name={r.icon} size={18} />
					<span class="rt"><b>{r.label}</b><em>{r.note}</em></span>
					{#if r.on}<i class="dot" aria-hidden="true"></i>{/if}
				</button>
			{/each}
		</div>
		<div class="pane" id="hf-pane" role="tabpanel" aria-labelledby="hf-tab-{sec}" tabindex="-1">
			<div class="fh"><h3>{paneTitle?.label}</h3>
				{#if sec === 'event'}<button type="button" class="fa" onclick={() => set({ step: allOn ? undefined : allKeys.join(',') })} data-testid="history-f-all">{allOn ? t('downloads.hf.clearSel') : t('downloads.hf.selectAll')}</button>
				{:else}<span class="fn">{paneTitle?.note}</span>{/if}
			</div>
			{#if problem}<p class="bad" role="alert">{problem}</p>{/if}
			{#if sec === 'event'}
				<div class="lst" role="group" aria-label={t('downloads.hpage.step')}>
					{#each stepGroups as g (g.id)}
						{@const n = g.steps.filter((s) => st.steps.includes(s.key)).length}
						<div class="gs"><span>{group(g.id)}</span><span class="gc">{n ? t('downloads.hf.nOf', { n, total: g.steps.length }) : g.steps.length}</span></div>
						{#each g.steps as s (s.key)}
							{@const on = st.steps.includes(s.key)}
							<button type="button" class="row" class:on role="checkbox" aria-checked={on} onclick={() => set({ step: toggleStep(st.steps, s.key) })} data-testid="history-f-step" data-key={s.key}>
								<span class="ic"><Icon name={s.icon} size={17} /></span><span class="lb">{stepLabel(s.key)}</span>{@render tick(on)}
							</button>
						{/each}
					{/each}
				</div>
			{:else if sec === 'type'}
				<div class="cards" role="radiogroup" aria-label={t('downloads.hpage.type')} data-testid="history-type">
					{#each types as o (o.value)}
						{@const on = st.type === o.value}
						<button type="button" class="card" class:on role="radio" aria-checked={on} onclick={() => set({ type: o.value || undefined })} data-testid="history-f-type" data-key={o.value}>
							<span class="ib"><Icon name={o.icon} size={20} /></span>
							<span class="rt2"><b>{o.label}</b><em>{o.sub}</em></span>
							{@render tick(on, true)}
						</button>
					{/each}
				</div>
			{:else if sec === 'who'}
				<SegmentedControl label={t('downloads.hpage.who')} value={st.who} options={kinds} onchange={pickKind} wrap testid="history-f-who" />
				{#if st.who === 'people'}
					<label class="cb"><Icon name="search" size={16} /><span class="sr-only">{t('downloads.hf.searchMembers')}</span><input type="search" placeholder={t('downloads.hf.searchMembers')} bind:value={mq} /></label>
					<div class="box" role="group" aria-label={t('downloads.hf.nMembersLabel')}>
						{#each shownPeople as p (p.id)}
							{@const on = members.includes(p.id)}
							<button type="button" class="ml" class:on role="checkbox" aria-checked={on} onclick={() => pickMember(p.id)} data-testid="history-f-member" data-key={p.id}>
								{@render tick(on)}
								<span class="av" style="background: color-mix(in srgb, {tint(p.name)} 19%, transparent); color: {tint(p.name)}" aria-hidden="true">{[...p.name][0]?.toUpperCase()}</span>
								<span class="rt2"><b>{p.name}</b>{#if p.id === me}<em>{t('downloads.hs.who.me')}</em>{/if}</span>
							</button>
						{:else}
							<p class="none">{t('downloads.hf.noMatch')}</p>
						{/each}
					</div>
					{#if members.length}
						<div class="sel"><b>{t('downloads.hf.selected', { n: members.length })}</b>
							{#each members as id (id)}<button type="button" class="tg" aria-label={t('alerts.panel.remove', { text: people.get(id) ?? '' })} onclick={() => pickMember(id)}>{people.get(id) ?? id}<Icon name="x" size={12} /></button>{/each}
						</div>
					{/if}
				{/if}
			{:else if sec === 'when'}
				<SegmentedControl label={t('downloads.hpage.when')} value={spanValue} options={spans} onchange={pickSpan} wrap testid="history-f-when" />
				<div class="cals" data-testid="history-f-cal">
					{#each months as first, i (first.getTime())}
						{@const c = cells(first)}
						<div class="mo">
							<div class="mh">
								{#if i === 0}<button type="button" class="nav" aria-label={t('downloads.hf.prevMonth')} onclick={() => step(-1)}><Icon name="back" size={16} /></button>{:else}<span class="nav ghost"></span>{/if}
								<b>{monthName(first)}</b>
								{#if i === months.length - 1}<button type="button" class="nav" aria-label={t('downloads.hf.nextMonth')} onclick={() => step(1)}><Icon name="arrow" size={16} /></button>{:else}<span class="nav ghost"></span>{/if}
							</div>
							<div class="wd" aria-hidden="true">{#each weekdays as w, k (k)}<em>{w}</em>{/each}</div>
							<div class="dg">
								{#each { length: c.lead } as _, k (k)}<i></i>{/each}
								{#each c.days as d (d)}
									{@const edge = d === st.from || d === rangeEnd}
									<button type="button" class="u" class:in={!!st.from && d >= st.from && d <= rangeEnd} class:st={d === st.from} class:en={d === rangeEnd} class:edge disabled={d > today} aria-label={dayName(d)} aria-pressed={edge} onclick={() => pickDay(d)} data-day={d}>{Number(d.slice(8))}</button>
								{/each}
							</div>
						</div>
					{/each}
				</div>
			{:else if sec === 'indexer'}
				<label class="cb"><Icon name="search" size={16} /><span class="sr-only">{t('downloads.hf.searchIndexers')}</span><input type="search" placeholder={t('downloads.hf.searchIndexersN', { n: sources.length })} bind:value={xq} /></label>
				<div class="box" role="group" aria-label={t('downloads.hpage.source')}>
					{#each shownSources as s (s.id)}
						{@const on = srcIds.includes(s.id)}
						<button type="button" class="ml" class:on role="checkbox" aria-checked={on} onclick={() => set({ source: toggleId(srcIds, s.id) })} data-testid="history-f-indexer" data-key={s.id}>
							{@render tick(on)}<span class="rt2"><b>{s.name}</b></span>
						</button>
					{:else}
						<p class="none">{t('downloads.hf.noMatch')}</p>
					{/each}
				</div>
			{/if}
		</div>
	</div>
	{#snippet footer()}
		<button type="button" class="fbtn" disabled={!active} onclick={onclear} data-testid="history-f-clear">{t('downloads.hf.clearAll')}</button>
		<button type="button" class="fbtn pri" onclick={() => (open = false)} data-testid="history-f-done">{showText}</button>
	{/snippet}
</Sheet>

<style>
	.fs { display: grid; gap: 18px; }
	.two { grid-template-columns: 200px minmax(0, 1fr); gap: 20px; height: min(560px, calc(88dvh - 190px)); min-height: 0; }
	.rail { display: flex; flex-direction: column; gap: 4px; overflow: auto; min-height: 0; }
	.ri { position: relative; display: flex; align-items: center; gap: 10px; width: 100%; padding: 9px 12px; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: transparent; color: var(--text-muted); text-align: start; cursor: pointer; transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out); }
	.ri :global(svg) { flex: none; }
	.rt { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1; }
	.rt b { font: 600 14px/1.25 var(--font-ui); color: var(--text); }
	.rt em { font: var(--t-footnote); font-style: normal; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.ri.cur { background: var(--surface-2); color: var(--text); }
	.ri:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.ri .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--text-muted); }
	@media (hover: hover) { .ri:not(.cur):hover { background: color-mix(in srgb, var(--text) 6%, transparent); color: var(--text); } }
	.pane { display: flex; flex-direction: column; gap: 14px; overflow: auto; overscroll-behavior: contain; min-width: 0; min-height: 0; padding: 2px 4px 8px 2px; scrollbar-width: thin; }
	.pane:focus { outline: none; }
	.fh { display: flex; align-items: baseline; gap: 10px; }
	.fh h3 { margin: 0; color: var(--text); font: 600 15px/1.2 var(--font-ui); }
	.fn, .fa { margin-inline-start: auto; color: var(--text-muted); font: 600 13px/1.2 var(--font-ui); }
	.fa { padding: 4px 6px; border: 0; border-radius: 8px; background: none; color: var(--text); cursor: pointer; }
	.fa:hover { background: var(--surface-2); }
	.fa:focus-visible, .row:focus-visible, .card:focus-visible, .ml:focus-visible, .u:focus-visible, .nav:focus-visible, .tg:focus-visible, .fbtn:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.bad { margin: 0; color: var(--fail-text); font: var(--t-footnote); }

	/* The tick: a square for many, a ring for one. */
	.bx { flex: none; display: grid; place-items: center; width: 18px; height: 18px; border-radius: 6px; border: 1.5px solid var(--line-strong); box-sizing: border-box; color: var(--bg); }
	.bx.round { border-radius: 50%; }
	.bx.round i { width: 8px; height: 8px; border-radius: 50%; background: var(--text); }
	.row.on .bx:not(.round), .ml.on .bx:not(.round) { background: var(--text); border-color: var(--text); }
	.card.on .bx.round { border-color: var(--text); }

	/* Event: one compact list. */
	.lst { border: 1px solid var(--line); border-radius: var(--r-card); background: var(--surface-1); overflow: hidden; }
	.gs { display: flex; align-items: center; padding: 8px 14px 5px; border-top: 1px solid var(--line); background: var(--surface-2); color: var(--text-muted); font: 600 12px/1.2 var(--font-ui); }
	.gs:first-child { border-top: 0; }
	.gc { margin-inline-start: auto; font-weight: 500; font-variant-numeric: tabular-nums; }
	.row { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 38px; padding: 0 14px; border: 0; border-top: 1px solid var(--line); background: none; color: var(--text); font: var(--t-callout); text-align: start; cursor: pointer; }
	.gs + .row { border-top: 0; }
	.row .ic { display: flex; flex: none; color: var(--text-muted); }
	.row.on .ic { color: var(--text); }
	.row .lb { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.row.on { background: var(--surface-2); font-weight: 600; }
	@media (hover: hover) { .row:not(.on):hover, .ml:not(.on):hover { background: color-mix(in srgb, var(--text) 5%, transparent); } }

	/* Type: radio cards with a plain sub. */
	.cards { display: flex; flex-direction: column; gap: 10px; }
	.card { display: flex; align-items: center; gap: 14px; width: 100%; padding: 12px 14px; border: 1px solid var(--line); border-radius: var(--r-card); background: var(--surface-1); color: var(--text-muted); text-align: start; cursor: pointer; }
	.card.on { border-color: var(--line-strong); background: var(--surface-2); color: var(--text); }
	.ib { display: grid; place-items: center; flex: none; width: 40px; height: 40px; border-radius: 12px; background: var(--surface-2); }
	.card.on .ib { background: var(--surface-3, var(--surface-2)); }
	.rt2 { display: flex; flex-direction: column; gap: 2px; flex: 1; min-width: 0; }
	.rt2 b { color: var(--text); font: 600 15px/1.25 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.rt2 em { color: var(--text-muted); font: var(--t-footnote); font-style: normal; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

	/* Who and Indexer: a search box over one checklist. */
	.cb { display: flex; align-items: center; gap: 10px; height: 40px; padding: 0 12px; box-sizing: border-box; border-radius: 12px; border: 1px solid var(--line); background: var(--surface-1); color: var(--text-muted); }
	.cb:focus-within { border-color: var(--line-strong); }
	.cb input { flex: 1; min-width: 0; height: 100%; padding: 0; border: 0; background: none; color: var(--text); font: var(--t-callout); outline: none; }
	.box { border: 1px solid var(--line); border-radius: var(--r-card); background: var(--surface-1); overflow: hidden; }
	.ml { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 46px; padding: 4px 14px; border: 0; border-top: 1px solid var(--line); background: none; color: var(--text); text-align: start; cursor: pointer; }
	.ml:first-child { border-top: 0; }
	.ml.on { background: var(--surface-2); }
	.av { display: inline-grid; place-items: center; flex: none; width: 30px; height: 30px; border-radius: 50%; font: 600 12px/1 var(--font-ui); }
	.none { margin: 0; padding: 14px; color: var(--text-muted); font: var(--t-footnote); }
	.sel { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; color: var(--text-muted); font: var(--t-footnote); }
	.sel b { color: var(--text); font-weight: 600; }
	.tg { display: inline-flex; align-items: center; gap: 6px; height: 28px; padding: 0 8px 0 10px; border: 0; border-radius: 8px; background: var(--surface-2); color: var(--text); font: 500 12.5px/1 var(--font-ui); cursor: pointer; }

	/* When: two months side by side. */
	.cals { display: grid; grid-template-columns: 1fr 1fr; gap: 20px; }
	.mh { display: flex; align-items: center; justify-content: space-between; margin-bottom: 6px; }
	.mh b { color: var(--text); font: 600 13px/1 var(--font-ui); }
	.nav { display: grid; place-items: center; width: 28px; height: 28px; padding: 0; border: 0; border-radius: 8px; background: none; color: var(--text-muted); cursor: pointer; }
	.nav.ghost { cursor: default; }
	@media (hover: hover) { button.nav:hover { background: var(--surface-2); color: var(--text); } }
	.wd, .dg { display: grid; grid-template-columns: repeat(7, 1fr); gap: 2px 0; }
	.wd em { height: 22px; color: var(--text-muted); font: 500 12px/22px var(--font-ui); font-style: normal; text-align: center; }
	.u { height: 32px; padding: 0; border: 0; border-radius: 8px; background: none; color: var(--text); font: 500 13px/1 var(--font-ui); font-variant-numeric: tabular-nums; cursor: pointer; }
	.u:disabled { color: var(--text-muted); opacity: 0.4; cursor: default; }
	.u.in { background: var(--surface-2); border-radius: 0; }
	.u.in.st { border-radius: 8px 0 0 8px; }
	.u.in.en { border-radius: 0 8px 8px 0; }
	.u.in.st.en { border-radius: 8px; }
	.u.edge { background: var(--text); color: var(--bg); font-weight: 600; }
	@media (hover: hover) { .u:not(:disabled):not(.edge):hover { background: var(--surface-3, var(--surface-2)); } }

	.fbtn { min-height: 44px; padding: 0 18px; border: 1px solid var(--line); border-radius: var(--r-card); background: none; color: var(--text); font: 500 15px/1 var(--font-ui); cursor: pointer; }
	.fbtn:disabled { opacity: 0.45; cursor: default; }
	.fbtn.pri { flex: 1; border-color: transparent; background: var(--text); color: var(--bg); }

	/* A phone: the rail becomes tabs over the pane. */
	@media (max-width: 767px) {
		.two { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); gap: 12px; height: min(60dvh, 500px); }
		.rail { flex-direction: row; gap: 0; overflow-x: auto; overflow-y: hidden; scrollbar-width: none; border-bottom: 1px solid var(--line); }
		.ri { flex: 1 1 auto; justify-content: center; width: auto; min-height: 44px; padding: 0 10px; gap: 6px; border-radius: 0; background: none; box-shadow: none; }
		.ri.cur { background: none; box-shadow: inset 0 -2px 0 var(--text); }
		.ri :global(svg), .rt em { display: none; }
		.ri .dot { width: 6px; height: 6px; }
		.cals { grid-template-columns: 1fr; }
		.u { height: 38px; }
		.row, .ml { min-height: 48px; }
	}
	@media (prefers-reduced-motion: reduce) { .ri { transition: none; } }
</style>
