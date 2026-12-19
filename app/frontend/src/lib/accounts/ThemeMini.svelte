<!-- A theme's live mini-render. The real Home (routes/(frame)/MiniShell.svelte with DemoHome: the same parts and styles, demo data)
     drawn right here in the page, laid out at 1280×720 and scaled to the card. No frame and no second app: the theme is put on the
     card's own root (mini-scope.ts), so each card shows its theme while the page keeps yours. Cards are drawn once they come near the
     screen; at most three move at once (the big preview first, then the hovered card, then the first on screen), the rest hold a
     still frame, and the backdrop video plays only on a moving card. Reduce motion (device or app): always still. -->
<script lang="ts" module>
	/** At most this many cards move at once. */
	const MAX_PLAYING = 3;
	interface Entry { id: number; set: (on: boolean) => void; visible: boolean; hover: boolean; big: boolean; seen: number }
	const all = new Map<number, Entry>();
	let seq = 0;
	const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches || document.documentElement.dataset.motion === 'reduce';
	let queued = false;
	function settle() {
		if (queued) return;
		queued = true;
		queueMicrotask(() => {
			queued = false;
			const live = [...all.values()].filter((e) => e.visible || e.hover || e.big);
			const order = live.sort((a, b) => Number(b.big) - Number(a.big) || Number(b.hover) - Number(a.hover) || a.seen - b.seen);
			const on = new Set(reduced() ? [] : order.slice(0, MAX_PLAYING).map((e) => e.id));
			for (const e of all.values()) e.set(on.has(e.id));
		});
	}
	// Drawing is spread out so the page never freezes: the first cards draw at once, every other one in the browser's idle time,
	// one or more per slot (at most 50 ms apart).
	const FIRST = 3;
	let drawnNow = 0;
	const waiting: (() => void)[] = [];
	let idle = false;
	function pump() {
		if (idle || !waiting.length) return;
		idle = true;
		const go = (d?: IdleDeadline) => {
			idle = false;
			do waiting.shift()?.(); while (waiting.length && d && d.timeRemaining() > 12);
			pump();
		};
		if ('requestIdleCallback' in window) requestIdleCallback(go, { timeout: 50 });
		else setTimeout(go, 16);
	}
	function whenFree(draw: () => void): () => void {
		if (drawnNow < FIRST) {
			// A new page (or a new screenful) gets its own first three.
			if (drawnNow++ === 0) setTimeout(() => (drawnNow = 0), 500);
			draw();
			return () => {};
		}
		waiting.push(draw);
		pump();
		return () => { const i = waiting.indexOf(draw); if (i >= 0) waiting.splice(i, 1); };
	}
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { miniShell } from '#lib/ui/mini-shell.svelte.ts';
	import ThemeBackdrop from './ThemeBackdrop.svelte';
	import MiniParticles from './MiniParticles.svelte';
	import { BUILT_IN, type ThemeFile } from './theme-file.ts';
	import { ensureScope, paintCard } from './mini-scope.ts';
	import OwnParticles from './OwnParticles.svelte';
	import { theme } from './theme.svelte.ts';

	let { k, file, mode = '', big = false, label = '', alerts = false }: { k: string; file?: ThemeFile; mode?: string; big?: boolean; label?: string; /** The editor's preview also shows an open alerts menu, so every colour has a place. */ alerts?: boolean } = $props();

	const id = ++seq;
	let box = $state<HTMLElement | null>(null);
	let stage = $state<HTMLElement | null>(null);
	let w = $state(0);
	let near = $state(false);
	let playing = $state(false);
	let dark = $state(true);
	const scale = $derived(w / 1280);
	const f = $derived(file ?? BUILT_IN.find((b) => b.id === k) ?? BUILT_IN[0]);
	// The theme's own page colour behind the card until it is drawn.
	const bg = $derived(f[f.dark ? 'dark' : 'light']?.bg ?? 'var(--surface-2)');

	// The theme on the card's root, before the page inside draws.
	$effect(() => {
		if (!stage) return;
		ensureScope();
		const want = mode === 'light' || mode === 'dark' ? mode : theme.choice;
		dark = paintCard(stage, f, want) === 'dark';
	});

	onMount(() => {
		const e: Entry = { id, set: (on) => (playing = on), visible: false, hover: false, big, seen: 0 };
		all.set(id, e);
		let asked = false, drop = () => {};
		const want = () => {
			if (asked) return;
			asked = true;
			drop = whenFree(() => (near = true));
		};
		// Near the screen already: draw now, without waiting for the observers' first round (a frame or more later).
		if (box) {
			const r = box.getBoundingClientRect();
			w = box.clientWidth;
			if (r.top < innerHeight + 400 && r.bottom > -400) want();
		}
		const io = new IntersectionObserver(([x]) => {
			if (x.isIntersecting) want();
		}, { rootMargin: '400px 0px' });
		const seen = new IntersectionObserver(([x]) => {
			e.visible = x.intersectionRatio >= 0.5;
			if (e.visible) e.seen = performance.now();
			settle();
		}, { threshold: [0, 0.5] });
		if (box) (io.observe(box), seen.observe(box));
		const card = box?.closest('li, .wextra') ?? box;
		const on = () => ((e.hover = true), settle()), off = () => ((e.hover = false), settle());
		card?.addEventListener('pointerenter', on);
		card?.addEventListener('pointerleave', off);
		card?.addEventListener('focusin', on);
		card?.addEventListener('focusout', off);
		const mq = matchMedia('(prefers-reduced-motion: reduce)');
		mq.addEventListener?.('change', settle);
		return () => {
			card?.removeEventListener('pointerenter', on);
			card?.removeEventListener('pointerleave', off);
			card?.removeEventListener('focusin', on);
			card?.removeEventListener('focusout', off);
			drop();
			io.disconnect();
			seen.disconnect();
			mq.removeEventListener?.('change', settle);
			all.delete(id);
			settle();
		};
	});
