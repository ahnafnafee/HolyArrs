<!-- The title page's ⋯ menu with its facts on top: who asked, how the last search went, when a clean-up rule takes it; for owners and admins the Never clean up switch, which no rule ever passes. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api, message } from '#lib/core/api.ts';
	import { date, ago } from '#lib/core/format.ts';
	import { to } from '#lib/core/paths.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { outcomeLine, outcomeNote, whyWords, type SearchOutcome } from './search-outcome.ts';
	import ActionMenu from './ActionMenu.svelte';
	import Icon from './Icon.svelte';
	import PersonText from './PersonText.svelte';
	import { askedByLine, initial, shortDate, type Asker } from './asked-by.ts';
	import type { MenuItem } from './Menu.svelte';

	let { titleId, askers, items, search = false, label, caption }: { titleId: number; askers: Asker[]; items: MenuItem[]; /** Also say how the newest search went. */ search?: boolean; label: string; caption?: string } = $props();

	type Keep = { keep: boolean; leaves_at: string | null };
	let info = $state<Keep | null>(null);
	let o = $state<SearchOutcome | null>(null);
	let busy = $state(false);
	const canKeep = $derived(session.can('users'));

	// A live update asks again for the same title: what shows stays until the answer is in.
	let keepFor = 0;
	let outcomeFor = 0;
	// Only the newest Keep answer counts: not one asked for before another read or before the switch was saved.
	let turn = 0;
	$effect(() => {
		const id = titleId;
		const mine = ++turn;
		if (id !== keepFor) info = null;
		keepFor = id;
		void api.get<Keep>(`/titles/${id}/keep`).then((r) => mine === turn && (info = r), () => {});
	});
	$effect(() => {
		const id = titleId;
		if (!search || id !== outcomeFor) o = null;
		outcomeFor = id;
		if (!search || !id) return;
		let live = true;
		api.get<SearchOutcome>(`/titles/${id}/search-outcome`).then((r) => live && (o = r), () => {});
		return () => (live = false);
	});

	async function flip() {
		if (!info || busy) return;
		const keep = !info.keep;
		const id = titleId;
		busy = true;
		try {
			await api.put(`/titles/${id}/keep`, { keep });
			if (id === titleId) {
				turn++;
				info = { keep, leaves_at: keep ? null : (info?.leaves_at ?? null) };
			}
			toasts.push(t(keep ? 'mediafiles.cleanup.kept' : 'mediafiles.cleanup.unkept'), 'ok');
		} catch (e) {
			toasts.push(t('mediafiles.cleanup.saveFailed'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}

	const asked = $derived(askers.length ? { line: askedByLine(askers), when: shortDate(askers[0].asked_at), face: initial(askers[0].name) } : null);
	const line = $derived(outcomeLine(o));
	const note = $derived(outcomeNote(o));
	const when = $derived(o?.at ? ago(o.at) : '');
	const shown = $derived(o?.refused ? [] : (o?.sources ?? []));
	const leaves = $derived(info?.leaves_at ? date(info.leaves_at) : '');
	const hasHead = $derived(!!asked || !!line || !!leaves);
	// The hero already has Search now and the tabs already have Settings, so the menu does not say them again.
	const again = $derived(new Set([t('shows.search.now'), t('discover.titleOwned.searchNow'), t('discover.titleOwned.settings'), t('music.settings')]));
	const rest = $derived(
		items
			.filter((i) => !('label' in i && again.has(i.label)))
			.filter((i, n, a) => !('kind' in i && i.kind === 'separator' && (!n || ('kind' in a[n - 1] && a[n - 1].kind === 'separator'))))
			.filter((i, n, a) => !('kind' in i && i.kind === 'separator' && n === a.length - 1))
	);
	const all = $derived<MenuItem[]>([
		...(canKeep && info ? [{ label: t('mediafiles.cleanup.keepLabel'), sub: t('mediafiles.cleanup.keepHint'), icon: 'shield' as const, switch: info.keep, disabled: busy, testid: 'title-keep', onselect: () => void flip() }, ...(items.length ? [{ kind: 'separator' as const }] : [])] : []),
		...rest
	]);
</script>

{#snippet head()}
	<div class="facts" data-testid="title-facts">
		{#if asked}
			<div class="fact" data-testid="asked-by-line">
				<span class="face" aria-hidden="true">{asked.face}</span>
				<span class="tx"><b><PersonText text={asked.line} /></b>{#if asked.when}<small>{asked.when}</small>{/if}</span>
			</div>
		{/if}
		{#if line}
			<div class="fact warn" data-testid="search-outcome">
				<span class="ico"><Icon name="alert" size={20} /></span>
				<span class="tx">
					<b>{when ? t('requests.outcome.searchedAt', { when }) : line}</b>
					<small>{#if when}{line}{/if}{#each shown as s, i (s.id)}<span>{i ? ', ' : ' '}<a href={to('/settings/sources/' + s.id)}>{s.name}</a> {whyWords(s.why)}</span>{/each}{#if note}<span data-testid="search-outcome-note"> · {note}</span>{/if}</small>
				</span>
			</div>
		{/if}
		{#if leaves}
			<div class="fact" data-testid="title-leaving">
				<span class="ico"><Icon name="clock" size={20} /></span>
				<span class="tx"><b>{t('mediafiles.cleanup.leavesOn', { date: leaves })}</b>{#if !canKeep}<small>{t('mediafiles.cleanup.watchBefore')}</small>{/if}</span>
			</div>
		{/if}
	</div>
{/snippet}

{#if all.length || hasHead}
	<ActionMenu {label} {caption} icon="more" items={all} width={340} panelClass="meta" head={hasHead ? head : undefined} />
{/if}

<style>
	/* The picture and the icons are one 20px box on one left edge (the rows' own 8px inset), with the text starting after the same 12px gap. */
	.facts { display: flex; flex-direction: column; gap: 10px; padding: 8px 8px 10px; margin-bottom: 4px; border-bottom: 1px solid var(--line); }
	.fact { display: flex; align-items: center; gap: 12px; min-width: 0; }
	.face, .ico { flex: none; width: 20px; height: 20px; display: grid; place-items: center; }
	.face { border-radius: 50%; background: var(--accent); color: var(--text-on-red, #fff); font: 700 10px/1 var(--font-ui); }
	.ico { color: var(--text-muted); }
	.warn .ico { color: var(--warn-text, #e9a400); }
	.ico :global(svg) { width: 20px; height: 20px; }
	.tx { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; color: var(--text); font: 500 13.5px/1.25 var(--font-ui); }
	.tx b { font-weight: 500; }
	.tx small { color: var(--text-muted); font: 400 12px/1.35 var(--font-ui); overflow-wrap: anywhere; }
	a { color: inherit; text-decoration: underline; text-underline-offset: 3px; }
	a:focus-visible { box-shadow: var(--focus-ring); border-radius: calc(4px * var(--radius-scale, 1)); }

	/* Phone: a bottom sheet over a dimmed page. */
	@media (max-width: 640px) {
		:global(.panel.meta) {
			inset: auto 0 0 0 !important; top: auto !important; left: 0 !important; bottom: 0 !important; width: 100% !important; max-width: 100vw; max-height: 78dvh !important;
			border-radius: 20px 20px 0 0; border-inline: 0; border-bottom: 0; padding: 22px 10px calc(14px + env(safe-area-inset-bottom)); transform-origin: bottom center !important;
			box-shadow: 0 0 0 100vmax rgb(0 0 0 / .55);
		}
		:global(.panel.meta)::before { content: ''; position: absolute; inset-block-start: 8px; inset-inline-start: 50%; width: 36px; height: 4px; margin-inline-start: -18px; border-radius: 4px; background: rgb(255 255 255 / .25); }
	}
</style>
