<script lang="ts">
	// The Add sheet of the plugins page: two ways to make a plugin.
	// "Build with AI" shows a one-line prompt and copies it; "Build with code" links to the guide and the template.
	import { tick } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { copyText } from '#lib/ui/clipboard.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import ClampText from './ClampText.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import AddChoices from '#lib/ui/AddChoices.svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { AI_PROMPT as PLUGIN_PROMPT, DEV_STEPS as PLUGIN_STEPS, INDEXER_AI_PROMPT, INDEXER_STEPS, LANGUAGE_AI_PROMPT, LANGUAGE_STEPS } from './ai-prompt.ts';
	import type { PluginOverview } from './types.ts';
	let { open = $bindable(false), ov = null, reload = async () => {}, kind = 'plugin' }: { open?: boolean; ov?: PluginOverview | null; reload?: () => Promise<void>; kind?: 'plugin' | 'indexer' | 'language' } = $props();
	// Indexers (site cards) use the same window: their own prompt, guide and template, plus a row to ask for a site.
	const ix = $derived(kind === 'indexer');
	const lg = $derived(kind === 'language');
	const AI_PROMPT = $derived(lg ? LANGUAGE_AI_PROMPT : ix ? INDEXER_AI_PROMPT : PLUGIN_PROMPT);
	const DEV_STEPS: { guide: string; template: string; glossary?: string; ask?: string } = $derived(lg ? LANGUAGE_STEPS : ix ? INDEXER_STEPS : PLUGIN_STEPS);
	const title = $derived(t(lg ? 'plugins.addLangTitle' : ix ? 'plugins.addIxTitle' : 'plugins.addTitle'));

	// Developer mode: unsigned plugins from a folder on this server, in the same sandbox.
	let devBusy = $state(false);
	async function setDev(on: boolean) {
		if (devBusy) return;
		devBusy = true;
		try {
			await api.put('/plugins/dev-mode', { on });
			toasts.push(t(on ? 'plugins.devTurnedOn' : 'plugins.devTurnedOff'), 'ok');
		} catch (e) {
			toasts.push(t('plugins.devFailed'), 'fail', { body: message(e) });
		} finally {
			await reload();
			devBusy = false;
		}
	}

	let pick = $state<'' | 'ai' | 'dev'>('');
	// '' | 'ok' (copied) | 'fail' (the text is selected for a manual copy); per item key.
	let copied = $state<Record<string, '' | 'ok' | 'fail'>>({});
	let promptBox = $state<HTMLElement | null>(null);
	const timers: Record<string, ReturnType<typeof setTimeout>> = {};

	$effect(() => {
		if (!open) pick = '';
	});

	// quiet: the copy made on opening, before any click; if the browser refuses it, nothing is shown and the Copy button stays.
	async function copy(key: string, text: string, el?: HTMLElement | null, quiet = false) {
		try {
			if (!(await copyText(text))) throw new Error('copy');
			copied[key] = 'ok';
		} catch {
			if (quiet) return;
			copied[key] = 'fail';
			if (el instanceof HTMLTextAreaElement) {
				el.focus();
				el.select();
			} else if (el) {
				const r = document.createRange();
				r.selectNodeContents(el);
				const s = getSelection();
				s?.removeAllRanges();
				s?.addRange(r);
			}
		}
		clearTimeout(timers[key]);
		if (copied[key] === 'ok') timers[key] = setTimeout(() => (copied[key] = ''), 2000);
	}

	async function chooseAi() {
		pick = 'ai';
		copied.prompt = '';
		await tick();
		await copy('prompt', AI_PROMPT, promptBox, true);
	}

</script>