</script>

<!-- The card's own button covers this; hover is read from the card so the mouse can sit anywhere on it. -->
<div class="tmini" class:big bind:this={box} bind:clientWidth={w} style:--mini-bg={bg} style:--s={scale} aria-hidden="true" data-testid="theme-mini" data-key={k} data-drawn={near && w ? '' : undefined} title={label}>
	{#if near && w}
		<div class="stage" class:play={playing} bind:this={stage} inert>
			{#if f.backdrop || f.custom?.bg}<div style="display: contents" data-part="background"><ThemeBackdrop file={f} {dark} still={!playing} hidden={false} /></div>{/if}
			<!-- The editor's preview is too small to show effects at page density; the Effects page carries them. -->{#if stage && !alerts}{#if f.custom?.particles?.on}<OwnParticles spec={f.custom.particles} amount={f.effects?.amount ?? 50} play={playing} fixed={false} />{:else}<MiniParticles root={stage} play={playing} {scale} k={f.effects?.particles} amount={f.effects?.amount ?? 50} />{/if}{/if}
			<div class="shell">
				{#snippet topbar()}
					<header class="ui-topbar bar" data-part="topbar"><span class="find" data-part="search"><Icon name="search" size={16} />{t('accounts.theme.mini.search')}</span>{#if alerts}<span class="bell" class:open={alerts} data-part="bell"><Icon name="bell" size={18} /><i class="bdot" data-part="dot"></i></span>{/if}</header>
					{#if alerts}
						<div class="amenu" data-part="alerts">
							<div class="ahead"><b>{t('accounts.theme.mini.alerts')}</b><span class="atime">{t('accounts.theme.mini.now')}</span></div>
							<div class="arow hov" data-part="alertRow"><i class="sdot fail" data-part="dot"></i><span class="atext">{t('accounts.theme.mini.failedText')}</span><span class="spill fail" data-part="pill">{t('accounts.theme.mini.failed')}</span></div>
							<div class="arow"><i class="sdot wait" data-part="dot"></i><span class="atext">{t('accounts.theme.mini.waitText')}</span><span class="spill wait" data-part="pill">{t('accounts.theme.mini.wait')}</span></div>
							<div class="arow"><i class="sdot info" data-part="dot"></i><span class="atext">{t('accounts.theme.mini.infoText')}</span><span class="spill info" data-part="pill">{t('accounts.theme.mini.info')}</span></div>
							<div class="arow"><i class="sdot ok" data-part="dot"></i><span class="atext">{t('accounts.theme.mini.okText')}</span><span class="atime" data-part="time">{t('accounts.theme.mini.ago')}</span><span class="spill ok" data-part="pill">{t('accounts.theme.mini.ok')}</span></div>
							<div class="afoot" data-part="divider"><span class="alink" data-part="link">{t('accounts.theme.mini.seeAll')}</span><span class="abtn" data-part="accentButton">{t('accounts.theme.mini.retryAll')}</span></div>
						</div>
						<div class="mtoast" data-part="toast"><b>{t('accounts.theme.mini.toast')}</b><span>{t('accounts.theme.mini.toastTitle')}</span></div>
					{/if}
				{/snippet}
				{#if miniShell.part}<miniShell.part {id} {k} small={!big} {topbar} />{/if}
			</div>
		</div>
	{/if}
</div>

<style>
	.tmini { position: relative; display: block; width: 100%; aspect-ratio: 16 / 9; overflow: hidden; background: var(--mini-bg); border-radius: inherit; contain: strict; content-visibility: auto; contain-intrinsic-size: auto 300px auto 169px; }
	/* Laid out at 1280×720 like a laptop screen and scaled to the card. The transform also holds the shell's fixed parts (sidebar,
	   backdrop) inside the card. */
	.stage { position: absolute; top: 0; left: 0; width: 1280px; height: 720px; overflow: hidden; transform: scale(var(--s)); transform-origin: 0 0; pointer-events: none; user-select: none;
		background: var(--bg); color: var(--text); font: var(--weight-regular) var(--text-base) / var(--leading) var(--font-ui); letter-spacing: var(--tracking-body); color-scheme: light dark;
		/* Screen-relative sizes, worked out for the card's 1280px screen (tokens.css: clamp(16px, 3vw, 40px)). */
		--gutter: 38.4px; }
	.stage:not(.play), .stage:not(.play) :global(*) { animation-play-state: paused !important; }
	/* The shell's shared frosted layer (AppShell .ui-frame) is cut to an L with a polygon clip-path. Inside this scaled card Chrome
	   bounds its backdrop blur by the L's outer box, the whole screen, so the entire mini came out blurred. A rectangle clip is kept
	   here: the sidebar stays frosted, the card's small top bar has its own tint. */
	.stage :global(.ui-frame) { clip-path: inset(0 calc(100% - var(--space)) 0 0) !important; transition: none !important; }
	:global(:root[dir='rtl']) .stage :global(.ui-frame) { clip-path: inset(0 0 0 calc(100% - var(--space))) !important; }
	.shell { position: relative; z-index: 1; }
	.shell :global(.ui-shell), .shell :global(.content) { min-height: 720px; }
	.bar { position: sticky; top: 0; z-index: 30; display: flex; align-items: center; justify-content: center; height: var(--topbar, 65px); padding: 0 24px; background: color-mix(in srgb, var(--bg) 80%, transparent); border-bottom: 1px solid var(--line); }
	.find { display: inline-flex; align-items: center; gap: 8px; width: min(520px, 60%); height: 40px; padding: 0 14px; border-radius: var(--r-pill); background: var(--surface-1); box-shadow: 0 0 0 var(--border-w, 1px) var(--line); color: var(--text-muted); font-size: 14px; }
	/* The open alerts menu in the editor's preview: raised panel, a pressed row, status dots and pills, faint times, a strong divider, a link, and the shade under it. */
	.bell { position: absolute; inset-inline-end: 24px; top: 10px; display: grid; place-items: center; width: 40px; height: 40px; border-radius: 50%; background: var(--surface-3); color: var(--text); }
	.bdot { position: absolute; top: 8px; right: 9px; width: 9px; height: 9px; border-radius: 50%; background: var(--fail); box-shadow: 0 0 0 2px var(--bg); }
	.amenu { position: absolute; z-index: 40; top: 58px; right: 20px; width: 300px; padding: 6px; border-radius: calc(14px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text); box-shadow: 0 0 0 1px var(--line), 0 14px 34px var(--scrim); font-size: 13px; }
	.ahead { display: flex; justify-content: space-between; align-items: baseline; padding: 6px 10px 8px; }
	.arow { display: flex; align-items: center; gap: 10px; padding: 8px 10px; border-radius: calc(10px * var(--radius-scale, 1)); }
	.arow.hov { background: var(--surface-3); }
	.atext { flex: 1; min-width: 0; }
	.atime { color: var(--text-faint); font-size: 12px; }
	.sdot { flex: none; width: 9px; height: 9px; border-radius: 50%; }
	.sdot.fail { background: var(--fail); } .sdot.ok { background: var(--ok); } .sdot.wait { background: var(--wait); } .sdot.info { background: var(--info); }
	.spill { padding: 2px 8px; border-radius: 999px; font-size: 11px; font-weight: 600; }
	.spill.wait { color: var(--wait-text, var(--wait)); background: color-mix(in srgb, var(--wait) 16%, transparent); }
	.spill.ok { color: var(--ok-text, var(--ok)); background: color-mix(in srgb, var(--ok) 16%, transparent); }
	.spill.fail { color: var(--fail-text, var(--fail)); background: color-mix(in srgb, var(--fail) 16%, transparent); }
	.spill.info { color: var(--info-text, var(--info)); background: color-mix(in srgb, var(--info) 16%, transparent); }
	.afoot { margin-top: 6px; padding: 9px 10px 4px; border-top: 1px solid var(--line-strong); }
	.abtn { margin-inline-start: auto; padding: 4px 12px; border-radius: var(--r-pill); background: var(--accent-fill, var(--accent)); color: var(--on-accent, #fff); font-weight: 600; }
	.afoot { display: flex; align-items: center; }
	.mtoast { position: fixed; z-index: 40; right: 24px; bottom: 24px; display: grid; gap: 2px; padding: 10px 18px; border-radius: var(--r-pill); background: var(--inverse, var(--text)); color: var(--inverse-text, var(--bg)); box-shadow: 0 10px 28px color-mix(in srgb, var(--shade, #000) 40%, transparent); font-size: 13px; }
	.mtoast span { opacity: .7; }
	.alink { color: var(--accent-text); font-weight: 600; text-decoration: underline; text-underline-offset: 2px; }
</style>
