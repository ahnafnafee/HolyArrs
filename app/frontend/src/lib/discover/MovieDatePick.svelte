<script lang="ts">
	import Icon from '#lib/ui/Icon.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { views } from '#lib/core/views.svelte.ts';
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import { nameMovieDate, saveMovieDate, type MovieDate } from './calendar.ts';

	// Which of a movie's dates the Calendar shows. `onbefore` runs while the old days are still on screen.
	let { value = $bindable(), onbefore }: { value: MovieDate; onbefore: () => void } = $props();

	const choices = $derived<{ value: MovieDate; label: string }[]>([
		{ value: 'home', label: t('discover.calendar.homeRelease') },
		{ value: 'cinema', label: t('discover.calendar.cinemaRelease') },
		{ value: 'digital', label: t('discover.calendar.digitalRelease') },
		{ value: 'physical', label: t('discover.calendar.physicalRelease') }
	]);

	function pick(d: MovieDate) {
		if (d !== value) onbefore();
		value = d;
		saveMovieDate(d);
		views.set('calendar.date', d);
		const u = new URL(window.location.href);
		nameMovieDate(u, d);
		replaceState(u, page.state);
	}
</script>

<h3 class="head">{t('discover.calendar.movieDate')}</h3>
<div class="list" role="radiogroup" aria-label={t('discover.calendar.movieDate')}>
	{#each choices as c (c.value)}
		<button type="button" role="radio" aria-checked={value === c.value} class:on={value === c.value} onclick={() => pick(c.value)} data-testid="cal-date-{c.value}">
			<span class="tick" aria-hidden="true">{#if value === c.value}<Icon name="check" size={16} />{/if}</span>
			<b>{c.label}</b>
		</button>
	{/each}
</div>
{#if value !== 'home'}<p class="note">{t('discover.calendar.movieDateText')}</p>{/if}

<style>
	/* The same rows as the Which dates list above it. */
	.head { margin: 12px 10px 4px; color: var(--text-muted); font: var(--t-caption); }
	.note { margin: 6px 10px 2px; color: var(--text-muted); font: var(--t-footnote); }
	.list { display: flex; flex-direction: column; gap: 2px; }
	button { display: flex; align-items: center; gap: 10px; width: 100%; padding: 8px 10px; border: 0; border-radius: var(--r-sm); background: none; color: var(--text); text-align: left; cursor: pointer; transition: background var(--dur-fast) var(--ease-out); }
	button:hover, button.on { background: var(--surface-2); }
	button:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.tick { flex: none; width: 16px; height: 20px; display: grid; place-items: center; color: var(--accent-text); }
	b { font: var(--t-headline); font-size: 15px; }
	@media (pointer: coarse) { button { min-height: 44px; } }
</style>
