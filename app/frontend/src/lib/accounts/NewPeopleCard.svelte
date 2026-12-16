<script lang="ts" module>
	import type { Perm } from '#lib/core/session.svelte.ts';
	/** What new people start with, as the Users list sends it. */
	export interface NewPeople {
		perms: Perm[];
		options: Perm[];
		to_change: number;
	}
</script>

<script lang="ts">
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { outsideWay } from '#lib/ui/sensitive.ts';
	import PermLine from './PermLine.svelte';
	import { tickPerm } from './perm-ticks.ts';

	// people is what the server holds; onsaved gets the saved list, onapplied runs after members were changed.
	let { people, permWord, isOwner, onsaved, onapplied }: { people: NewPeople; permWord: Record<Perm, string>; isOwner: boolean; onsaved: (next: NewPeople) => void; onapplied: () => void } = $props();

	let draft = $state<Perm[]>([]);
	let saving = $state(false);
	let applying = $state(false);
	let note = $state('');
	// The ticks start from, and return to, what the server holds.
	$effect.pre(() => {
		draft = [...people.perms];
	});
	const dirty = $derived(draft.length !== people.perms.length || draft.some((p) => !people.perms.includes(p)));

	function strongNote(e: unknown): string {
		if (!(e instanceof ApiError && e.status === 403)) return message(e);
		const way = outsideWay(session.s);
		return way ? t('ui.confirm.outsideAgain', { method: way }) : t('settings.signIn.signInToChange');
	}
	// 4K approval needs approval and Request 4K: tickPerm keeps them together.
	function tick(p: Perm, on: boolean) {
		draft = tickPerm(draft, p, on);
		note = '';
	}
	async function save() {
		saving = true;
		note = '';
		try {
			const r = await api.put<{ perms: Perm[]; to_change: number }>('/users/new-people', { perms: draft });
			onsaved({ ...people, perms: r.perms, to_change: r.to_change });
			toasts.push(t('settings.users.saved', { name: t('accounts.sso.newPeople') }), 'ok');
		} catch (e) {
			note = strongNote(e);
			toasts.push(t('settings.users.couldntSave'), 'fail', { body: note });
		} finally {
			saving = false;
		}
	}
	async function apply() {
		if (!(await ask(`${t('settings.logs.apply')}: ${people.perms.map((p) => permWord[p]).join(', ') || '-'} (${people.to_change})`, { yes: t('ui.confirm.confirm') }))) return;
		applying = true;
		note = '';
		try {
			await api.post<{ changed: number }>('/users/new-people/apply');
			toasts.push(t('settings.users.saved', { name: t('accounts.sso.newPeople') }), 'ok');
			onapplied();
		} catch (e) {
			note = strongNote(e);
			toasts.push(t('settings.users.couldntSave'), 'fail', { body: note });
		} finally {
			applying = false;
		}
	}
</script>

<SettingsCard id="new-people-card" title={t('accounts.sso.newPeople')}>
	<fieldset disabled={!isOwner}>
		<legend><h3>{t('settings.users.may')}</h3></legend>
		{#each people.options as p (p)}
			<PermLine perms={draft} {p} {permWord} testid="new-people-{p}" onchange={(on) => tick(p, on)} />
		{/each}
	</fieldset>
	{#if !isOwner}
		<p class="xs muted">{t('settings.signIn.onlyOwnerChange')}</p>
	{:else}
		<FormActions>
			{#snippet start()}<Button variant="secondary" type="button" data-testid="new-people-apply" disabled={dirty || applying || people.to_change === 0} onclick={apply}>{t('settings.logs.apply')} ({people.to_change})</Button>{/snippet}
			{#snippet primary()}<Button variant="primary" type="button" data-testid="new-people-save" disabled={!dirty || saving} onclick={save}>{t('settings.users.save')}</Button>{/snippet}
		</FormActions>
		{#if note}<p class="xs" role="alert">{note}</p>{/if}
	{/if}
</SettingsCard>

<style>
	fieldset {
		border: 0;
		padding: 0;
		margin: 0 0 var(--s-3);
	}
	legend {
		padding: 0;
	}
</style>
