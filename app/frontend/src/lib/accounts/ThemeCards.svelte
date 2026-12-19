<!-- The theme grid: built-in themes show a real miniature of Home (static/themes/cards/, made by scripts/theme-card-shots.mjs); other themes get a tiny page drawn in their own colours. Light and dark halves for themes that have both. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import { to } from '#lib/core/paths.ts';
	import { BUILT_IN_IDS, assetUrl, type Mode, type ThemeFile } from './theme-file.ts';

	let { themes, selected, onpick, label }: { themes: { key: string; file: ThemeFile; mine?: number; by?: string }[]; selected: string; onpick: (key: string) => void; label: string } = $props();

	const FONT: Record<string, string> = { anton: "'Anton', Impact, sans-serif", chakra: "'Chakra Petch', sans-serif", vt323: "'VT323', monospace", serif: "Georgia, 'Times New Roman', serif", system: 'system-ui, sans-serif', geist: 'var(--font-ui)' };

	function modes(f: ThemeFile): Mode[] {
		return (['light', 'dark'] as Mode[]).filter((m) => f[m]);
	}

	function vars(f: ThemeFile, m: Mode): string {
		const p = f[m]!;
		const shadow = f.shape.shadow === 'hard' ? `2px 2px 0 ${p.text}` : f.shape.shadow === 'none' ? 'none' : '0 1px 3px rgb(0 0 0 / 18%)';
		return [
			`--p-bg:${p.bg}`, `--p-s1:${p['surface-1']}`, `--p-s2:${p['surface-2']}`, `--p-line:${p.line}`, `--p-text:${p.text}`, `--p-muted:${p['text-muted']}`,
			`--p-accent:${p.accent}`, `--p-info:${p.info}`, `--p-ok:${p.ok}`, `--p-wait:${p.wait}`, `--p-fail:${p.fail}`,
			`--p-r:${Math.round(f.shape.radius / 2)}px`, `--p-bw:${f.shape.border}px`, `--p-shadow:${shadow}`,
			`--p-font:${FONT[f.type.display] ?? FONT.geist}`, `--p-case:${f.type.uppercase ? 'uppercase' : 'none'}`
		].join(';');
	}

	// Only the real built-ins have pictures; a copy or a draft is drawn.
	const shot = (key: string, f: ThemeFile) => key === f.id && BUILT_IN_IDS.includes(key);

	function modesWord(f: ThemeFile): string {
		const m = modes(f);
		return m.length === 2 ? t('accounts.theme.lightDark') : m[0] === 'light' ? t('accounts.theme.lightOnly') : t('accounts.theme.darkOnly');
	}

	// Arrow keys move between cards like a radio group; Tab leaves the grid.
	function keys(e: KeyboardEvent) {
		const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
		if (!step) return;
		const all = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('button[role=radio]')];
		const i = all.indexOf(document.activeElement as HTMLButtonElement);
		if (i < 0) return;
		e.preventDefault();
		const rtl = getComputedStyle(e.currentTarget as HTMLElement).direction === 'rtl' && (e.key === 'ArrowLeft' || e.key === 'ArrowRight');
		const next = all[(i + (rtl ? -step : step) + all.length) % all.length];
		next.focus();
		onpick(next.dataset.key!);
	}
</script>

