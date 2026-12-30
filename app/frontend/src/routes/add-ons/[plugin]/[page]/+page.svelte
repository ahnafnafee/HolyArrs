<script lang="ts">
	// A plugin's own page: a sandboxed frame with an opaque origin and a strict policy. It reaches HolyArrs
	// only by postMessage; each call runs as the plugin and needs both its scope and your own permission.
	// Video is the app's own: the page says play({file_id}) and HolyArrs shows its player over the page with
	// your own sign-in, sending back events (time, ended, error). The page never gets a stream address.
	import { goto } from '$app/navigation';
	// The page learns the theme picked in HolyArrs from ?theme= in its address and a { theme } message on each change.
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { activeTheme, theme } from '#lib/accounts/index.ts';
	import { api } from '#lib/core/api.ts';
	import { to } from '#lib/core/paths.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import { bridgeCall, keepPageOpen, openCall, pageLoadFailed, playerCall, pluginPages, themedPage, withTitle, type PlayerCall } from '#lib/ui/plugin-cards.ts';
	import { pageFonts, pageLook, type PageLook } from '#lib/plugins/index.ts';

	const plugin = $derived(page.params.plugin ?? '');
	const pageId = $derived(page.params.page ?? '');
	let src = $state('');
	let title = $state('');
	let failed = $state(false);
	// The page's file didn't come (the plugin is starting, stopped or busy): the app says so instead of the browser's own light error page.
	let broken = $state(false);
	// The frame stays see-through until its page has loaded, so nothing light flashes before the page paints.
	let shown = $state(false);
	let attempt = $state(0);
	// The theme the page starts with, in the frame's window.name; later changes go as messages.
	let firstLook = $state('');
	let custom = $state(false);
	let frame = $state<HTMLIFrameElement>();
	let video = $state<HTMLVideoElement>();
	let closeBtn = $state<HTMLElement>();
	let streamUrl = $state('');
	let lastTick = 0;

	$effect(() => {
		const pl = plugin;
		const pg = pageId;
		// Set when the page was opened from a title's menu.
		const query = page.url.searchParams;
		void attempt;
		// An answer that comes after the person went to another plugin page is not for that one.
		let left = false;
		failed = false;
		broken = false;
		shown = false;
		src = '';
		streamUrl = '';
		void pluginPages().then((ps) => (title = ps.find((p) => p.plugin === pl && p.id === pg)?.title ?? pg));
		api.post<{ url: string }>(`/plugin-pages/${encodeURIComponent(pl)}/${encodeURIComponent(pg)}/open`)
			.then((r) => {
				if (left) return;
				const now = look();
				custom = now.custom;
				firstLook = JSON.stringify({ holyarrsTheme: now });
				src = withTitle(themedPage(r.url, theme.value), query);
			})
			.catch(() => (failed ||= !left));
		return () => (left = true);
	});

	// The frame's address ends on its own, so it is renewed for as long as the page is open here.
	$effect(() => {
		if (!src) return;
		const keep = src.split('/')[4]; // /api/v1/plugin-page-files/{token}/...
		const open = `/plugin-pages/${encodeURIComponent(plugin)}/${encodeURIComponent(pageId)}/open`;
		return keepPageOpen(() => api.post(open, { keep }));
	});

	// A page that is still loading after a few seconds shows as it comes in (Firefox fires no load event for some failures).
	$effect(() => {
		if (!src) return;
		const t = setTimeout(() => {
			if (pageLoadFailed(frameEntries())) broken = true;
			else shown = true;
		}, 4000);
		return () => clearTimeout(t);
	});

	// Frame timings by address, watched rather than read from the page's list, which stops taking entries once full.
	const frameTimes = new Map<string, PerformanceResourceTiming>();
	$effect(() => {
		if (typeof PerformanceObserver === 'undefined') return;
		const o = new PerformanceObserver((l) => {
			for (const e of l.getEntries() as PerformanceResourceTiming[]) if (e.initiatorType === 'iframe') frameTimes.set(e.name, e);
		});
		try {
			o.observe({ type: 'resource', buffered: true });
		} catch {
			return;
		}
		return () => o.disconnect();
	});
	function frameEntries(): PerformanceResourceTiming[] {
		try {
			const at = new URL(src, location.href).href;
			const e = frameTimes.get(at) ?? (performance.getEntriesByName(at, 'resource').at(-1) as PerformanceResourceTiming | undefined);
			return e ? [e] : [];
		} catch {
			return [];
		}
	}
	// A theme you made carries a name you typed, so it is only ever "Custom" to a plugin.
	const look = (): PageLook => pageLook(theme.mine ? undefined : activeTheme().name);
	async function sendLook() {
		const now = look();
		custom = now.custom;
		tell({ holyarrsTheme: now });
		for (const f of await pageFonts(now)) tell({ holyarrsFont: f });
	}
	// Every theme or mode change writes on <html>.
	$effect(() => {
		const seen = new MutationObserver(() => untrack(() => void sendLook()));
		seen.observe(document.documentElement, { attributes: true, attributeFilter: ['style', 'data-theme'] });
		return () => seen.disconnect();
	});

	function onFrameLoad() {
		tell({ theme: theme.value });
		void sendLook();
		const at = src;
		// The frame's timing entry can land just after its load event.
		const check = (again: boolean) => {
			if (src !== at) return;
			const list = frameEntries();
			if (!list.length && again) return void setTimeout(() => check(false), 250);
			if (pageLoadFailed(list)) broken = true;
			else shown = true;
		};
		check(true);
	}

	function tell(msg: Record<string, unknown>) {
		frame?.contentWindow?.postMessage(msg, '*');
	}
	function event(type: string, extra: Record<string, unknown> = {}) {
		tell({ player: 'event', type, ...extra });
	}
	function closePlayer() {
		if (!streamUrl) return;
		streamUrl = '';
		event('closed');
		frame?.focus();
	}

	async function runPlayer(call: PlayerCall) {
		const reply = (status: number) => tell({ id: call.id, status, body: null });
		if (call.op === 'play') {
			try {
				const r = await api.post<{ url: string }>(`/plugin-pages/${encodeURIComponent(plugin)}/play`, { file_id: call.file_id });
				streamUrl = r.url;
				reply(200);
				queueMicrotask(() => closeBtn?.focus());
			} catch {
				reply(403);
				event('error', { reason: 'refused' });
			}
			return;
		}
		if (call.op === 'close') closePlayer();
		else if (video && call.op === 'pause') video.pause();
		else if (video && call.op === 'resume') void video.play().catch(() => {});
		else if (video && call.op === 'seek' && call.time !== undefined) video.currentTime = call.time;
		reply(200);
	}

	// The page hears the theme again when it loads and whenever it changes; changing src would reload it.
	$effect(() => {
		const value = theme.value;
		untrack(() => tell({ theme: value }));
	});

	$effect(() => {
		const on = (e: MessageEvent) => {
			const win = frame?.contentWindow;
			const play = playerCall(e, win);
			if (play) return void runPlayer(play);
			const open = openCall(e, win);
			if (open) {
				// Only right after a click or key press, so a page can't send you elsewhere on its own.
				const ok = !!open.path && navigator.userActivation?.isActive !== false;
				tell({ id: open.id, status: ok ? 200 : 400, body: null });
				if (ok) void goto(to(open.path!));
				return;
			}
			const call = bridgeCall(e, win);
			if (!call || !win) return;
			api.post<{ status: number; body: unknown }>(`/plugin-pages/${encodeURIComponent(plugin)}/call`, { method: call.method, path: call.path, body: call.body })
				.then((r) => win.postMessage({ id: call.id, status: r.status, body: r.body }, '*'))
				.catch(() => win.postMessage({ id: call.id, status: 403, body: null }, '*'));
		};
		window.addEventListener('message', on);
		return () => window.removeEventListener('message', on);
	});

	function onKey(e: KeyboardEvent) {
		if (streamUrl && e.key === 'Escape') {
			e.preventDefault();
			closePlayer();
		}
	}
	function onTime() {
		const now = Date.now();
		if (!video || now - lastTick < 1000) return;
		lastTick = now;
		event('time', { time: video.currentTime, duration: Number.isFinite(video.duration) ? video.duration : 0 });
	}
