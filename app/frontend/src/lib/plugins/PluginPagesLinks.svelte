<script lang="ts">
	// A running plugin's own pages, opened in a sandboxed frame, and who besides the owner may open each one.
	import { getContext } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import { to } from '#lib/core/paths.ts';
	import { pageAudience, type PageAudience, type PagePlace, type PluginPageEntry } from '#lib/ui/plugin-cards.ts';
	import { pagesNow, refreshPluginPages, savePluginPage, SIDEBAR_ROWS, type SidebarRows } from '#lib/ui/plugin-pages.svelte.ts';

	let { id }: { id: string } = $props();
	// The sidebar draws the same list, so a switch shows there at once.
	const pages = $derived(pagesNow.list.filter((p) => p.plugin === id));
	$effect(() => {
		void id;
		void refreshPluginPages();
	});
	const choices: PageAudience[] = ['owner', 'admins', 'everyone', 'kids'];
	const words: Record<PageAudience, string> = {
		get owner() { return t('plugins.pageForOwner'); },
		get admins() { return t('plugins.pageForAdmins'); },
		get everyone() { return t('plugins.pageForEveryone'); },
		get kids() { return t('plugins.pageForKids'); }
	};
	async function choose(p: PluginPageEntry, v: PageAudience) {
		const was = { for: p.for, kids: p.kids };
		p.for = v === 'owner' ? undefined : v === 'kids' ? 'everyone' : v;
		p.kids = v === 'kids';
		if (await savePluginPage(p, { for: v === 'kids' ? 'everyone' : v, kids: v === 'kids' })) return;
		Object.assign(p, was);
		toasts.push(t('plugins.failed'), 'fail');
	}
	async function pin(p: PluginPageEntry, on: boolean, place?: PagePlace) {
		const was = { pinned: p.pinned, place: p.place };
		p.pinned = on;
		p.place = place;
		if (await savePluginPage(p, { pinned: on, ...(place ? { place } : {}) })) return;
		Object.assign(p, was);
		toasts.push(t('plugins.failed'), 'fail');
	}
	const rows = getContext<SidebarRows | undefined>(SIDEBAR_ROWS);
	// One choice names both the section and the row: "section after", or "" for the plugin's suggestion.
	const spot = (p: PagePlace | undefined) => (p ? `${p.section} ${p.after ?? ''}` : '');
	const toPlace = (v: string): PagePlace | undefined => {
		const [section, after] = v.split(' ');
		return section ? { section, ...(after ? { after } : {}) } : undefined;
	};
</script>

{#if pages.length}
	<div class="pages" data-testid="plugin-pages">
		<h3>{t('plugins.ownPages')}</h3>
		{#each pages as p (p.id)}
			<div class="row" role="group" aria-label={p.title}>
				<span class="t"><Button variant="secondary" icon="arrowUpRight" href={to(`/add-ons/${encodeURIComponent(p.plugin)}/${encodeURIComponent(p.id)}`)}>{p.title}</Button></span>
				<select class="input" aria-label={t('plugins.pageWho', { title: p.title })} value={pageAudience(p)} onchange={(e) => void choose(p, e.currentTarget.value as PageAudience)} data-testid="plugin-page-who">
					{#each choices as c (c)}<option value={c}>{words[c]}</option>{/each}
				</select>
				<label class="switch"><input type="checkbox" role="switch" aria-label={t('plugins.pagePinLabel', { title: p.title })} checked={!!p.pinned} onchange={(e) => void pin(p, e.currentTarget.checked)} data-testid="plugin-page-pin" /><span class="sw" aria-hidden="true"></span><span>{t('plugins.pagePin')}</span></label>
				{#if p.pinned && rows}
					<select class="input where" aria-label={t('plugins.pagePlace', { title: p.title })} value={rows().some((s) => s.id === p.place?.section) ? spot(p.place) : ''} onchange={(e) => void pin(p, true, toPlace(e.currentTarget.value))} data-testid="plugin-page-place">
						<option value="">{t('plugins.pagePlaceAuto')}</option>
						{#each rows() as s (s.id)}
							{@const name = s.label ?? t('frame.sidebar.label')}
							<optgroup label={name}>
								<option value={spot({ section: s.id })}>{t('plugins.pagePlaceTop', { name })}</option>
								{#each s.items as i (i.href)}<option value={spot({ section: s.id, after: i.href })}>{t('plugins.pagePlaceAfter', { name: i.label })}</option>{/each}
								{#if p.place?.section === s.id && p.place.after && !s.items.some((i) => i.href === p.place?.after)}<option value={spot(p.place)}>{t('plugins.pagePlaceLast', { name })}</option>{/if}
							</optgroup>
						{/each}
					</select>
				{/if}
			</div>
		{/each}
	</div>
{/if}

<style>
	/* One grid for every page, so the choices and switches line up whatever the titles' length. */
	.pages { display: grid; grid-template-columns: fit-content(35%) auto auto minmax(0, 1fr); align-items: center; gap: 8px 12px; margin-top: var(--s-3); }
	.row { display: contents; }
	.t { grid-column: 1; display: flex; min-width: 0; }
	/* A long title wraps inside its column. */
	.t :global(> .ui-btn) { flex-shrink: 1; min-width: 0; padding-block: 6px; white-space: normal; overflow-wrap: anywhere; }
	select { width: auto; min-width: 0; max-width: 100%; }
	.where { justify-self: start; }
	/* Same small section label as About and Can access. */
	h3 { grid-column: 1 / -1; margin: 0; font-size: 12px; font-weight: 600; color: var(--text-muted); letter-spacing: normal; }
	/* Phone: the page on its own line with its two choices under it, and more room between pages than inside one. */
	@media (max-width: 600px) {
		.pages { grid-template-columns: minmax(0, 1fr); gap: 16px; }
		.row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
		.t { flex-basis: 100%; }
	}
</style>
