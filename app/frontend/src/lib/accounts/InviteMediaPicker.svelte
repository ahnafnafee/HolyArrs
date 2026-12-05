<script lang="ts">
	// The owner's choice, on a member invite, of a Jellyfin or Emby server to make each person's account on, and the libraries it sees.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import Field from '#lib/ui/Field.svelte';

	interface MediaChoice {
		id: number;
		name: string;
		kind: string;
		libraries: { id: string; name: string }[];
		error?: string;
	}
	// pick is what the invite sends (null: make no account); blocked says a server is picked with no library ticked.
	let { pick = $bindable(null), blocked = $bindable(false) }: { pick?: { media_server: number; media_libraries?: string[] } | null; blocked?: boolean } = $props();

	let choices = $state<MediaChoice[]>([]);
	let server = $state(0);
	let libs = $state<string[]>([]);
	const chosen = $derived(choices.find((m) => m.id === server));

	onMount(() => {
		api.get<{ servers: MediaChoice[] }>('/users/invite-media').then((m) => (choices = m.servers), () => (choices = []));
	});

	function choose(id: number) {
		server = id;
		// A new pick starts with every library ticked.
		libs = (choices.find((m) => m.id === id)?.libraries ?? []).map((l) => l.id);
	}

	$effect(() => {
		blocked = !!chosen && libs.length === 0;
		// Every library ticked sends none, so libraries added to the server later are seen too.
		pick = chosen ? { media_server: chosen.id, ...(libs.length < chosen.libraries.length ? { media_libraries: [...libs] } : {}) } : null;
	});
</script>

{#if choices.length}
	<Field id="inv-media" label={t('settings.users.mediaAccount')} hint={chosen ? t('settings.users.mediaAccountHint', { server: chosen.name }) : undefined}>
		<select id="inv-media" class="input" data-testid="invite-media" value={server} onchange={(e) => choose(Number(e.currentTarget.value))} aria-describedby={chosen ? 'inv-media-hint' : undefined}>
			<option value={0}>{t('settings.users.mediaNone')}</option>
			{#each choices as m (m.id)}
				<option value={m.id} disabled={!!m.error}>{m.name}</option>
			{/each}
		</select>
	</Field>
	{#if chosen}
		<fieldset class="field">
			<legend class="label">{t('settings.users.mediaLibraries')}</legend>
			{#each chosen.libraries as l (l.id)}
				<label class="checkline"
					><input type="checkbox" checked={libs.includes(l.id)} onchange={(e) => (libs = e.currentTarget.checked ? [...libs, l.id] : libs.filter((x) => x !== l.id))} />
					{l.name}</label
				>
			{/each}
		</fieldset>
	{/if}
{/if}
