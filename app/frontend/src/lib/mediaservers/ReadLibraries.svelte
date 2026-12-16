<script lang="ts">
	// Which Plex libraries the background jobs read (watch history, default tracks, labels). None saved means all of them, new ones too.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { MediaServerView } from './types.ts';
	import { pickedToSend, readChecks, type ReadLibrary } from './read-libraries.ts';

	let { server }: { server: MediaServerView } = $props();

	let open = $state(false);
	let loading = $state(false);
	let saving = $state(false);
	let error = $state('');
	let libs = $state<ReadLibrary[]>([]);
	let on = $state<Record<string, boolean>>({});
	const none = $derived(!libs.some((l) => l.kind !== 'music' && on[l.key]));

	async function load() {
		loading = true;
		error = '';
		try {
			libs = (await api.get<{ libraries: ReadLibrary[] }>(`/media-servers/${server.id}/libraries`)).libraries;
			on = readChecks(libs);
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
			await api.put(`/media-servers/${server.id}/libraries`, { keys: pickedToSend(libs, on), scan: false });
			toasts.push(t('mediaservers.owned.saved'), 'ok');
		} catch (e) {
			toasts.push(t('mediaservers.read.saveFailed'), 'fail', { body: message(e) });
		} finally {
			saving = false;
		}
	}
</script>

<div class="read" data-testid="read-libraries">
	<Button variant="secondary" size="sm" type="button" icon={open ? 'chevronUp' : 'chevronDown'} aria-expanded={open} onclick={toggle} data-testid="read-toggle">{t('mediaservers.read.title')}</Button>
	{#if open}
		<p class="small muted">{t('mediaservers.read.hint')}</p>
		{#if loading}
			<p class="small muted">{t('accounts.account.loading')}</p>
		{:else if error}
			<p class="small bad-text">{error}</p>
		{:else if !libs.some((l) => l.kind !== 'music')}
			<p class="small muted">{t('mediaservers.owned.none')}</p>
		{:else}
			{#each libs.filter((l) => l.kind !== 'music') as l (l.key)}
				<label class="checkline">
					<input type="checkbox" bind:checked={on[l.key]} disabled={saving} data-testid="read-library" />
					<span>{l.title}</span>
				</label>
			{/each}
			<div><Button type="button" size="sm" disabled={saving || none} aria-busy={saving} onclick={save} data-testid="read-save">{t('settings.downloaders.save')}</Button></div>
		{/if}
	{/if}
</div>

<style>
	.read { display: flex; flex-direction: column; gap: var(--s-2); margin-top: var(--s-2); align-items: flex-start; }
	.read p { margin: 0; }
</style>
