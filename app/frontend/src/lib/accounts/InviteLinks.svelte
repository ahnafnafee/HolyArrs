<script lang="ts" module>
	export interface Invite {
		id: string;
		role: Role;
		perms: Perm[];
		note: string;
		created_by: string;
		created_at: string;
		expires_at: string;
		used_at?: string;
		used_by?: string;
		max_rating?: string;
		rating_country?: string;
		// How many people the link takes (0 for no limit), how many joined, and who.
		max_uses: number;
		uses: number;
		joined: string[];
		never_expires: boolean;
		// The Jellyfin or Emby server the link makes each person's account on (0 for none), named while it is connected.
		media_server?: number;
		media_server_name?: string;
		// How many accounts and Plex shares the link made that are still on.
		media_accounts?: number;
	}
</script>

<script lang="ts">
	// The Invite links card of Settings > Users and roles: each link's state, who joined through it, and Revoke.
	import PersonText from '#lib/ui/PersonText.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import type { Perm, Role } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { shownPerson } from '#lib/core/plain.ts';
	import { ago, date } from '#lib/core/format.ts';
	import { kidLabel } from './kid.ts';

	let { invites, roleWord, isOwner = false, onchange }: { invites: Invite[]; roleWord: Record<string, string>; isOwner?: boolean; onchange: () => Promise<void> } = $props();

	// A link that made accounts asks first, so the owner can turn them off too.
	let asking = $state('');
	let alsoOff = $state(false);
	function press(i: Invite, ended = false) {
		if (!isOwner || !i.media_accounts) return takeBack(i, ended);
		alsoOff = false;
		asking = i.id;
	}

	// An open link people joined through stays in the list, ended; one nobody used, or an ended one, goes. The page reads the list again.
	async function takeBack(i: Invite, ended = false, off = false) {
		try {
			const r = await api.del<{ media_failed?: string[] } | undefined>(`/users/invites/${i.id}${off ? '?media=off' : ''}`);
			asking = '';
			if (r?.media_failed?.length) toasts.push(t('settings.users.mediaOffFailed', { servers: r.media_failed.join(', ') }), 'fail');
			await onchange();
			toasts.push(t(ended ? 'settings.users.inviteRemoved' : 'settings.users.takenBack'), 'ok');
		} catch (e) {
			toasts.push(t(ended ? 'settings.users.removeInviteFailed' : 'settings.users.takeBackFailed'), 'fail', { body: message(e) });
		}
	}

	function inviteState(i: Invite): string {
		// A link for one person reads as it always did.
		if (i.max_uses === 1 && i.used_at) return t('settings.users.usedBy', { who: shownPerson(i.used_by) ?? t('settings.users.someone'), ago: ago(i.used_at) });
		if (i.used_at || new Date(i.expires_at).getTime() < Date.now()) return t('settings.users.ended');
		if (i.never_expires) return t('settings.users.openNoEnd');
		return t('settings.users.openUntil', { date: date(i.expires_at) });
	}

	// How many joined through a link for several people, with their names.
	function inviteJoined(i: Invite): string {
		if (i.max_uses === 1) return '';
		const count = i.max_uses === 0 ? t('settings.users.joined', { n: i.uses }) : t('settings.users.joinedOf', { n: i.uses, max: i.max_uses });
		const who = (i.joined ?? []).map((n) => shownPerson(n) ?? n).join(', ');
		return who ? `${count} (${who})` : count;
	}
</script>

<SettingsCard id="invites-card" title={t('settings.users.inviteLinks')}>
	{#if invites.length === 0}
		<p class="small muted">{t('settings.users.noInvites')}</p>
	{:else}
		<ul class="rows">
			{#each invites as i (i.id)}
				<li>
					<div class="grow">
						<div class="name">{i.note || t('settings.users.roleInvite', { role: roleWord[i.role] })} <span class="chip">{roleWord[i.role]}</span>{#if i.max_rating}<span class="chip">{kidLabel(i.max_rating)}</span>{/if}{#if i.media_server}<span class="chip" data-testid="invite-media-chip">{t('settings.users.mediaChip', { server: i.media_server_name || t('settings.users.mediaServerGone') })}</span>{/if}</div>
						<div class="xs muted"><PersonText text={t('settings.users.madeBy', { who: shownPerson(i.created_by), ago: ago(i.created_at) })} /> · <PersonText text={inviteState(i)} />{#if inviteJoined(i)}{' · '}<PersonText text={inviteJoined(i)} />{/if}</div>
					</div>
					{#if !i.used_at && new Date(i.expires_at).getTime() > Date.now()}
						<Button variant="secondary" type="button" onclick={() => press(i)}>{t('settings.users.revoke')}</Button>
					{:else}
						<Button variant="secondary" type="button" onclick={() => press(i, true)}>{t('settings.users.removeInvite')}</Button>
					{/if}
					{#if asking === i.id}
						{@const ended = !!i.used_at || new Date(i.expires_at).getTime() < Date.now()}
						<div class="off-ask" data-testid="invite-off-ask">
							<label class="checkline"><input type="checkbox" bind:checked={alsoOff} /> {t('settings.users.mediaOffLink', { n: i.media_accounts ?? 0 })}</label>
							<div class="row">
								<Button variant="destructive" type="button" onclick={() => takeBack(i, ended, alsoOff)}>{t(ended ? 'settings.users.removeInvite' : 'settings.users.revoke')}</Button>
								<Button variant="plain" type="button" onclick={() => (asking = '')}>{t('settings.users.keep')}</Button>
							</div>
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</SettingsCard>

<style>
	li {
		flex-wrap: wrap;
	}
	.off-ask {
		flex-basis: 100%;
		display: grid;
		gap: var(--s-2);
		padding: var(--s-3);
		border: 1px solid var(--line);
		border-radius: var(--r-2, 8px);
	}
	/* The same name line the People rows of the page have. */
	.name {
		font-weight: var(--weight-semibold);
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--s-2);
	}
</style>