<Sheet bind:open size="md" {title}>
	<div class="addsheet" data-testid="plugins-add-sheet">
		<p class="small muted">{t(lg ? 'plugins.addLangIntro' : ix ? 'plugins.addIxIntro' : 'plugins.addIntro')}</p>
		<AddChoices label={title} onpick={(id) => (id === 'ai' ? chooseAi() : id === 'ask' ? window.open(DEV_STEPS.ask, '_blank', 'noopener,noreferrer') : (pick = 'dev'))} items={[
			{ id: 'ai', icon: 'sparkle', title: t('plugins.addAiTitle'), body: t(lg ? 'plugins.addLangAiBody' : 'plugins.addAiBody'), expanded: pick === 'ai', testid: 'plugins-add-ai' },
			{ id: 'dev', icon: 'pencil', title: t(lg ? 'plugins.addLangDevTitle' : ix ? 'plugins.addIxDevTitle' : 'plugins.addDevTitle'), body: t(lg ? 'plugins.addLangDevBody' : 'plugins.addDevBody'), expanded: pick === 'dev', testid: 'plugins-add-dev' },
			...(ix || lg ? [{ id: 'ask', icon: 'source' as const, title: t(lg ? 'plugins.addLangAskTitle' : 'plugins.addIxAskTitle'), body: t(lg ? 'plugins.addLangAskBody' : 'plugins.addIxAskBody'), testid: 'plugins-add-ask' }] : [])
		]} />

		{#if pick === 'ai'}
			<section class="panel" data-testid="plugins-add-ai-panel" aria-label={t('plugins.addAiTitle')}>
				<!-- Clicking the prompt selects it all and copies it, like the Copy button (Enter or Space from the keyboard). -->
				<ClampText lines={10}><div class="boxbtn" role="button" tabindex="0" title={t('plugins.copy')} aria-label="{t('plugins.copy')}: {t('plugins.addAiTitle')}" onclick={() => copy('prompt', AI_PROMPT, promptBox)} onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), copy('prompt', AI_PROMPT, promptBox))}><code class="prompt mono" bind:this={promptBox} data-testid="plugins-add-prompt">{AI_PROMPT}</code></div></ClampText>
				<div class="phead">
					<span class="status small" class:fail={copied.prompt === 'fail'} role="status">
						{#if copied.prompt === 'ok'}<Icon name="check" size={14} />{t('plugins.addPromptCopied')}{:else if copied.prompt === 'fail'}{t('plugins.addCopyFailed')}{/if}
					</span>
					<Button variant="secondary" icon={copied.prompt === 'ok' ? 'check' : 'copy'} onclick={() => copy('prompt', AI_PROMPT, promptBox)} data-testid="plugins-add-copy-prompt">{copied.prompt === 'ok' ? t('plugins.copied') : t('plugins.copy')}</Button>
				</div>
			</section>
		{:else if pick === 'dev'}
			<section class="panel" data-testid="plugins-add-dev-panel" aria-label={t('plugins.addDevTitle')}>
				<div class="links">
					<a class="guide small" href={DEV_STEPS.guide} target="_blank" rel="noopener noreferrer" data-testid="plugins-add-guide"><Icon name="source" size={15} />{t('plugins.addGuide')}</a>
					<a class="guide small" href={DEV_STEPS.template} target="_blank" rel="noopener noreferrer" data-testid="plugins-add-template"><Icon name="source" size={15} />{t('plugins.addTemplate')}</a>
					{#if DEV_STEPS.glossary}<a class="guide small" href={DEV_STEPS.glossary} target="_blank" rel="noopener noreferrer" data-testid="plugins-add-glossary"><Icon name="source" size={15} />{t('plugins.addLangGlossary')}</a>{/if}
				</div>
				{#if !ix && !lg && ov?.can_run}
					<div class="devmode" data-testid="plugins-dev-mode">
						<b class="small">{t('plugins.devTitle')}</b>
						<p class="xs muted">{t('plugins.devBody')}</p>
						{#if ov.dev_mode && ov.dev_dir}<p class="xs devdir" dir="ltr" data-testid="plugins-dev-dir">{t('plugins.devFolder', { dir: ov.dev_dir })}</p>{/if}
						<div><Button variant={ov.dev_mode ? 'secondary' : 'primary'} busy={devBusy} disabled={devBusy} onclick={() => setDev(!ov?.dev_mode)} data-testid="plugins-dev-toggle">{t(ov.dev_mode ? 'plugins.devOff' : 'plugins.devOn')}</Button></div>
					</div>
				{/if}
			</section>
		{/if}
	</div>
</Sheet>

<style>
	.addsheet { display: grid; gap: 12px; min-width: 0; }
	.addsheet p { margin: 0; }
	.devmode { display: grid; gap: 6px; margin-top: 12px; padding-top: 12px; border-top: 1px solid var(--line); min-width: 0; }
	.devdir { overflow-wrap: anywhere; font-family: var(--mono, monospace); }
	.panel { display: grid; gap: 8px; min-width: 0; }
	.phead { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 32px; }
	.status { display: inline-flex; align-items: center; gap: 4px; color: var(--ok, var(--accent)); font-weight: 600; }
	.status.fail { color: var(--warn-text, var(--fail-text)); }
	.prompt { display: block; box-sizing: border-box; width: 100%; padding: 10px 12px; overflow-wrap: anywhere; user-select: all; border-radius: var(--r-btn); border: 1px solid var(--line-strong); background: var(--surface-2); color: var(--text); font-size: 12px; line-height: 1.5; }
	.boxbtn { cursor: copy; border-radius: var(--r-btn); }
	.boxbtn:hover .prompt { border-color: var(--text-muted); }
	.boxbtn:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.links { display: flex; flex-wrap: wrap; gap: 8px 16px; }
	.guide { justify-self: start; display: inline-flex; align-items: center; gap: 6px; color: var(--text); font-weight: 600; }
</style>
