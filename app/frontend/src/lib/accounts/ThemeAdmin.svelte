<!-- Owner and admins: the server's default theme (new people and the sign-in pages) and custom CSS for every page. -->
<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import { BUILT_IN } from './theme-file.ts';

	type Pick = { id: string; mode: 'light' | 'dark' | 'system'; accent: string; colour_blind: boolean };
	let def = $state<Pick | null>(null);
	let cssOn = $state(false);
	let css = $state('');
	let busy = $state(false);

	onMount(async () => {
		try {
			def = await api.get<Pick>('/settings/theme');
			const c = await api.get<{ css: string }>('/settings/theme/css');
			css = c.css;
			cssOn = c.css !== '';
		} catch {
			def = null;
		}
	});

	async function setDefault(id: string) {
		if (!def) return;
		busy = true;
		try {
			def = await api.put<Pick>('/settings/theme', { ...def, id });
			toasts.push(t('settings.appearance.defaultSaved'), 'ok');
		} catch (e) {
			toasts.push(t('settings.appearance.couldntSave'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}
	async function saveCss(text: string) {
		busy = true;
		try {
			css = (await api.put<{ css: string }>('/settings/theme/css', { css: text })).css;
			toasts.push(t('settings.appearance.cssSaved'), 'ok');
			// Add or drop the stylesheet link right away, then ask for the new text.
			session.s.customCss = css !== '';
			await tick();
			document.querySelectorAll<HTMLLinkElement>('link[data-custom-css]').forEach((l) => (l.href = l.href.replace(/(\?.*)?$/, `?v=${Date.now()}`)));
		} catch (e) {
			toasts.push(t('settings.appearance.couldntSave'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}
	function toggleCss(on: boolean) {
		cssOn = on;
		if (!on && session.s.customCss) void saveCss('');
	}
</script>

{#if def}
	<div class="rows" data-testid="theme-admin">
		<div class="row">
			<div class="say"><b><label for="th-default">{t('settings.appearance.defaultTheme')}</label></b><span class="hint">{t('settings.appearance.defaultThemeDesc')}</span></div>
			<select id="th-default" value={def.id} disabled={busy} onchange={(e) => setDefault(e.currentTarget.value)} data-testid="theme-default">
				{#each BUILT_IN as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
			</select>
		</div>
		<div class="row col">
			<label class="switch">
				<input type="checkbox" checked={cssOn} disabled={busy} onchange={(e) => toggleCss(e.currentTarget.checked)} data-testid="theme-css-on" />
				<span class="sw" aria-hidden="true"></span>
				<span class="say"><b>{t('settings.appearance.customCss')}</b><span class="hint">{t('settings.appearance.customCssDesc')}</span></span>
			</label>
			{#if cssOn}
				<p class="warn" role="note">{t('settings.appearance.customCssWarn')}</p>
				<textarea rows="8" dir="ltr" spellcheck="false" bind:value={css} aria-label={t('settings.appearance.customCss')} data-testid="theme-css"></textarea>
				<div><Button variant="primary" {busy} disabled={busy} onclick={() => saveCss(css)} data-testid="theme-css-save">{t('settings.appearance.cssSave')}</Button></div>
			{/if}
		</div>
	</div>
{/if}

<style>
	.rows { display: grid; }
	.row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; padding-block: 12px; }
	.row.col { display: grid; justify-content: stretch; }
	.row + .row { box-shadow: inset 0 1px 0 var(--line); }
	.say { display: grid; gap: 2px; min-width: min(100%, 220px); flex: 1 1 220px; }
	.say b { font: 600 15px/1.35 var(--font-ui); }
	.hint { color: var(--text-muted); font: var(--t-subhead); }
	select { height: 36px; padding: 0 10px; border: 0; border-radius: var(--r-btn); background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text); font: var(--t-callout); }
	.warn { margin: 0; padding: 10px 12px; border-radius: var(--r-btn); background: color-mix(in srgb, var(--wait) 12%, transparent); color: var(--text); font: var(--t-subhead); }
	textarea { box-sizing: border-box; width: 100%; padding: 10px 12px; border: 0; border-radius: var(--r-btn); box-shadow: inset 0 0 0 1px var(--line-strong); background: var(--surface-2); color: var(--text); font: 12px/1.5 var(--font-mono); resize: vertical; }
</style>