</script>

<svelte:head><title>{title || plugin}</title></svelte:head>
<svelte:window onkeydown={onKey} />

<div class="wrap" data-testid="plugin-page">
	{#if failed}
		<p class="ended">{t('plugins.pageEnded')}</p>
	{:else if broken}
		<div class="broken" data-testid="plugin-page-failed">
			<EmptyState icon="alert" title={t('plugins.pageFailed')} text={t('plugins.pageFailedText')} action={{ label: t('plugins.pageRetry'), icon: 'refresh', onclick: () => attempt++ }} />
		</div>
	{:else if src}
		<iframe bind:this={frame} name={firstLook} {src} class:shown class:custom title={title || plugin} sandbox="allow-scripts allow-forms" referrerpolicy="no-referrer" allow="" onload={onFrameLoad}></iframe>
	{/if}
</div>

{#if streamUrl}
	<div class="player" role="dialog" aria-modal="true" aria-label={title || plugin} data-testid="plugin-player">
		<div class="box">
			<div class="bar"><IconButton bind:node={closeBtn} icon="x" label={t('accounts.security.close')} size="lg" onclick={closePlayer} data-testid="plugin-player-close" /></div>
			<!-- svelte-ignore a11y_media_has_caption -->
			<video
				bind:this={video}
				src={streamUrl}
				controls
				autoplay
				playsinline
				preload="auto"
				onplay={() => event('play')}
				onpause={() => event('pause')}
				ontimeupdate={onTime}
				onended={() => event('ended')}
				onerror={() => event('error', { reason: 'media' })}
			></video>
		</div>
	</div>
{/if}

<style>
	/* Plugin pages use the edge-to-edge main (#1452): the frame fills all the room under the top bar, so its
	   scrollbar sits at the window edge and nothing shows under it, and the window never scrolls as well (#1012).
	   No rounded corners: they would clip the plugin's page. */
	.wrap { display: flex; flex-direction: column; height: max(320px, calc(100dvh - var(--topbar))); }
	/* The window never scrolls here, so it keeps no empty scrollbar gutter beside the frame's own scrollbar. */
	:global(html:has([data-testid='plugin-page'])) { scrollbar-gutter: auto; }
	/* Always see-through, and invisible until the page loads: the app's own background (plain or the poster wall) shows behind pages that draw none of their own, never a light browser canvas or a flat black one. */
	iframe { flex: 1; width: 100%; min-height: 0; border: 0; background: transparent; opacity: 0; }
	iframe.shown { opacity: 1; }
	.broken { flex: 1; display: grid; place-items: center; }
	.ended { color: var(--text-muted); padding: var(--s-6) var(--gutter); }
	.player { position: fixed; inset: 0; z-index: 50; display: grid; place-items: center; padding: 16px; background: color-mix(in srgb, #000 78%, transparent); }
	.box { width: min(100%, 960px); display: flex; flex-direction: column; gap: 8px; }
	.bar { display: flex; justify-content: flex-end; }
	video { width: 100%; max-height: calc(100dvh - 96px); border-radius: var(--r-card); background: #000; }
	/* Phones have no top bar (it is hidden under 767 px), only the tab bar over the bottom: its buttons, padding and 1px border. */
	@media (max-width: 767px) {
		.wrap { height: max(320px, calc(100dvh - var(--tabbar) - var(--tabbar-pad) - 1px - env(safe-area-inset-bottom))); }
	}
</style>
