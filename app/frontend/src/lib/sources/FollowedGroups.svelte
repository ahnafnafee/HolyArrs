<script lang="ts">
	// Followed release groups (#1623): follow a group by name, then see each new release from it that the feed check read, with Add and Download.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { api, ApiError } from '#lib/core/api.ts';
	import { ago, bytes, dateTime } from '#lib/core/format.ts';
	import { to } from '#lib/core/paths.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { addPath, type FollowedGroup, type GroupRelease } from './groups.ts';

	// part: the whole page, only the follow form and list (Settings), or only the release feed (History tab).
	let { part = 'all' }: { part?: 'all' | 'manage' | 'feed' } = $props();
	let groups = $state<FollowedGroup[]>([]);
	let releases = $state<GroupRelease[]>([]);
	let only = $state<number | null>(null);
	let name = $state('');
	let busy = $state(false);
	let sending = $state<number | null>(null);
	// A release whose Source is at its pick limit is sent on a second click, as in Choose a release.
	let confirm = $state<{ id: number; why: string } | null>(null);
	let loaded = $state(false);
	let failed = $state('');
	const shown = $derived(only === null ? releases : releases.filter((r) => r.group_id === only));

	const msg = (e: unknown) => serverWords(e instanceof Error ? e.message : String(e));

	async function load() {
		try {
			[groups, releases] = await Promise.all([api.get<FollowedGroup[]>('/followed-groups'), api.get<GroupRelease[]>('/followed-groups/releases')]);
			failed = '';
		} catch (e) {
			failed = msg(e);
		}
		loaded = true;
	}
	onMount(() => void load());

	async function follow(ev: SubmitEvent) {
		ev.preventDefault();
		if (!name.trim() || busy) return;
		busy = true;
		try {
			await api.post('/followed-groups', { name: name.trim() });
			name = '';
			await load();
		} catch (e) {
			toasts.push(msg(e), 'fail');
		}
		busy = false;
	}

	async function unfollow(g: FollowedGroup) {
		try {
			await api.del(`/followed-groups/${g.id}`);
			if (only === g.id) only = null;
			await load();
		} catch (e) {
			toasts.push(msg(e), 'fail');
		}
	}

	async function setAuto(g: FollowedGroup, on: boolean) {
		try {
			await api.put(`/followed-groups/${g.id}`, { auto_download: on });
			g.auto_download = on;
		} catch (e) {
			toasts.push(msg(e), 'fail');
		}
	}

	async function download(r: GroupRelease) {
		sending = r.id;
		try {
			const a = await api.post<{ downloader: string }>(`/followed-groups/releases/${r.id}/download`, { force: confirm?.id === r.id });
			confirm = null;
			r.sent_at = new Date().toISOString();
			r.waits_until = undefined;
			toasts.push(t('sources.groups.sentTo', { name: a.downloader }), 'ok');
		} catch (e) {
			if (e instanceof ApiError && e.status === 409 && e.body.needs_force) confirm = { id: r.id, why: ((e.body.reasons as string[] | undefined) ?? []).map(serverWords).join('; ') };
			else toasts.push(msg(e), 'fail');
		}
		sending = null;
	}
</script>

