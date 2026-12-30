<script lang="ts">
	// The Library folders, grouped under Movies, Shows and Music: each folder is a card that opens its settings.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import { dateTime } from '#lib/core/format.ts';
	import type { LibraryFolder, PickRulesView } from '#lib/core/types.ts';
	import { qualityValue } from './folder-quality.ts';
	import FolderFacts from './FolderFacts.svelte';
	import { kindIcon, kindWord } from './folder-card.ts';
	import type { TitleDefaults } from './types.ts';

	let {
		folders,
		rules,
		titleDefaults,
		tone,
		health,
		onopen
	}: {
		folders: LibraryFolder[];
		rules: PickRulesView[];
		titleDefaults: TitleDefaults | null;
		tone: (f: LibraryFolder) => string;
		health: (f: LibraryFolder) => string;
		onopen: (f: LibraryFolder) => void;
	} = $props();

	const byKind = $derived(['movie', 'show', 'music'].map((k) => ({ k, items: folders.filter((f) => (f.kind || 'movie') === k) })).filter((g) => g.items.length));
</script>

{#snippet card(f: LibraryFolder)}
	<li class="folder k-{f.kind || 'movie'}" id="folder-{f.id}">
		<!-- The whole card opens the folder's settings; it reads like the Home storage tile: kind and name, the free room large, then the full path. -->
		<button type="button" class="open" onclick={() => onopen(f)} aria-haspopup="dialog" aria-labelledby="fn-{f.id}" aria-describedby="fd-{f.id}" title="{f.path}{f.health_checked_at ? ` · ${t('settings.libraryFolders.checkedAt', { when: dateTime(f.health_checked_at) })}` : ''}" data-testid="folder-open">
			<span class="top">
				<span class="ic" aria-hidden="true"><Icon name={kindIcon(f.kind || 'movie')} size={18} /></span>
				<span class="name" id="fn-{f.id}">{f.label || f.path}</span><span class="kind" data-testid="folder-kind">{f.kind === 'show' ? t('settings.libraryFolders.forShows') : f.kind === 'music' ? t('settings.libraryFolders.forMusic') : t('settings.libraryFolders.forMovies')}</span>
				<span class="go" aria-hidden="true"><Icon name="chevronRight" size={16} /></span>
			</span>
			<span class="desc" id="fd-{f.id}">
				<FolderFacts folder={f} tone={tone(f)} health={health(f)} />
				{#if f.other_drive}<span class="why">{t('settings.libraryFolders.otherDrive')}</span>{/if}
				{#if rules.length}{@const q = qualityValue(f, rules, titleDefaults)}<span class="qline"><span class="ql">{t('settings.libraryFolders.quality')}</span> <span class="qv" class:own={q.own}>{q.text}</span></span>{/if}
			</span>
		</button>
	</li>
{/snippet}
<div class="fl-groups">
	{#each byKind as g (g.k)}
		<section class="fl-group">
			<h3><span class="gi" aria-hidden="true"><Icon name={kindIcon(g.k)} size={16} /></span>{kindWord(g.k)}<span class="cnt">{g.items.length}</span></h3>
			<ul class="fl">{#each g.items as f (f.id)}{@render card(f)}{/each}</ul>
		</section>
	{/each}
</div>

<style>
	/* Movies, Shows and Music: a heading over its grid of cards; as many cards to a row as fit. */
	.fl-groups { display: flex; flex-direction: column; gap: 24px; }
	.fl-group h3 { display: flex; align-items: center; gap: 8px; margin: 0 0 10px; font: 600 15px/1.3 var(--font-ui); color: var(--text); }
	.gi { display: inline-grid; color: var(--text-muted); }
	.cnt { display: inline-grid; place-items: center; min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); background: var(--surface-2); color: var(--text-muted); font: var(--count-font); font-variant-numeric: tabular-nums; }
	.fl { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 12px; }

	/* One card per folder, in the Settings card look: a hairline, the panel colour and rounded corners. The whole card is the button. */
	.folder { --kc: #1ea9be; }
	.k-show { --kc: #8b5cf6; }
	.k-music { --kc: #e0890b; }
	.folder { display: flex; min-width: 0; scroll-margin-top: calc(var(--topbar, 56px) + 16px); }
	.open {
		display: flex; flex-direction: column; width: 100%; min-width: 0; padding: 16px 18px; margin: 0;
		border: var(--sheet-edge, 1px solid var(--line)); border-radius: var(--sheet-r, calc(20px * var(--radius-scale, 1)));
		background: var(--sheet-bg, var(--surface-1)); box-shadow: var(--sheet-shadow, none);
		color: var(--text); font: inherit; text-align: start; cursor: pointer;
		transition: border-color var(--dur-fast) var(--ease-out), box-shadow var(--dur-fast) var(--ease-out);
	}
	.open:hover { border-color: var(--line-strong, var(--line)); }
	.open:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.open:hover .go { color: var(--text); transform: translateX(2px); }
	:global([dir='rtl']) .open:hover .go { transform: translateX(-2px); }
	@media (prefers-reduced-motion: reduce) { .go { transition: none; } .open:hover .go { transform: none; } }
	/* A link to #folder-ID marks the folder it opens on. */
	.folder:target .open { border-color: color-mix(in srgb, var(--accent, var(--kc)) 60%, transparent); }

	.top { display: flex; align-items: center; gap: 10px; min-width: 0; }
	.ic { flex: none; width: 30px; height: 30px; display: grid; place-items: center; border-radius: calc(9px * var(--radius-scale, 1)); color: color-mix(in srgb, var(--kc) 82%, var(--text)); background: color-mix(in srgb, var(--kc) 14%, transparent); }
	.name { flex: 1; min-width: 0; font: 700 16px/1.3 var(--font-ui); letter-spacing: -0.01em; overflow-wrap: anywhere; }
	.kind { display: none; }
	.go { flex: none; display: inline-grid; color: var(--text-faint, var(--text-muted)); transition: transform var(--dur) var(--ease-out), color var(--dur-fast) var(--ease-out); }
	.desc { display: flex; flex-direction: column; flex: 1; gap: 8px; min-width: 0; margin-top: 14px; }
	.qline { display: inline-flex; align-items: baseline; gap: 6px; min-width: 0; max-width: 100%; font: 500 12px/1.3 var(--font-ui); }
	.qline .qv { font-size: 13px; }
	.ql { flex: none; color: var(--text-muted); font: 500 12px/1.3 var(--font-ui); }
	/* The start says what is wrong; the window has the rest, with its button. */
	.why { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 4; line-clamp: 4; overflow: hidden; color: var(--fail-text, var(--fail)); font: 500 13px/1.45 var(--font-ui); }
	.qv { flex: 1; min-width: 0; overflow-wrap: anywhere; color: var(--text-muted); font: 500 14px/1.3 var(--font-ui); text-align: start; }
	.qv.own { color: var(--text); }
	@container settings (max-width: 600px) {
		.open { padding: 14px; }
	}
</style>
