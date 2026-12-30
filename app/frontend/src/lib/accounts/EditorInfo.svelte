<!-- The info card in the theme editor's close-up box: name, author, tags and description. Only your own themes (or a new copy) can change the name and description; the rest belong to the author. -->
<script lang="ts" module>
	export type EditInfo = { name: string; author: string; avatar?: string; bare?: boolean; contact?: string; link?: string; cats: string[]; builtin: boolean; customized: boolean; version: string; downloads?: number; owned: boolean; modes?: 'both' | 'dark' | 'light' };
</script>

<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Avatar from '#lib/ui/Avatar.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { copyText } from '#lib/ui/clipboard.ts';
	import { DESCRIPTION_MAX, SCHEMA } from './theme-file.ts';

	let { info, canName, name = $bindable(''), description = $bindable(''), blurb = '', away = false }: { info?: EditInfo; canName: boolean; name?: string; description?: string; blurb?: string; away?: boolean } = $props();

	let copied = $state(false);
	async function copyContact(c: string) {
		if (await copyText(c)) {
			copied = true;
			setTimeout(() => (copied = false), 1500);
		} else toasts.push(c, 'ok');
	}
	const modeTip = (m: 'both' | 'dark' | 'light') => t('accounts.theme.ed.modes.' + m);
</script>

<div class="zinfo" class:away data-testid="editor-info">
	{#if canName}<input class="zi-name zi-in" type="text" autocomplete="off" aria-label={t('accounts.theme.name')} placeholder={t('accounts.theme.ed.namePlaceholder')} maxlength={SCHEMA.nameMax} bind:value={name} data-testid="theme-editor-name" />{:else}<h3 class="zi-name" dir="auto">{info?.name ?? name}</h3>{/if}
	{#if info}
		<div class="zi-row">
			<div class="zi-by small">{#if info.author}<Avatar name={info.author} src={info.avatar} bare={info.bare} size={20} />{#if info.link}<a class="zi-dev" dir="auto" href={info.link} target="_blank" rel="noopener noreferrer">{info.author}</a>{:else}<span dir="auto">{info.author}</span>{/if}{/if}
				{#if info.contact}{#if info.contact.startsWith('https://')}<a class="zi-ct" href={info.contact} target="_blank" rel="noopener noreferrer">{t('accounts.theme.ed.contact')}</a>{:else}<button type="button" class="zi-ct" title={info.contact} onclick={() => copyContact(info.contact ?? '')}>{copied ? t('accounts.theme.ed.copied') : t('accounts.theme.ed.contact')}</button>{/if}{/if}
			</div>
			<div class="zi-tags" data-testid="editor-tags">
				{#each info.cats as c (c)}<span class="zi-tag" title={c}>{c}</span>{/each}
				{#if info.builtin}<span class="zi-tag">{t('accounts.theme.ed.builtIn')}</span>{/if}
				{#if info.customized}<span class="zi-tag">{t('accounts.theme.ed.customized')}</span>{/if}
				{#if info.modes}<span class="zi-tag zi-mode" title={modeTip(info.modes)} aria-label={modeTip(info.modes)} role="img" data-testid="editor-mode-{info.modes}">{#if info.modes !== 'dark'}<Icon name="sun" size={12} />{/if}{#if info.modes !== 'light'}<Icon name="moon" size={12} />{/if}</span>{/if}
			</div>
			<div class="zi-meta xs"><span class="mono">{t('accounts.theme.ed.version', { version: info.version })}</span>{#if info.downloads != null}<span>{t('accounts.theme.ed.downloads', { n: info.downloads.toLocaleString() })}</span>{/if}</div>
		</div>
	{/if}
	{#if canName}<textarea class="zi-in zi-ta" rows="2" maxlength={DESCRIPTION_MAX} aria-label={t('accounts.theme.ed.description')} placeholder={t('accounts.theme.ed.descriptionPlaceholder')} bind:value={description} data-testid="theme-editor-about"></textarea><small class="zi-count">{description.length} / {DESCRIPTION_MAX}</small>{:else if description || blurb}<p class="zi-desc small" dir="auto">{description || blurb}</p>{/if}
	{#if !canName}<p class="zi-note xs">{t('accounts.theme.ed.fromAuthor')}</p>{/if}
	<p class="zi-hint xs">{t('accounts.theme.ed.hoverHint')}</p>
</div>

<style>
	.zinfo { position: absolute; inset: 0; display: flex; flex-direction: column; gap: 8px; padding: 16px 18px 12px; overflow: hidden; background-color: var(--bg); background-image: linear-gradient(var(--surface-1), var(--surface-1)); transition: opacity 220ms ease-out; }
	.zinfo.away { opacity: 0; pointer-events: none; }
	.zi-name { margin: 0; font: 650 22px/1.2 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.zi-row { display: contents; }
	.zi-by { display: flex; align-items: center; gap: 8px; min-width: 0; color: var(--text); }
	.zi-dev { color: inherit; text-decoration: none; }
	.zi-dev:hover { text-decoration: underline; }
	.zi-ct { margin-inline-start: 4px; padding: 2px 10px; border: 0; border-radius: 999px; background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line); color: var(--text); font: 600 12px/1.4 var(--font-ui); text-decoration: none; cursor: pointer; }
	/* Tags wrap to a second line instead of cutting a name short. */
	.zi-tags { display: flex; flex-wrap: wrap; gap: 6px; min-width: 0; }
	.zi-tag { display: inline-flex; align-items: center; flex: none; box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text-muted); white-space: nowrap; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.zi-mode { display: inline-flex; align-items: center; gap: 2px; }
	.zi-meta { display: flex; gap: 12px; color: var(--text-muted); }
	.zi-desc { margin: 0; color: var(--text); display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
	.zi-note { margin: 0; color: var(--text-muted); }
	.zi-hint { margin: auto 0 0; color: var(--text-faint, var(--text-muted)); }
	.zi-in { width: 100%; min-width: 0; padding: 4px 8px; border: 0; border-radius: var(--r-btn); background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text); font: inherit; }
	input.zi-in { height: 32px; }
	.zi-ta { resize: none; font: var(--t-footnote); }
	.zi-in:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 1px; }
	.zi-count { align-self: flex-end; font: var(--t-caption); color: var(--text-faint); }
	@media (prefers-reduced-motion: reduce) { .zinfo { transition: none; } }
	@media (max-width: 767px) { .zinfo { padding: 10px 12px 8px; gap: 5px; } .zi-name { font-size: 18px; } .zi-desc { -webkit-line-clamp: 2; line-clamp: 2; } .zi-note { display: none; } }
	/* Short desktop screens: name, author and tags share one line; the tags wrap under it rather than being cut. */
	@media (min-width: 768px) and (max-height: 820px) {
		.zinfo { gap: 6px; }
		.zi-name { font-size: 16px; }
		.zi-row { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; min-width: 0; }
		.zi-desc { -webkit-line-clamp: 2; line-clamp: 2; }
		.zi-note, .zi-hint { display: none; }
	}
</style>
