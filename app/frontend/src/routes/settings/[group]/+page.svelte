<script lang="ts">
	// A section's own page: one row per page inside it. The layout draws the back link and the section's name above.
	import Icon from '#lib/ui/Icon.svelte';
	import SettingsTile from '#lib/ui/SettingsTile.svelte';
	import { partsNow, offPartName, LibraryCards } from '#lib/mediafiles/index.ts';
	import { settingsNow, pageState, isBroken } from '#lib/alerts/index.ts';
	import { to } from '#lib/core/paths.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { groupOf, sections as all, visible, type GroupId } from '#lib/core/settings.ts';
	import { session } from '#lib/core/session.svelte.ts';

	let { data }: { data: { id: GroupId } } = $props();

	const group = $derived(groupOf(data.id));
	const items = $derived(visible(all, session.can).filter((s) => s.group === data.id && !s.hidden && !offPartName(partsNow.answer, s.href)));
	const flagged = (href: string) => !!settingsNow.answer && pageState(settingsNow.answer, href).state === 'attention';
</script>

<svelte:head><title>{group?.label ?? ''} · HolyArrs</title></svelte:head>

{#if data.id === 'libraries' && session.can('settings')}<LibraryCards />{/if}

<ul class="pages card" data-testid="section-pages">
	{#each items as s (s.href)}
		<li>
			<a href={to(s.href)} data-testid="section-page">
				<SettingsTile icon={s.icon} tint={s.tint} />
				<span class="txt"><strong>{s.label}</strong><span>{s.about}</span></span>
				{#if flagged(s.href)}<span class="flag" class:bad={isBroken(settingsNow.answer, [s.href])} title={t('settings.layout.needsAttention')}><span class="sr-only">, {t('settings.layout.needsAttentionLower')}</span></span>{/if}
				<Icon name="chevronRight" size={16} />
			</a>
		</li>
	{:else}
		<li class="none">{t('settings.layout.blocked')}</li>
	{/each}
</ul>

<style>
	.pages { margin: 0; padding: 4px 0 !important; list-style: none; }
	.pages li + li { box-shadow: inset 0 1px 0 var(--line); }
	.pages a { display: flex; align-items: center; gap: 14px; min-height: 64px; padding: 10px 18px; color: var(--text); text-decoration: none; transition: background var(--dur-fast) var(--ease-out); }
	.pages a:hover { background: color-mix(in srgb, var(--text) 4%, transparent); }
	.pages a > :global(.icon:last-child) { margin-inline-start: auto; color: var(--text-muted); flex: none; }
	.txt { display: block; min-width: 0; flex: 1; }
	.txt strong { display: block; font: 600 15px/1.3 var(--font-ui); }
	.txt span { display: block; margin-top: 2px; color: var(--text-muted); font: 400 13px/1.35 var(--font-ui); }
	.flag { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--wait); }
	.flag.bad { background: var(--fail); }
	.none { padding: 18px; color: var(--text-muted); }
	@media (max-width: 767px) { .pages a { padding-inline: 14px; } }
	@media (prefers-reduced-motion: reduce) { .pages a { transition: none; } }
</style>