{#if part === 'all'}<PageHeader title={t('sources.groups.title')} subtitle={t('sources.groups.subtitle')} />{/if}

{#if part !== 'feed'}
<form class="follow" onsubmit={follow}>
	<input type="text" class="input" bind:value={name} maxlength="100" placeholder={t('sources.groups.placeholder')} aria-label={t('sources.groups.placeholder')} data-testid="group-name" />
	<Button variant="primary" type="submit" icon="plus" busy={busy} disabled={!name.trim()}>{t('sources.groups.follow')}</Button>
</form>
{/if}

{#if loaded && failed}
	<LoadError hasData={false} message={failed} onretry={load} />
{:else if loaded}
	{#if part === 'feed'}
		{#if groups.length > 1}
			<ul class="groups">
				{#each groups as g (g.id)}
					<li><Chip label={g.name} count={g.releases} selected={only === g.id} onclick={() => (only = only === g.id ? null : g.id)} /></li>
				{/each}
			</ul>
		{/if}
	{:else if groups.length === 0}
		<p class="none">{t('sources.groups.none')}</p>
	{:else}
		<ul class="groups" data-testid="groups">
			{#each groups as g (g.id)}
				<li>
					<Chip label={g.name} count={g.releases} selected={only === g.id} onclick={() => (only = only === g.id ? null : g.id)} onremove={() => unfollow(g)} />
					<label class="auto"><input type="checkbox" role="switch" checked={g.auto_download} onchange={(e) => setAuto(g, e.currentTarget.checked)} /><span>{t('sources.groups.auto')}</span></label>
				</li>
			{/each}
		</ul>
	{/if}

	{#if part === 'manage'}
		<!-- the feed lives on History -->
	{:else if shown.length === 0}
		<EmptyState icon="download" title={t('sources.groups.emptyTitle')} text={t('sources.groups.emptyText')} />
	{:else}
		<ul class="rels" data-testid="group-releases">
			{#each shown as r (r.id)}
				{@const add = addPath(r)}
				<li>
					<div class="main">
						<span class="name">{r.name}</span>
						<span class="meta">
							<span>{r.group}</span>
							{#if r.size > 0}<span>{bytes(r.size)}</span>{/if}
							{#if r.seeders != null}<span>{t('sources.groups.seeders', { n: r.seeders })}</span>{/if}
							{#if r.source}<span>{r.source}</span>{/if}
							<span>{ago(r.published_at ?? r.seen_at)}</span>
						</span>
						{#if r.title_name}<span class="lib">{t('sources.groups.inLibrary', { name: r.title_name })}</span>{/if}
						{#if r.waits_until && confirm?.id !== r.id}<span class="over" data-testid="group-waits">{t('sources.groups.waits', { date: dateTime(r.waits_until) })}</span>{/if}
						{#if confirm?.id === r.id}<span class="over" role="alert" data-testid="group-over-limit">{confirm.why}</span>{/if}
					</div>
					<div class="acts">
						{#if r.title_id}
							<Button size="sm" href={to(`/library/${r.title_id}`)}>{r.title_name}</Button>
						{:else if add}
							<Button size="sm" icon="plus" href={to(add)}>{t('sources.groups.add')}</Button>
						{/if}
						<Button size="sm" variant={r.sent_at ? 'plain' : 'secondary'} icon={r.sent_at ? 'check' : 'download'} busy={sending === r.id} onclick={() => download(r)}>{confirm?.id === r.id ? t('mediafiles.releaseSheet.pickAnyway') : r.sent_at ? t('sources.groups.sent') : t('sources.groups.download')}</Button>
					</div>
				</li>
			{/each}
		</ul>
	{/if}
{/if}

<style>
	.follow { display: flex; gap: 8px; margin-bottom: 16px; max-width: 520px; }
	.follow input { flex: 1; min-width: 0; }
	.none { color: var(--text-muted); margin-bottom: 16px; }
	.groups { list-style: none; display: flex; flex-wrap: wrap; gap: 8px 16px; margin-bottom: 24px; }
	.groups li { display: flex; align-items: center; gap: 8px; }
	.auto { display: inline-flex; align-items: center; gap: 6px; font: var(--t-footnote); color: var(--text-muted); }
	.rels { list-style: none; display: flex; flex-direction: column; }
	.rels li { display: flex; align-items: center; gap: 12px; padding: 12px 0; border-bottom: 1px solid var(--line); }
	.main { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
	.name { font: var(--t-body); overflow-wrap: anywhere; }
	.meta { display: flex; flex-wrap: wrap; gap: 4px 12px; font: var(--t-footnote); color: var(--text-muted); }
	.over { font: var(--t-footnote); color: var(--wait-text); }
	.lib { font: var(--t-footnote); color: var(--ok-text); }
	.acts { display: flex; gap: 8px; flex-shrink: 0; }
	/* Phones: the buttons go under the name. */
	@media (max-width: 767px) {
		.rels li { flex-direction: column; align-items: stretch; }
		.acts { justify-content: flex-end; flex-wrap: wrap; }
	}
</style>
