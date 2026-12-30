<!-- Picks which movie, show or artist a Library title really is. -->
<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Poster from '#lib/ui/Poster.svelte';
	import { api, message } from '#lib/core/api.ts';
	import { to } from '#lib/core/paths.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { TitleView } from '#lib/core/types.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { lookupIdHint, lookupMatches, type LookupKind, type LookupMatch } from './title-lookup.ts';

	let { open = $bindable(false), titleId, name, year, kind, source, ondone }: { open?: boolean; titleId: number; name: string; year?: number; kind: LookupKind; source?: string; ondone?: (title: TitleView) => void } = $props();

	let term = $state('');
	let found = $state<LookupMatch[]>([]);
	let looking = $state(false);
	let using = $state('');
	let error = $state('');
	// Counts lookups so a slow older answer cannot replace a newer one.
	let ask = 0;

	const placeholder = $derived(t(kind === 'show' ? 'library.import.phShow' : kind === 'artist' ? 'library.import.phMusic' : 'library.import.phMovie'));
	const label = (m: { name: string; year?: number }) => (m.year ? `${m.name} (${m.year})` : m.name);

	// Each time the sheet opens it looks the name up at once: the right one often has the same name.
	$effect(() => {
		if (!open) return;
		untrack(() => {
			term = name;
			found = [];
			void look();
		});
	});

	async function look(e?: SubmitEvent) {
		e?.preventDefault();
		if (!term.trim()) return;
		const n = ++ask;
		looking = true;
		error = '';
		try {
			const got = await lookupMatches(kind, term, source);
			if (n !== ask) return;
			found = got;
			if (!got.length) error = t('library.import.nothingFound', { id: lookupIdHint[kind] });
		} catch (err) {
			if (n === ask) error = message(err);
		} finally {
			if (n === ask) looking = false;
		}
	}

	async function use(m: LookupMatch) {
		// The change can take a while: the person may close the sheet or leave the page meanwhile.
		const id = titleId;
		const from = page.url.pathname;
		using = m.key;
		error = '';
		try {
			const { title } = await api.post<{ title: TitleView }>(`/titles/${id}/match`, { id: m.key });
			api.freshBrowsing();
			toasts.push(t('mediafiles.match.done', { name: label(m) }), 'ok', { body: t(`mediafiles.match.doneBody.${kind}`), href: `/library/${id}` });
			if (page.url.pathname !== from) return;
			open = false;
			// A page that names the old movie, show or artist in its address is not this title's any more.
			const home = to(`/library/${id}`);
			if (from !== home) await goto(home, { replaceState: true });
			ondone?.(title);
		} catch (err) {
			if (open && page.url.pathname === from) error = message(err);
			else toasts.push(t('mediafiles.match.failed'), 'fail', { body: message(err) });
		} finally {
			using = '';
		}
	}
</script>

<Sheet bind:open title={t('mediafiles.match.title')} description={label({ name, year })} size="md" placement="top">
	<div class="cm" data-testid="change-match">
		<p class="cm-note">{t(`mediafiles.match.note.${kind}`)}</p>
		<form class="cm-look" onsubmit={look}>
			<input class="input" bind:value={term} {placeholder} aria-label={t('mediafiles.match.search')} autocomplete="off" />
			<Button type="submit" busy={looking}>{t('library.byHand.lookUp')}</Button>
		</form>
		{#if error}<p class="cm-error" role="alert">{error}</p>{/if}
		{#if found.length}
			<ul class="cm-found">
				{#each found as m (m.key)}
					<li>
						<span class="cm-art" class:square={kind === 'artist'}><Poster src={m.poster ?? ''} name={m.name} /></span>
						<span class="cm-name">{label(m)}</span>
						{#if m.title_id === titleId}
							<span class="cm-tag">{t('mediafiles.match.now')}</span>
						{:else if m.title_id}
							<span class="cm-tag">{t('mediafiles.adopt.inLibrary')}</span>
						{/if}
						<!-- A show found by one right id can still hold a wrong one, so it can be picked again. -->
						{#if !m.title_id || (kind === 'show' && m.title_id === titleId)}
							<Button aria-label={t('mediafiles.match.useName', { name: label(m) })} busy={using === m.key} disabled={!!using} onclick={() => use(m)}>{t('library.byHand.useThis')}</Button>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</Sheet>

<style>
	.cm { display: grid; gap: 16px; min-width: 0; }
	.cm-note { margin: 0; color: var(--text-muted); font: var(--t-callout); }
	.cm-look { display: flex; gap: 8px; min-width: 0; }
	.cm-look .input { flex: 1 1 0; min-width: 0; }
	.cm-error { margin: 0; color: var(--fail-text); font: var(--t-callout); }
	.cm-found { display: grid; margin: 0; padding: 0; list-style: none; }
	.cm-found li { display: flex; align-items: center; gap: 12px; min-height: 84px; }
	.cm-found li + li { border-top: 1px solid var(--line); }
	.cm-art { flex: none; width: 44px; aspect-ratio: 2 / 3; border-radius: calc(6px * var(--radius-scale, 1)); background: var(--surface-2); overflow: hidden; }
	.cm-art.square { aspect-ratio: 1; }
	.cm-art :global(.poster) { width: 100%; height: 100%; border: 0; border-radius: inherit; }
	.cm-name { flex: 1 1 0; min-width: 0; overflow-wrap: anywhere; font: var(--t-callout); font-weight: 600; }
	.cm-tag { flex: none; max-width: 40%; color: var(--text-muted); font: var(--t-subhead); text-align: end; }
</style>