<div class="cards-wrap"><div class="cards" role="radiogroup" aria-label={label} tabindex="-1" onkeydown={keys}>
	{#each themes as th (th.key)}
		{@const on = th.key === selected}
		<button type="button" role="radio" aria-checked={on} tabindex={on || (!themes.some((x) => x.key === selected) && th === themes[0]) ? 0 : -1} class="tcard" class:on data-key={th.key} data-testid="theme-card-{th.key}" onclick={() => onpick(th.key)}>
			<span class="mini" aria-hidden="true">
				{#each modes(th.file) as m (m)}
					{#if shot(th.key, th.file)}
						<span class="half"><img src={to(`/themes/cards/${th.file.id}-${m}.webp`)} alt="" width="130" height="163" loading="lazy" decoding="async" /></span>
					{:else}
						<span class="half" style={vars(th.file, m)}>
							<span class="side"><i class="logo"></i><i class="on"></i><i></i><i></i><i></i></span>
							<span class="body">
								<span class="top"><span class="search"></span></span>
								<span class="ttl"></span>
								<span class="posters"><i></i><i></i><i></i><i></i></span>
								<span class="row"><span class="btn"></span><span class="tile"></span></span>
							</span>
							{#if typeof th.file.backdrop?.[m]?.card === 'string'}<span class="pic" style:background-image="url({JSON.stringify(assetUrl(th.file, th.file.backdrop[m].card as string))})" style:background-position={String(th.file.backdrop[m].anchor ?? '50% 100%')}></span>{/if}
							{#if th.file.effects.particles && th.file.effects.particles !== 'none'}<span class="fx" data-p={th.file.effects.particles} data-m={m}></span>{/if}
						</span>
					{/if}
				{/each}
			</span>
			<span class="meta">
				<span class="name">{th.file.name}</span>
				<span class="sub">{th.by ? t('accounts.theme.byPlugin', { name: th.by }) : modesWord(th.file)}</span>
				{#if on}<span class="tick"><Icon name="check" size={14} label={t('accounts.theme.inUse')} /></span>{/if}
			</span>
		</button>
	{/each}
</div></div>

<style>
	.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 168px), 1fr)); gap: 12px; }
	/* Seven cards (the built-ins): rows of 4 and 3 where four fit, all seven in one row where seven fit, never one card alone. */
	.cards-wrap { container-type: inline-size; }
	@container (min-width: 720px) { .cards:has(> :nth-child(7):last-child) { grid-template-columns: repeat(4, minmax(0, 1fr)); } }
	@container (min-width: 1260px) { .cards:has(> :nth-child(7):last-child) { grid-template-columns: repeat(7, minmax(0, 1fr)); } }
	@media (max-width: 420px) { .cards { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; } }
	.tcard { display: grid; align-content: start; align-self: stretch; gap: 8px; min-width: 0; padding: 6px 6px 10px; border: 0; border-radius: var(--r-card); background: var(--surface-1); box-shadow: var(--theme-card, 0 0 0 1px var(--line)); color: var(--text); font: inherit; text-align: start; cursor: pointer; transition: box-shadow 150ms ease, transform 150ms ease; }
	.tcard:hover { box-shadow: 0 0 0 1px var(--line-strong); }
	.tcard.on { box-shadow: 0 0 0 2px color-mix(in srgb, var(--text) 35%, transparent); }
	.tcard:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 3px; }
	.tcard:active { transform: scale(.98); }
	@media (prefers-reduced-motion: reduce) { .tcard { transition: none; } .tcard:active { transform: none; } }
	.mini { display: flex; overflow: hidden; aspect-ratio: 16 / 10; border-radius: calc(var(--r-card) - 4px); box-shadow: 0 0 0 1px var(--line); }
	.half { position: relative; flex: 1 1 0; display: flex; min-width: 0; overflow: hidden; background: var(--p-bg); color: var(--p-text); }
	.half img { display: block; width: 100%; height: 100%; object-fit: cover; object-position: 0 0; }
	/* Drawn miniature: sidebar, top bar, page title, a poster row and an accent button, all in the theme's own colours. */
	.side { display: grid; align-content: start; gap: 4px; width: 20%; padding: 6px 4px; background: var(--p-s1); box-shadow: inset -1px 0 0 var(--p-line); }
	.side i { display: block; height: 3px; border-radius: 2px; background: var(--p-muted); opacity: .5; }
	.side i.logo { width: 7px; height: 7px; margin-block-end: 3px; border-radius: 2px; background: var(--p-accent); opacity: 1; }
	.side i.on { height: 5px; background: var(--p-s2); box-shadow: inset 2px 0 0 var(--p-accent); opacity: 1; }
	.body { flex: 1; display: grid; align-content: start; gap: 5px; min-width: 0; padding: 0 6px 6px; }
	.top { display: flex; justify-content: center; margin-inline: -6px; padding: 4px 6px; box-shadow: inset 0 -1px 0 var(--p-line); }
	.search { width: 55%; height: 5px; border-radius: 3px; background: var(--p-s1); box-shadow: 0 0 0 var(--p-bw) var(--p-line); }
	.ttl { width: 60%; height: 5px; margin-block-start: 2px; border-radius: 2px; background: var(--p-text); }
	.posters { display: grid; grid-template-columns: repeat(4, 1fr); gap: 3px; }
	.posters i { aspect-ratio: 2 / 3; border-radius: var(--p-r); background: linear-gradient(160deg, var(--p-s2), color-mix(in srgb, var(--p-accent) 35%, var(--p-s1))); box-shadow: var(--p-shadow), 0 0 0 var(--p-bw) var(--p-line); }
	.posters i:nth-child(2) { background: linear-gradient(160deg, var(--p-s2), color-mix(in srgb, var(--p-info) 40%, var(--p-s1))); }
	.posters i:nth-child(3) { background: linear-gradient(160deg, var(--p-s2), color-mix(in srgb, var(--p-ok) 35%, var(--p-s1))); }
	.posters i:nth-child(4) { background: linear-gradient(160deg, var(--p-s2), color-mix(in srgb, var(--p-wait) 35%, var(--p-s1))); }
	.row { display: flex; align-items: center; gap: 4px; }
	.btn { width: 34%; height: 7px; border-radius: var(--p-r); background: var(--p-accent); }
	.tile { flex: 1; height: 7px; border-radius: var(--p-r); background: var(--p-s1); box-shadow: 0 0 0 var(--p-bw) var(--p-line); }
	.meta { position: relative; display: grid; gap: 1px; min-width: 0; padding-inline: 4px 22px; }
	.name { overflow: hidden; font: 600 14px/1.3 var(--font-ui); text-overflow: ellipsis; white-space: nowrap; }
	.sub { color: var(--text-muted); font: var(--t-footnote); }
	.tick { position: absolute; inset-inline-end: 2px; top: 2px; display: grid; place-items: center; width: 18px; height: 18px; border-radius: calc(9px * var(--radius-scale, 1)); background: var(--accent); color: var(--text-on-red, #fff); }
	/* Particles in miniature: CSS only, two tiled layers (22px and 33px, so 66px loops both). Paused until the card is hovered (mouse only), focused or picked, so a grid of 30 cards costs nothing. */
	.fx { position: absolute; inset: 0; pointer-events: none; background-position: 0 0, 11px 0; opacity: .85; animation: fx-fall 5s linear infinite paused; }
	.tcard:is(:focus-visible, .on) .fx { animation-play-state: running; }
	@media (hover: hover) and (pointer: fine) { .tcard:hover .fx { animation-play-state: running; } }
	.fx[data-p='snow'] { background-image: radial-gradient(circle, var(--p-info) 0 1px, transparent 1.6px), radial-gradient(circle, var(--p-muted) 0 1.2px, transparent 1.8px); background-size: 22px 22px, 33px 33px; }
	.fx[data-p='rain'] { background-image: radial-gradient(.6px 4px, var(--p-info) 0 90%, transparent), radial-gradient(.6px 3px, var(--p-muted) 0 90%, transparent); background-size: 22px 22px, 33px 33px; }
	.fx[data-p='rain'] { animation-duration: 1s; }
	.fx[data-p='stars'] { background-image: radial-gradient(circle, var(--p-text) 0 .7px, transparent 1.2px), radial-gradient(circle, var(--p-accent) 0 .8px, transparent 1.3px); background-size: 22px 22px, 33px 33px; }
	.fx[data-p='fireflies'] { background-image: radial-gradient(circle, var(--p-wait) 0 1px, color-mix(in srgb, var(--p-wait) 30%, transparent) 2px, transparent 4px), radial-gradient(circle, var(--p-ok) 0 .8px, transparent 3px); background-size: 22px 22px, 33px 33px; }
	.fx:is([data-p='stars'], [data-p='fireflies']) { animation-name: fx-twinkle; animation-duration: 1.6s; animation-timing-function: ease-in-out; animation-direction: alternate; }
	.fx[data-p='embers'] { background-image: radial-gradient(circle, var(--p-accent) 0 1px, transparent 1.6px), radial-gradient(circle, var(--p-wait) 0 .8px, transparent 1.4px); background-size: 22px 22px, 33px 33px; }
	.fx[data-p='bubbles'] { background-image: radial-gradient(circle, transparent 0 2.2px, var(--p-info) 2.5px 3.1px, transparent 3.5px), radial-gradient(circle, transparent 0 1.4px, var(--p-ok) 1.7px 2.2px, transparent 2.6px); background-size: 22px 22px, 33px 33px; }
	.fx:is([data-p='embers'], [data-p='bubbles']) { animation-name: fx-rise; }
	.fx[data-p='petals'] { background-image: radial-gradient(3px 2px, var(--p-accent) 0 90%, transparent), radial-gradient(2.4px 1.6px, color-mix(in srgb, var(--p-accent) 60%, var(--p-bg)) 0 90%, transparent); background-size: 22px 22px, 33px 33px; }
	.fx[data-p='leaves'] { background-image: radial-gradient(3.6px 1.6px, var(--p-wait) 0 90%, transparent), radial-gradient(3px 1.4px, var(--p-accent) 0 90%, transparent); background-size: 22px 22px, 33px 33px; }
	.fx[data-p='code'] { background-image: radial-gradient(.8px 2.6px, var(--p-ok) 0 90%, transparent), radial-gradient(.8px 2px, var(--p-accent) 0 90%, transparent); background-size: 22px 11px, 33px 11px; }
	.fx[data-p='confetti'] { background-image: radial-gradient(1.8px 1.2px, var(--p-accent) 0 95%, transparent), radial-gradient(1.2px 1.8px, var(--p-info) 0 95%, transparent); background-size: 22px 22px, 33px 33px; }
	.fx[data-p='aurora'] { background-image: linear-gradient(100deg, transparent 15%, color-mix(in srgb, var(--p-ok) 35%, transparent) 35%, color-mix(in srgb, var(--p-info) 30%, transparent) 55%, transparent 80%), none; background-size: 200% 60%, auto; background-repeat: no-repeat; }
	.fx[data-p='aurora'] { animation-name: fx-sway; animation-duration: 6s; animation-timing-function: ease-in-out; animation-direction: alternate; }
	.fx[data-p='scanlines'] { background-image: repeating-linear-gradient(transparent 0 2px, color-mix(in srgb, var(--p-text) 14%, transparent) 2px 3px), linear-gradient(transparent 40%, color-mix(in srgb, var(--p-info) 18%, transparent) 50%, transparent 60%); background-size: auto, 100% 200%; }
	.fx[data-p='scanlines'] { animation-name: fx-scan; animation-duration: 3s; }
	.fx[data-p='orbs'] { background-image: radial-gradient(closest-side, color-mix(in srgb, var(--p-accent) 55%, transparent), transparent), radial-gradient(closest-side, color-mix(in srgb, var(--p-info) 50%, transparent), transparent); background-size: 70% 90%, 80% 100%; background-position: 0 0, 100% 100%; background-repeat: no-repeat; animation-name: fx-sway; animation-duration: 8s; animation-timing-function: ease-in-out; animation-direction: alternate; }
	/* The theme's backdrop card picture (backdrop.<mode>.card) behind the miniature page, like the real backdrop. */
	.half { isolation: isolate; }
	.pic { position: absolute; inset: 0; z-index: -1; pointer-events: none; background-size: cover; background-repeat: no-repeat; }
	.fx[data-p='pixels'] { background-image: linear-gradient(var(--p-text), var(--p-text)), linear-gradient(var(--p-accent), var(--p-accent)); background-size: 1.5px 1.5px, 1.5px 1.5px; background-repeat: space; image-rendering: pixelated; animation-name: fx-twinkle; animation-duration: 1.2s; animation-timing-function: steps(3); animation-direction: alternate; }
	@keyframes fx-fall { to { background-position: 0 66px, 11px 66px; } }
	/* Christmas: the snow falls, the village picture under it stays put. */
	@keyframes fx-fall-still { to { background-position: 0 66px, 11px 66px, 50% 100%; } }
	@keyframes fx-rise { to { background-position: 0 -66px, 11px -66px; } }
	@keyframes fx-twinkle { from { opacity: .35; } to { opacity: .95; } }
	@keyframes fx-sway { from { background-position: 0% 0, 0 0; } to { background-position: 100% 0, 0 0; } }
	@keyframes fx-scan { from { background-position: 0 0, 0 100%; } to { background-position: 0 0, 0 -100%; } }
	@media (prefers-reduced-motion: reduce) { .tcard .fx { animation: none !important; } }
	:global(html:is([data-motion='reduce'], [data-particles-off])) .tcard .fx { animation: none !important; }
</style>
