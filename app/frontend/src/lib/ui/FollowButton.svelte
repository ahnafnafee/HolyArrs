<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Follow toggle for a title or artist, synced with the server.
	import ActionButton from './ActionButton.svelte';
	import { followLabel, followPath, setFollow, type FollowTarget } from './follow.ts';
	import { api, message } from '../core/api.ts';
	import { toasts } from '../core/toasts.svelte.ts';

	let { titleId, tmdb, kind }: { titleId?: number; tmdb?: string; kind: 'movie' | 'show' | 'artist' } = $props();

	let on = $state(false);
	let busy = $state(false);

	// A local title id wins; otherwise the tmdb id is used, and artists have no target.
	const target = $derived<FollowTarget | null>(titleId ? { titleId } : tmdb ? { tmdb, kind: kind === 'movie' ? 'movie' : 'show' } : null);

	// Another title starts off until its real state is in; a live update asks again for the same one, and the bell stays as it is until then.
	let shownFor = '';
	// Only the newest answer counts: not one asked for before another read or before the bell was pressed.
	let turn = 0;
	$effect(() => {
		const path = target ? followPath(target) : '';
		const mine = ++turn;
		if (path !== shownFor) on = false;
		shownFor = path;
		if (path) api.get<{ following: boolean }>(path).then((r) => mine === turn && (on = r.following), () => {});
	});

	async function flip() {
		busy = true;
		try {
			if (!target) return;
			const path = followPath(target);
			const now = await setFollow(api, target, !on);
			if (!target || followPath(target) !== path) return;
			on = now;
			turn++;
		} catch (err) {
			toasts.push(t('ui.followButton.couldntUpdate'), 'fail', { body: message(err) });
		} finally {
			busy = false;
		}
	}
</script>

<ActionButton icon={on ? 'bellOn' : 'bell'} label={followLabel(on)} pressed={on} {busy} onclick={flip} data-testid="follow" />
