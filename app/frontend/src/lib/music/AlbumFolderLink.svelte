<script lang="ts">
	// Links one folder of the artist's folder to an album by hand:
	// pick a folder, see the track each file would take, then link.
	import Sheet from '#lib/ui/Sheet.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { api, message } from '#lib/core/api.ts';
	import { untrack } from 'svelte';

	type FileRow = { path: string; size: number; track?: string; why?: string };
	type Link = { folder: string; files: number; linked: number; unknown?: string[]; dry_run?: boolean; preview?: FileRow[]; folders?: string[] };

	let { albumId, name, ondone, onclose }: { albumId: number; name: string; ondone?: () => void; onclose?: () => void } = $props();
	let open = $state(true);

	let folders = $state<string[] | null>(null);
	let folder = $state('');
	let preview = $state<Link | null>(null);
	let result = $state<Link | null>(null);
	let busy = $state(false);
	let err = $state('');

	const put = async (body: Record<string, unknown>) => (await api.put<{ folder: Link }>(`/albums/${albumId}`, body)).folder;
	const step = async (fn: () => Promise<void>) => {
		busy = true;
		err = '';
		try {
			await fn();
		} catch (e) {
			err = message(e);
		} finally {
			busy = false;
		}
	};

	$effect(() => {
		untrack(() => void step(async () => { folders = (await put({ folder: '', dry_run: true })).folders ?? []; }));
	});

	const look = (f: string) => step(async () => { folder = f; preview = await put({ folder: f, dry_run: true }); });
	const link = () => step(async () => { result = await put({ folder }); ondone?.(); });
	const file = (p: string) => p.split('/').pop() ?? p;
</script>

<Sheet bind:open {onclose} title={t('music.linkAFolder')} description={name} size="md">
	<div class="lf" data-testid="link-folder">
		{#if result}
			<div class="lf-done" role="status">
				<p><span class="dot have" aria-hidden="true"></span><b>{result.linked}</b> {t('music.linkedCount')}</p>
				<p><span class="dot" aria-hidden="true"></span><b>{result.unknown?.length ?? 0}</b> {t('music.notMatchedCount')}</p>
			</div>
			<div class="lf-acts"><button type="button" class="lf-btn primary" onclick={() => (open = false)}>{t('music.linkDone')}</button></div>
		{:else if preview}
			<p class="lf-hint">{t('music.linkFolderHint', { folder })}</p>
			<ul class="lf-rows" data-testid="link-preview">
				{#each preview.preview ?? [] as r (r.path)}
					<li class:miss={!r.track}>
						<span class="lf-file" title={r.path}>{file(r.path)}</span>
						<Icon name={r.track ? 'chevronRight' : 'x'} size={14} />
						<span class="lf-track">{r.track ?? serverWords(r.why) ?? t('music.noTrack')}</span>
					</li>
				{:else}<li class="miss">{t('music.noAudioHere')}</li>{/each}
			</ul>
			<div class="lf-acts">
				<button type="button" class="lf-btn" disabled={busy} onclick={() => (preview = null)}>{t('music.otherFolder')}</button>
				<button type="button" class="lf-btn primary" disabled={busy || !preview.linked} onclick={link}>{preview.linked === 1 ? t('music.link1File') : t('music.linkNFiles', { n: preview.linked })}</button>
			</div>
		{:else}
			<p class="lf-hint">{t('music.pickTheFolder')}</p>
			<div class="lf-list">
				{#if folders === null}
					{#each [0, 1, 2] as i (i)}<span class="lf-skel"></span>{/each}
				{:else}
					{#each folders as f (f)}
						<button type="button" class="lf-folder" disabled={busy} onclick={() => look(f)}><Icon name="folder" size={16} /><span>{f}</span><Icon name="chevronRight" size={15} /></button>
					{:else}<p class="lf-hint">{t('music.noFoldersInside')}</p>{/each}
				{/if}
			</div>
		{/if}
		{#if err}<p class="lf-err" role="alert">{err}</p>{/if}
	</div>
</Sheet>

<style>
	.lf { display: grid; gap: var(--s-3); }
	.lf-hint { margin: 0; color: var(--text-muted); font: 500 14px/1.4 var(--font-ui); }
	.lf-list { display: grid; gap: var(--s-2); }
	.lf-folder { display: flex; align-items: center; gap: var(--s-2); min-height: var(--tap); padding: 0 var(--s-3); border: 0; border-radius: var(--r-card); background: var(--surface-2); color: var(--text); font: 600 14px/1.2 var(--font-ui); text-align: left; cursor: pointer; }
	.lf-folder span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.lf-skel { height: var(--tap); border-radius: var(--r-card); background: var(--surface-2); }
	.lf-rows { display: grid; gap: 1px; margin: 0; padding: 0; list-style: none; border-radius: var(--r-card); overflow: hidden; background: color-mix(in srgb, var(--text) 8%, transparent); }
	.lf-rows li { display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); align-items: center; gap: var(--s-2); min-height: 44px; padding: var(--s-2) var(--s-3); background: var(--surface-2); font: 500 13.5px/1.3 var(--font-ui); }
	.lf-rows li.miss { color: var(--text-muted); }
	.lf-file, .lf-track { min-width: 0; overflow-wrap: anywhere; }
	.lf-acts { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--s-2); }
	.lf-btn { display: inline-flex; align-items: center; height: 40px; padding: 0 18px; border: 0; border-radius: var(--r-pill); background: color-mix(in srgb, var(--text) 8%, transparent); color: var(--text); font: 600 14px/1 var(--font-ui); cursor: pointer; }
	.lf-btn.primary { background: var(--text); color: var(--bg); }
	.lf-btn:disabled { opacity: .5; cursor: default; }
	.lf-done { display: grid; gap: var(--s-2); padding: var(--s-3); border-radius: var(--r-card); background: var(--surface-2); }
	.lf-done p { display: flex; align-items: center; gap: var(--s-2); margin: 0; font: 500 15px/1.3 var(--font-ui); }
	.dot { flex: none; width: 9px; height: 9px; border-radius: calc(99px * var(--radius-scale, 1)); background: var(--text-muted); }
	.dot.have { background: var(--ok); }
	.lf-err { margin: 0; color: var(--fail); font: 500 14px/1.4 var(--font-ui); }
	@media (max-width: 560px) {
		.lf-rows li { grid-template-columns: 1fr; gap: 2px; }
		.lf-rows li :global(svg) { display: none; }
		.lf-track { color: var(--text-muted); }
		.lf-acts .lf-btn { flex: 1; justify-content: center; }
	}
</style>
