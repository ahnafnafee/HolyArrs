<!-- Build with AI and Share for themes. Build with AI copies a one-line prompt; Share downloads the theme as one .holytheme file. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { copyText } from '#lib/ui/clipboard.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { AI_THEME_PROMPT } from './ai-theme-prompt.ts';
	import { downloadTheme, themeFileName, themeFileText } from './theme-share.ts';
	import { fileSize } from './theme-custom.svelte.ts';
	import { bytes } from '#lib/core/format.ts';
	import ThemeMini from './ThemeMini.svelte';
	import type { ThemeFile } from './theme-file.ts';

	let { show = $bindable(''), sharing = null, onback, onimport }: { show?: '' | 'ai' | 'share'; sharing?: ThemeFile | null; /** Back from the AI step to where it was opened from. */ onback?: () => void; /** The AI step's Import a theme: the Add window's import. */ onimport?: () => void } = $props();

	let copied = $state<Record<string, '' | 'ok' | 'fail'>>({});
	let promptBox = $state<HTMLElement | null>(null);
	let fileEl = $state<HTMLElement | null>(null);
	// Own files (uploaded background, logo, font, particle pictures) count toward the size a .holytheme file may reach.
	type Own = { what: string; key?: string; size: number };
	let own = $state<Own[]>([]);
	const CAP = 50 * 1024 * 1024;
	const ownTotal = $derived(own.reduce((n, f) => n + f.size, 0));
	const settingsSize = $derived(sharing ? new TextEncoder().encode(themeFileText(sharing)).length : 0);
	const total = $derived(settingsSize + ownTotal);
	const fileName = $derived(sharing ? themeFileName(sharing) : '');
	function ownOf(f: ThemeFile): Own[] {
		const c = f.custom, out: Own[] = [];
		for (const m of ['dark', 'light'] as const) {
			const b = c?.bg?.[m];
			if (b && b.type !== 'none' && b.file) out.push({ what: t(`accounts.theme.share.bg-${m}-${b.type === 'video' ? 'video' : 'picture'}`), key: b.file, size: 0 });
		}
		if (c?.logo?.file) out.push({ what: t('accounts.theme.share.logo'), key: c.logo.file, size: 0 });
		if (c?.fonts?.display?.file) out.push({ what: t('accounts.theme.share.titleFont', { name: c.fonts.display.name }), key: c.fonts.display.file, size: 0 });
		if (c?.fonts?.ui?.file) out.push({ what: t('accounts.theme.share.textFont', { name: c.fonts.ui.name }), key: c.fonts.ui.file, size: 0 });
		(c?.particles?.files ?? []).forEach((k, i) => out.push({ what: t('accounts.theme.share.particle', { n: i + 1 }), key: k, size: 0 }));
		// Dev-only stand-ins to see the states: ?shareOwn=1 (a video) or ?shareOwn=big (over the cap).
		const q = typeof location !== 'undefined' ? new URLSearchParams(location.search).get('shareOwn') : null;
		if (import.meta.env.DEV && q && !out.length) out.push({ what: 'Dark mode background video', size: q === 'big' ? 62 * 1048576 : 14.2 * 1048576 }, { what: 'Logo', size: 184 * 1024 });
		return out;
	}

	const closer = (o: boolean) => {
		if (!o) show = '';
	};

	$effect(() => {
		if (show === 'ai') copied.prompt = '';
		if (show === 'share' && sharing) {
			const list = ownOf(sharing);
			own = list;
			for (const f of list) if (f.key) void fileSize(f.key).then((n) => ((f.size = n), (own = [...own])));
			// Focus the main action once the window is up (the dialog's own focus lands first).
			setTimeout(() => fileEl?.querySelector('button')?.focus(), 60);
		}
	});

	async function copy(key: string, text: string, el?: HTMLElement | null) {
		if (await copyText(text)) {
			copied[key] = 'ok';
			setTimeout(() => (copied[key] = ''), 2000);
			return;
		}
		copied[key] = 'fail';
		if (el) {
			const r = document.createRange();
			r.selectNodeContents(el);
			getSelection()?.removeAllRanges();
			getSelection()?.addRange(r);
		}
	}
</script>

