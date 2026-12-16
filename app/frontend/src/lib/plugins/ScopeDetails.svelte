<script lang="ts">
	// The red warnings for permissions that reach more than they seem to, the caps a plugin asks for, and the exact permissions one tap away.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import { resourcesLine, scopeLines, scopeWarnings } from './view.ts';
	import type { Plugin } from './types.ts';

	// part: 'warn' shows the warnings and caps (beside Can access), 'list' only the exact permissions (their own table), 'all' both.
	let { p, noCaps = false, part = 'all' }: { p: Plugin; noCaps?: boolean; part?: 'all' | 'warn' | 'list' } = $props();
	const warns = $derived(scopeWarnings(p.scope_groups));
	const asked = $derived(resourcesLine(p.resources));
	const scopes = $derived(scopeLines(p.scope_groups));
</script>

{#if (part !== 'list' && (warns.length || asked)) || (part !== 'warn' && scopes.length)}
	<div class="scopes" data-testid="plugin-scopes">
		{#if part !== 'list'}{#each warns as w (w)}<p class="small warn" role="note"><Icon name="info" size={15} /><span>{w}</span></p>{/each}
		{#if asked}<p class="small muted" dir="auto">{asked}</p>{#if noCaps}<p class="small warn" role="note" data-testid="plugin-no-caps"><Icon name="info" size={15} /><span>{t('plugins.noCaps')}</span></p>{/if}{/if}{/if}
		{#if part !== 'warn' && scopes.length}
			{#if part === 'all'}<p class="xs muted">{t('plugins.scopeDetails')}</p>{/if}
			<ul class="list xs" class:table={part === 'list'} data-testid="plugin-scope-lines">
				{#each scopes as s (s.scope)}<li><span dir="auto">{s.line}</span> <code class="scope" dir="ltr">{s.scope}</code></li>{/each}
			</ul>
		{/if}
	</div>
{/if}

<style>
	.scopes { display: grid; gap: var(--s-1); min-width: 0; }
	.warn { display: flex; gap: var(--s-2); align-items: flex-start; margin: 0; color: var(--fail-text); }
	.warn :global(svg) { flex: none; margin-top: 2px; }
	.warn span, .muted { overflow-wrap: anywhere; margin: 0; }
	.scope { font: inherit; color: var(--muted); overflow-wrap: anywhere; }
	.scope::before { content: '· '; }
	.list { margin: var(--s-1) 0 0; padding-inline-start: var(--s-5); max-height: 40vh; overflow-y: auto; }
	/* Its own table: what it allows on the left, the exact permission on the right, rows evenly ruled. */
	.list.table { list-style: none; margin: 0; padding: 0; max-height: none; overflow: visible; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 420px), 1fr)); column-gap: var(--s-5); }
	.list.table li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--s-3); align-items: baseline; padding: 7px 0; border-bottom: 1px solid var(--line); }
	.list.table .scope::before { content: none; }
</style>
