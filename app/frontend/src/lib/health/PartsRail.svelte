<script lang="ts">
	// Linked apps: one tile per kind with a plain word for how it is doing.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { partKinds, type StatusGroup, type StatusRow } from './rows.ts';
	import { to } from '../core/paths.ts';

	// Icon path for each kind's tile.
	const icon: Record<string, string> = {
		sources: 'M4 6h12M4 10h12M4 14h8',
		downloaders: 'M10 3v10m0 0-4-4m4 4 4-4M4 16h12',
		media: 'M3 4h14v9H3zM7 16h6',
		subtitles: 'M3 5h14v10H3zM6 11h3m2 0h3',
		lists: 'M6 5h10M6 10h10M6 15h10M3 5h.01M3 10h.01M3 15h.01',
		alerts: 'M10 3a5 5 0 0 0-5 5v3l-2 3h14l-2-3V8a5 5 0 0 0-5-5zM8 16a2 2 0 0 0 4 0',
		metadata: 'M10 3c4 0 7 1.3 7 3s-3 3-7 3-7-1.3-7-3 3-3 7-3zM3 6v8c0 1.7 3 3 7 3s7-1.3 7-3V6'
	};

	let { kinds, canAct }: { kinds: StatusGroup[]; canAct: boolean } = $props();

	const meta = (g: StatusGroup) => partKinds.find((k) => k.id === g.id)!;
	// Rows turned off on purpose are not missing.
	const isOff = (r: StatusRow) => r.word === t('health.run.off');
	// A failing or waiting part is worth a look; nothing added or all off is just not set up.
	function state(g: StatusGroup): { word: string; look: boolean; off: boolean } {
		if (g.rows.some((r) => r.tone === 'fail' || r.tone === 'wait')) return { word: t('health.sx.tileLook'), look: true, off: false };
		if (!g.rows.length || g.rows.every(isOff)) return { word: t('health.sx.tileNone'), look: false, off: true };
		return { word: t('health.sx.tileWorking'), look: false, off: false };
	}
</script>

<section class="sx-sec" aria-labelledby="p-rail" data-testid="status-parts">
	<div class="sx-h"><h2 id="p-rail">{t('health.parts.title')}</h2></div>
	<div class="sx-tiles">
		{#each kinds as g (g.id)}
			{@const s = state(g)}
			<svelte:element this={canAct ? 'a' : 'div'} class="sx-card sx-tile" class:off={s.off} href={canAct ? to(meta(g).add) : undefined} data-kind={g.id} data-state={s.look ? 'look' : s.off ? 'none' : 'ok'}>
				<span class="sx-ri" class:w={s.look} aria-hidden="true"><svg viewBox="0 0 20 20"><path d={icon[g.id]} /></svg></span>
				<span class="sx-tx"><b>{g.label}</b><small class:am={s.look}>{s.word}</small></span>
			</svelte:element>
		{/each}
	</div>
</section>