<!-- Reached from the Add window, which is shut by then: closing gives focus back to the Add button, not the page body. -->
<Sheet bind:open={() => show === 'ai', closer} size="md" title={t('accounts.theme.buildAi')} {onback} onclose={() => { if (document.activeElement === document.body) document.querySelector<HTMLElement>('[data-testid="themes-add"] button')?.focus(); }}>
	<div class="sheet" data-testid="theme-ai-sheet">
		<p class="muted">{t('accounts.theme.buildAiBody')}</p>
		<!-- Clicking the prompt selects it all and copies it, like the Copy button. -->
		<button type="button" class="boxbtn" title={t('accounts.theme.copy')} aria-label="{t('accounts.theme.copy')}: {t('accounts.theme.buildAi')}" onclick={() => copy('prompt', AI_THEME_PROMPT, promptBox)}>
			<code class="box" dir="ltr" bind:this={promptBox} data-testid="theme-ai-prompt">{AI_THEME_PROMPT}</code>
		</button>
		<div class="aiacts">
			<span class="status" class:fail={copied.prompt === 'fail'} role="status">
				{#if copied.prompt === 'ok'}<Icon name="check" size={14} />{t('accounts.theme.promptCopied')}{:else if copied.prompt === 'fail'}{t('accounts.theme.copyFailed')}{/if}
			</span>
			<span class="btns">
				<Button variant="secondary" icon={copied.prompt === 'ok' ? 'check' : 'copy'} onclick={() => copy('prompt', AI_THEME_PROMPT, promptBox)} data-testid="theme-copy-prompt">{copied.prompt === 'ok' ? t('accounts.theme.copied') : t('accounts.theme.copy')}</Button>
				<Button variant="primary" icon="upload" onclick={() => onimport?.()} data-testid="theme-ai-import">{t('accounts.theme.importTitle')}</Button>
			</span>
		</div>
	</div>
</Sheet>

<Sheet bind:open={() => show === 'share', closer} size="md" title={t('accounts.theme.shareTitle', { name: sharing?.name ?? '' })}>
	<div class="sheet share" data-testid="theme-share-sheet">
		{#if sharing}
			<div class="who">
				<span class="mini"><ThemeMini k={`share-${sharing.id}`} file={sharing} label={t('accounts.theme.hub.preview', { name: sharing.name })} /></span>
				<div class="wt"><b dir="auto">{sharing.name}</b>{#if sharing.description}<span class="muted one" dir="auto" title={sharing.description}>{sharing.description}</span>{/if}</div>
			</div>
			<ul class="files" aria-label={t('accounts.theme.share.included')}>
				<li><span>{t('accounts.theme.share.settings')}</span><span class="num">{bytes(settingsSize)}</span></li>
				{#each own as f (f.what)}<li><span>{f.what}</span><span class="num">{f.size ? bytes(f.size) : '…'}</span></li>{/each}
				{#if own.length}<li class="tot"><span>{t('accounts.theme.share.total')}</span><span class="num">{bytes(total)}</span></li>{/if}
			</ul>
			{#if total > CAP}<p class="cap" role="alert"><Icon name="alert" size={16} />{t('accounts.theme.share.tooBig', { size: bytes(total), cap: bytes(CAP) })}</p>{/if}
			<div class="dl">
				<span class="fname mono" title={fileName} dir="ltr">{fileName}</span>
				<span bind:this={fileEl} class="dlbtn"><Button variant="primary" icon="download" disabled={total > CAP} onclick={() => sharing && downloadTheme(sharing)} data-testid="theme-share-download">{t('accounts.theme.download')}</Button></span>
			</div>
			<p class="foot muted">{t('accounts.theme.share.foot')}</p>
		{/if}
	</div>
</Sheet>

<style>
	.sheet { display: grid; gap: 12px; min-width: 0; }
	.sheet p { margin: 0; }
	.muted { color: var(--text-muted); font: var(--t-callout); }
	.status { display: inline-flex; align-items: center; gap: 4px; color: var(--ok-text); font: 600 13px/1.3 var(--font-ui); }
	.status.fail { color: var(--warn-text, var(--fail-text)); }
	.box { display: block; box-sizing: border-box; width: 100%; padding: 10px 12px; overflow-wrap: anywhere; user-select: all; resize: none; border: 0; border-radius: var(--r-btn); box-shadow: inset 0 0 0 1px var(--line-strong); background: var(--surface-2); color: var(--text); font: 12px/1.5 var(--font-mono); }
	.boxbtn { display: block; width: 100%; padding: 0; border: 0; background: none; border-radius: var(--r-btn); cursor: copy; text-align: start; }
	.boxbtn:hover .box { box-shadow: inset 0 0 0 1px var(--text-muted); }
	.boxbtn:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	/* Status on the left, then Copy and Import like a dialog footer (secondary, primary); stacked full width when they don't fit. */
	.aiacts { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 8px 12px; }
	.aiacts .status { flex: 1 1 auto; min-width: 0; }
	.btns { display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
	@media (max-width: 400px) { .btns { flex: 1 1 100%; flex-direction: column-reverse; } .btns :global(.ui-btn) { width: 100%; } }
	/* Share: a plain app dialog (the theme shows only in its preview) with one action, the download. */
	.share { gap: 14px; }
	.who { display: flex; align-items: center; gap: 12px; min-width: 0; }
	.mini { flex: none; width: 112px; aspect-ratio: 16 / 9; overflow: hidden; border-radius: 8px; box-shadow: 0 0 0 1px var(--line); }
	.wt { display: grid; gap: 2px; min-width: 0; }
	.wt b { font: 600 15px/1.3 var(--font-ui); overflow-wrap: anywhere; }
	.one { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.files { display: grid; margin: 0; padding: 4px 12px; list-style: none; border-radius: 8px; box-shadow: inset 0 0 0 1px var(--line); font: 13px/1.3 var(--font-ui); }
	.files li { display: flex; justify-content: space-between; gap: 12px; padding: 6px 0; }
	.files li + li { border-top: 1px solid var(--line); }
	.files .tot { font-weight: 600; }
	.num { flex: none; font-variant-numeric: tabular-nums; color: var(--text-muted); }
	.tot .num { color: var(--text); }
	.cap { display: flex; align-items: flex-start; gap: 8px; color: var(--fail-text); font: 13px/1.45 var(--font-ui); }
	.mono { font-family: var(--font-mono); }
	.dl { display: flex; align-items: center; justify-content: flex-end; gap: 12px; min-width: 0; }
	.fname { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); font-size: 12.5px; }
	.dlbtn { flex: none; }
	@media (max-width: 400px) { .dl { flex-wrap: wrap; } .dlbtn, .dlbtn :global(.ui-btn) { width: 100%; } }
	@media (max-width: 560px) { .mini { width: 88px; } }
	.foot { font: 12.5px/1.4 var(--font-ui); }
</style>
