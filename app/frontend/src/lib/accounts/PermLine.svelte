<script lang="ts">
	// One permission switch in a "May" list (person editor, invite, New people). A switch that needs others still off is greyed out in place,
	// with what it needs under its name; one already on stays usable so it can be turned off. The reason is its description, not part of its name.
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { Perm } from '#lib/core/session.svelte.ts';
	import { permNeeds } from './perm-ticks.ts';

	let { perms, p, permWord, testid, onchange }: { perms: readonly Perm[]; p: Perm; permWord: Record<Perm, string>; testid?: string; onchange: (on: boolean) => void } = $props();

	const uid = $props.id();
	const on = $derived(perms.includes(p));
	const needs = $derived(on ? [] : permNeeds(perms, p));
	const why = $derived(needs.length ? t('settings.users.needs', { what: new Intl.ListFormat(appLocale(), { type: 'conjunction' }).format(needs.map((x) => permWord[x])) }) : '');
</script>

<label class="checkline" class:off={!!why}
	><input type="checkbox" data-testid={testid} checked={on} disabled={!!why} aria-label={why ? permWord[p] : undefined} aria-describedby={why ? `${uid}-need` : undefined} onchange={(e) => onchange(e.currentTarget.checked)} />
	<span>{permWord[p]}{#if why}<span class="hint" id="{uid}-need">{why}</span>{/if}</span></label
>

<style>
	.off { cursor: not-allowed; }
	.off > span { color: var(--text-muted); }
	.hint { display: block; }
</style>
