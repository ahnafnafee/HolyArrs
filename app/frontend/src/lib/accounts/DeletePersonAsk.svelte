<script lang="ts">
	// Asks in the person's row before they are deleted. It opens with focus on Keep.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import Button from '#lib/ui/Button.svelte';

	let { name, userId, isOwner = false, busy, onyes, onno }: { name: string; userId: number; isOwner?: boolean; busy: boolean; onyes: (off: boolean) => void; onno: () => void } = $props();

	// The servers where an invite made their account: the owner may turn those off too.
	let servers = $state<string[]>([]);
	let off = $state(false);
	onMount(() => {
		if (isOwner) api.get<{ servers: string[] }>(`/users/${userId}/invite-accounts`).then((r) => (servers = r.servers), () => (servers = []));
	});
	const id = $props.id();
	const focusKeep = (el: HTMLElement) => {
		el.querySelector<HTMLElement>('[data-testid="user-delete-keep"]')?.focus();
	};
</script>

<div class="delete-ask" role="alertdialog" tabindex="-1" aria-labelledby="{id}-t" aria-describedby="{id}-d" data-testid="user-delete-ask" {@attach focusKeep}
	onkeydown={(e) => e.key === 'Escape' && onno()}>
	<p class="small" id="{id}-t">{t('settings.users.confirmDelete', { name })}</p>
	<p class="small muted" id="{id}-d">{t('settings.users.confirmDeleteKeys')}</p>
	{#if servers.length}
		<label class="checkline"><input type="checkbox" bind:checked={off} data-testid="user-delete-media" /> {t('settings.users.mediaOffPerson', { servers: servers.join(', ') })}</label>
	{/if}
	<div class="row">
		<Button variant="destructive" type="button" onclick={() => onyes(off)} disabled={busy} busy={busy} data-testid="user-delete-yes">{t('settings.users.deleteYes')}</Button>
		<Button variant="plain" type="button" onclick={onno} data-testid="user-delete-keep">{t('settings.users.keep')}</Button>
	</div>
</div>

<style>
	.delete-ask {
		flex-basis: 100%;
		display: grid;
		gap: var(--s-2);
		padding: var(--s-3);
		border: 1px solid var(--line);
		border-radius: var(--r-2, 8px);
	}
	.delete-ask p {
		margin: 0;
	}
</style>
