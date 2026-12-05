<script lang="ts">
	// Count a media server's libraries as owned: every movie and show in a library switched on here shows as had on Explore, title pages, search and Requests, and a plain request for it is turned down, without HolyArrs holding the files. The same for Plex, Jellyfin and Emby.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { MediaServerView } from './types.ts';
	import { ownableLibraries, ownedKeys, ownedSummaryWords, type OwnedLibrary, type OwnedSummary } from './owned-libraries.ts';

	let { server }: { server: MediaServerView } = $props();

	let open = $state(false);
	let loading = $state(false);
	let saving = $state(false);
	let error = $state('');
	let libs = $state<OwnedLibrary[]>([]);
	let on = $state<Record<string, boolean>>({});
	let summary = $state<OwnedSummary | undefined>();

	async function load() {
		loading = true;
		error = '';
		try {
			const r = await api.get<{ libraries: OwnedLibrary[]; owned?: OwnedSummary }>(`/media-servers/${server.id}/libraries`);
			libs = ownableLibraries(r.libraries);
			on = Object.fromEntries(libs.map((l) => [l.key, !!l.owned]));
			summary = r.owned;
		} catch (e) {
			error = message(e);
		} finally {
			loading = false;
		}
	}

	function toggle() {
		open = !open;
		if (open) void load();
	}

	async function save() {
		saving = true;
		try {
			const r = await api.put<{ keys: string[]; reading: boolean }>(`/media-servers/${server.id}/owned`, { keys: ownedKeys(libs, on) });
			toasts.push(r.reading ? t('mediaservers.owned.savedReading') : t('mediaservers.owned.saved'), 'ok');
			if (!r.keys.length) summary = undefined;
		} catch (e) {
			toasts.push(t('mediaservers.owned.saveFailed'), 'fail', { body: message(e) });
		} finally {
			saving = false;
		}
	}
</script>

<div class="owned" data-testid="owned-libraries">
	<Button variant="secondary" size="sm" type="button" icon={open ? 'chevronUp' : 'chevronDown'} aria-expanded={open} onclick={toggle} data-testid="owned-toggle">{t('mediaservers.owned.title')}</Button>
	{#if open}
		<p class="small muted">{t('mediaservers.owned.hint')}</p>
		{#if loading}
			<p class="small muted">{t('accounts.account.loading')}</p>
		{:else if error}
			<p class="small bad-text">{error}</p>
		{:else if libs.length === 0}
			<p class="small muted">{t('mediaservers.owned.none')}</p>
		{:else}
			{#each libs as l (l.key)}
				<label class="checkline">
					<input type="checkbox" bind:checked={on[l.key]} disabled={saving} data-testid="owned-library" />
					<span>{l.title}</span>
				</label>
			{/each}
			<p class="small muted" data-testid="owned-summary">{ownedSummaryWords(summary)}</p>
			<div><Button type="button" size="sm" disabled={saving} aria-busy={saving} onclick={save} data-testid="owned-save">{t('settings.downloaders.save')}</Button></div>
		{/if}
	{/if}
</div>

<style>
	.owned { display: flex; flex-direction: column; gap: var(--s-2); margin-top: var(--s-2); align-items: flex-start; }
	.owned p { margin: 0; }
</style>
