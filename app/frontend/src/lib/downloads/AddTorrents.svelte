<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Add sheet: magnet or .torrent links, or dropped .torrent files, sent straight to the chosen Downloader with its category, folder and paused choice.
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { bytes } from '#lib/core/format.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { addWords, isTorrentFile, splitLinks, type AddOutcome } from './manage.ts';
	import { api, ApiError, message } from '../core/api.ts';
	import { toasts } from '../core/toasts.svelte.ts';

	type Client = { id: number; name: string; category: string };
	type TorrentFile = { index: number; name: string; size: number; priority: number };
	type Draft = { clientId: number; hashes: string[]; category: string };
	const folderKey = 'holyarrs:torrent-save-folder';
	let { open = $bindable(false), clients, ondone }: { open?: boolean; clients: Client[]; ondone?: () => void } = $props();

	let text = $state('');
	let files = $state<File[]>([]);
	let clientId = $state(0);
	let category = $state('');
	let savePath = $state('');
	let paused = $state(false);
	let busy = $state(false);
	let error = $state('');
	let over = $state(false);
	let picker = $state<HTMLInputElement>();
	let remember = $state(false);
	let draft = $state<Draft | null>(null);
	let reviewing = $state(false);
	let timedOut = $state(false);
	let reviewHash = $state('');
	let actualPath = $state('');
	let reviewFolder = $state('');
	let folderEdited = $state(false);
	let torrentFiles = $state<TorrentFile[]>([]);
	let picked = $state<Record<number, boolean>>({});
	let filter = $state('');
	let showCount = $state(200);
	let fileRequest: AbortController | undefined;
	let opening = 0;

	const selected = $derived(torrentFiles.filter((f) => picked[f.index]));
	const selectedBytes = $derived(selected.reduce((sum, f) => sum + f.size, 0));
	const matching = $derived(torrentFiles.filter((f) => f.name.toLowerCase().includes(filter.trim().toLowerCase())));
	const canReview = $derived(session.can('settings'));

	const parsed = $derived(splitLinks(text));
	const count = $derived(parsed.links.length + files.length);
	const client = $derived(clients.find((c) => c.id === clientId));

	// Starts clean on the first Downloader each time the sheet opens.
	let wasOpen = false;
	$effect(() => {
		if (open && !wasOpen) {
			text = '';
			files = [];
			error = '';
			paused = false;
			draft = null;
			torrentFiles = [];
			reviewHash = '';
			actualPath = '';
			reviewFolder = '';
			folderEdited = false;
			reviewing = false;
			timedOut = false;
			filter = '';
			showCount = 200;
			const saved = rememberedFolder();
			savePath = saved;
			remember = true;
			clientId = clients[0]?.id ?? 0;
			category = clients[0]?.category ?? '';
		}
		if (wasOpen && !open) {
			opening++;
			fileRequest?.abort();
		}
		wasOpen = open;
	});
	function rememberedFolder() {
		try { return localStorage.getItem(folderKey) ?? ''; }
		catch { return ''; }
	}
	function saveFolder(folder: string) {
		try {
			if (remember && folder.trim()) localStorage.setItem(folderKey, folder.trim());
			else localStorage.removeItem(folderKey);
		} catch {}
	}
	function pickClient(id: number) {
		clientId = id;
		category = clients.find((c) => c.id === id)?.category ?? '';
	}
	function addFiles(list: FileList | File[] | null | undefined) {
		const got = [...(list ?? [])];
		const ok = got.filter(isTorrentFile);
		if (ok.length < got.length) error = got.length - ok.length === 1 ? t('downloads.at.oneNot') : t('downloads.at.manyNot', { count: got.length - ok.length });
		else error = '';
		files = [...files, ...ok.filter((f) => !files.some((x) => x.name === f.name && x.size === f.size))];
	}
	function drop(e: DragEvent) {
		e.preventDefault();
		over = false;
		addFiles(e.dataTransfer?.files);
	}
	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy || draft) return;
		const review = canReview && count === 1 && !paused && (e.submitter as HTMLButtonElement | null)?.value !== 'quick';
		if (review && count !== 1) return;
		if (parsed.bad.length) {
			error = t('downloads.at.notLink', { link: parsed.bad[0] });
			return;
		}
		if (!count || !client) return;
		busy = true;
		error = '';
		const epoch = opening;
		try {
			const fd = new FormData();
			fd.set('links', parsed.links.join('\n'));
			fd.set('category', category.trim());
			fd.set('save_path', savePath.trim());
			fd.set('paused', String(paused));
			fd.set('review_files', String(review));
			for (const f of files) fd.append('torrents', f, f.name);
			const out = await api.request<AddOutcome>(`/downloaders/${client.id}/torrents`, { method: 'POST', raw: fd });
			const w = addWords(out);
			if (w.tone !== 'fail') saveFolder(savePath);
			if (review && out.review_hashes?.length) {
				ondone?.();
				if (epoch !== opening || !open) return;
				draft = { clientId: client.id, hashes: out.review_hashes, category: category.trim() || client.category };
				actualPath = reviewFolder = savePath.trim();
				void waitForFiles(draft);
				return;
			}
			if (epoch !== opening || !open) {
				ondone?.();
				return;
			}
			toasts.push(w.text, w.tone === 'ok' ? 'ok' : w.tone === 'fail' ? 'fail' : 'info', { body: w.body });
			if (w.tone !== 'fail') {
				if (review && out.duplicates) error = t('downloads.at.reviewDuplicate');
				else open = false;
				ondone?.();
			} else error = w.text;
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	function itemURL(clientId: number, hash: string) {
		return `/downloaders/${clientId}/items/${hash}`;
	}

	async function waitForFiles(item: Draft) {
		const request = new AbortController();
		fileRequest?.abort();
		fileRequest = request;
		reviewing = true;
		timedOut = false;
		error = '';
		try {
			const end = Date.now() + 90_000;
			while (!request.signal.aborted && Date.now() < end) {
				const results = await Promise.all(item.hashes.map(async (hash) => {
					try {
						const result = await api.get<{ files: TorrentFile[] }>(itemURL(item.clientId, hash) + '/files', request.signal);
						return { hash, files: result.files };
					} catch (err) {
						if (err instanceof ApiError && err.status !== 404) throw err;
						return { hash, files: [] };
					}
				}));
				if (request.signal.aborted) return;
				const found = results.find((result) => result.files?.length);
				if (found) {
					torrentFiles = found.files;
					picked = Object.fromEntries(found.files.map((f) => [f.index, f.priority > 0]));
					reviewHash = found.hash;
					void api.get<{ torrent?: { save_path?: string; host_save_path?: string } }>(itemURL(item.clientId, found.hash) + '/detail', request.signal)
						.then((d) => {
							if (request.signal.aborted || busy || folderEdited) return;
							actualPath = reviewFolder = d.torrent?.host_save_path || d.torrent?.save_path || actualPath;
						})
						.catch(() => {});
					return;
				}
				await new Promise<void>((resolve) => setTimeout(resolve, 2000));
			}
			if (!request.signal.aborted) timedOut = true;
		} catch (err) {
			if (!request.signal.aborted) error = message(err);
		} finally {
			if (fileRequest === request) reviewing = false;
		}
	}

	function markMatching(on: boolean) {
		for (const file of matching) picked[file.index] = on;
	}

	async function updateReviewFolder() {
		if (!draft || !reviewHash || !folderEdited) return;
		const folder = reviewFolder.trim();
		if (!folder) throw new Error(t('downloads.at.enterFolder'));
		if (folder !== actualPath) {
			const result = await api.post<{ folder: string; host_folder?: string }>(`/downloaders/${draft.clientId}/location`, {
				hashes: [reviewHash], category: draft.category, folder
			});
			actualPath = result.host_folder || result.folder;
		}
		reviewFolder = actualPath;
		folderEdited = false;
		saveFolder(actualPath);
	}

	async function applyReviewFolder() {
		if (busy || !folderEdited) return;
		error = '';
		busy = true;
		try {
			await updateReviewFolder();
			toasts.push(t('downloads.at.folderSaved'), 'ok');
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	async function startSelected() {
		if (busy || !draft || !reviewHash || !selected.length) return;
		busy = true;
		error = '';
		const base = itemURL(draft.clientId, reviewHash);
		try {
			await updateReviewFolder();
			// Apply both groups so retrying after a partial update restores the
			// current selection before the torrent is started.
			for (const priority of [0, 1]) {
				const indexes = torrentFiles.filter((f) => Boolean(picked[f.index]) === Boolean(priority)).map((f) => f.index);
				for (let i = 0; i < indexes.length; i += 10000) {
					await api.put(base + '/files', { indexes: indexes.slice(i, i + 10000), priority });
				}
			}
			await api.post(base + '/resume');
			toasts.push(t('downloads.at.started'), 'ok');
			open = false;
			ondone?.();
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}
</script>

<Sheet bind:open title={t(draft ? 'downloads.at.reviewTitle' : 'downloads.at.title')} size="md">
	{#if draft}
		<div class="af" data-testid="dl-add-review">
			<div class="destination">
				<div class="folder-row">
					<label class="fl">
						<span class="lb">{t('downloads.at.saveIn')}</span>
						<input type="text" dir="ltr" bind:value={reviewFolder} oninput={() => (folderEdited = true)} placeholder={t('downloads.at.defaultFolder')} disabled={busy || !reviewHash} spellcheck="false" data-testid="dl-review-path" />
					</label>
					<Button variant="plain" onclick={applyReviewFolder} disabled={busy || !folderEdited || !reviewFolder.trim()}>{t('downloads.at.applyFolder')}</Button>
				</div>
				<label class="ck"><input type="checkbox" checked={remember} disabled={busy} onchange={(e) => { remember = e.currentTarget.checked; saveFolder(actualPath); }} /><span>{t('downloads.at.rememberFolder')}</span></label>
			</div>
			{#if reviewing}
				<p class="note" role="status">{t('downloads.at.waitFiles')}</p>
			{:else if torrentFiles.length}
				<div class="selection">
					<p class="note" aria-live="polite">{t('downloads.at.selected', { count: selected.length, total: torrentFiles.length, size: bytes(selectedBytes) })}</p>
					<div class="selection-tools">
						<input type="search" bind:value={filter} oninput={() => (showCount = 200)} aria-label={t('downloads.at.filterFiles')} placeholder={t('downloads.at.filterFiles')} />
						<Button variant="plain" size="sm" onclick={() => markMatching(true)} disabled={busy || !matching.length}>{t(filter.trim() ? 'downloads.at.selectMatches' : 'downloads.at.selectAllFiles')}</Button>
						<Button variant="plain" size="sm" onclick={() => markMatching(false)} disabled={busy || !matching.length}>{t(filter.trim() ? 'downloads.at.clearMatches' : 'downloads.at.clearFiles')}</Button>
					</div>
					<ul class="review-files">
						{#each matching.slice(0, showCount) as file (file.index)}
							<li>
								<label class="file-choice">
									<input type="checkbox" bind:checked={picked[file.index]} disabled={busy} />
									<span class="file-path" dir="auto">{file.name}</span>
									<span class="file-size">{bytes(file.size)}</span>
								</label>
							</li>
						{/each}
					</ul>
					{#if !matching.length}<p class="note">{t('downloads.at.noMatchingFiles')}</p>{/if}
					{#if matching.length > showCount}<Button variant="plain" onclick={() => (showCount += 200)}>{t('downloads.at.moreFiles')}</Button>{/if}
				</div>
			{:else if timedOut}
				<p class="note" role="status">{t('downloads.at.waitTimeout')}</p>
			{/if}
			{#if error}<p class="err" role="alert">{error}</p>{/if}
		</div>
	{:else}
	<form id="add-form" class="af" onsubmit={submit} data-testid="dl-add-form">
		<label class="fl">
			<span class="lb">{t('downloads.at.links')}</span>
			<textarea rows="4" bind:value={text} placeholder={t('downloads.at.linksPh')} spellcheck="false" data-testid="dl-add-links"></textarea>
		</label>
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div class="drop" class:over ondragover={(e) => { e.preventDefault(); over = true; }} ondragleave={() => (over = false)} ondrop={drop} data-testid="dl-add-drop">
			<p>{t('downloads.at.drop1')} <button type="button" class="lk" onclick={() => picker?.click()}>{t('downloads.at.choose')}</button></p>
			<input bind:this={picker} type="file" accept=".torrent,application/x-bittorrent" multiple hidden onchange={(e) => { addFiles(e.currentTarget.files); e.currentTarget.value = ''; }} data-testid="dl-add-file" />
			{#if files.length}
				<ul class="fs">
					{#each files as f, i (f.name + f.size)}
						<li><span class="fn" title={f.name}>{f.name}</span><button type="button" class="lk" aria-label={t('downloads.at.removeFile', { name: f.name })} onclick={() => (files = files.filter((_, j) => j !== i))}>{t('downloads.at.remove')}</button></li>
					{/each}
				</ul>
			{/if}
		</div>
		<div class="row2">
			<label class="fl">
				<span class="lb">{t('downloads.at.downloader')}</span>
				<select value={clientId} onchange={(e) => pickClient(Number(e.currentTarget.value))} data-testid="dl-add-client">
					{#each clients as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
				</select>
			</label>
			<label class="fl">
				<span class="lb">{t('downloads.at.category')}</span>
				<input type="text" bind:value={category} placeholder={t('downloads.at.none')} data-testid="dl-add-category" />
			</label>
		</div>
		<label class="fl">
			<span class="lb">{t('downloads.at.saveIn')} <span class="opt">{t('downloads.at.optional')}</span></span>
			<input type="text" dir="ltr" bind:value={savePath} placeholder={t('downloads.at.savePh')} spellcheck="false" data-testid="dl-add-path" />
		</label>
		<label class="ck"><input type="checkbox" bind:checked={remember} disabled={!savePath.trim()} /><span>{t('downloads.at.rememberFolder')}</span></label>
		<label class="ck"><input type="checkbox" bind:checked={paused} data-testid="dl-add-paused" /><span>{t('downloads.at.paused')}</span></label>
		{#if error}<p class="err" role="alert">{error}</p>{/if}
	</form>
	{/if}
	{#snippet footer()}
		{#if draft}
			<Button variant="plain" onclick={() => (open = false)} disabled={busy}>{t('downloads.at.leaveStopped')}</Button>
			{#if !reviewing && !torrentFiles.length}
				<Button variant="primary" onclick={() => draft && void waitForFiles(draft)}>{t('downloads.at.checkAgain')}</Button>
			{:else}
				<Button variant="primary" onclick={startSelected} {busy} disabled={busy || reviewing || !selected.length} data-testid="dl-start-selected">{t('downloads.at.startDownload')}</Button>
			{/if}
		{:else}
			<Button variant="plain" onclick={() => (open = false)}>{t('downloads.sel.cancel')}</Button>
			{#if canReview && count === 1 && !paused}
				<Button variant="primary" type="submit" form="add-form" {busy} disabled={busy || !client} data-testid="dl-add-review-submit">{t('downloads.at.reviewFiles')}</Button>
			{/if}
			<Button variant={canReview && count === 1 && !paused ? 'plain' : 'primary'} type="submit" form="add-form" value="quick" {busy} disabled={busy || !count || !client} data-testid="dl-add-submit">{count > 1 ? t('downloads.at.addN', { count }) : t(canReview && !paused ? 'downloads.at.addAllFiles' : 'downloads.at.add')}</Button>
		{/if}
	{/snippet}
</Sheet>

<style>
	.af { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
	.fl { display: flex; flex-direction: column; gap: 6px; min-width: 0; flex: 1 1 160px; }
	.lb { font: var(--t-subhead); color: var(--text-muted); }
	.opt { opacity: 0.75; }
	textarea, input[type='text'], input[type='search'], select { width: 100%; box-sizing: border-box; min-height: 44px; padding: 10px 12px; border-radius: var(--r-btn); border: 1px solid var(--line-strong); background: var(--surface-2); color: var(--text); font: var(--t-callout); }
	textarea { resize: vertical; font-family: var(--font-mono); font-size: 13px; }
	textarea:focus-visible, input:focus-visible, select:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.row2 { display: flex; flex-wrap: wrap; gap: 12px; }
	.drop { border: 1px dashed var(--line-strong); border-radius: var(--r-card); padding: 14px; color: var(--text-muted); font: var(--t-callout); text-align: center; transition: background-color 160ms var(--ease-out), border-color 160ms var(--ease-out); }
	.drop.over { border-color: color-mix(in srgb, var(--text) 35%, transparent); background: color-mix(in srgb, var(--text) 10%, transparent); }
	.drop p { margin: 0; }
	.fs { list-style: none; margin: 10px 0 0; padding: 0; display: flex; flex-direction: column; gap: 6px; text-align: left; }
	.fs li { display: flex; align-items: center; justify-content: space-between; gap: 10px; min-width: 0; color: var(--text); }
	.fn { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
	.lk { background: none; border: 0; padding: 0; color: var(--accent-text); font: inherit; font-weight: 500; cursor: pointer; min-height: 24px; }
	.lk:focus-visible { outline: none; box-shadow: var(--focus-ring); border-radius: calc(4px * var(--radius-scale, 1)); }
	.ck { display: flex; gap: 10px; align-items: center; font: var(--t-callout); cursor: pointer; }
	.ck input { width: 20px; height: 20px; accent-color: var(--accent); }
	.destination { display: grid; gap: 8px; }
	.folder-row { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 8px; }
	.note { margin: 0; color: var(--text-muted); font: var(--t-callout); }
	.selection { display: grid; gap: 10px; }
	.selection-tools { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
	.selection-tools input { flex: 1 1 170px; min-width: 0; }
	.review-files { list-style: none; margin: 0; padding: 0; max-height: 38vh; overflow-y: auto; border-block: 1px solid var(--line-strong); }
	.review-files li + li { border-top: 1px solid var(--line); }
	.file-choice { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 10px; align-items: center; padding: 8px 5px; min-height: 36px; cursor: pointer; }
	.file-choice input { width: 18px; height: 18px; accent-color: var(--accent); }
	.file-path { overflow-wrap: anywhere; font: var(--t-callout); }
	.file-size { color: var(--text-muted); white-space: nowrap; font: var(--t-caption); }
	.err { color: var(--fail-text); font: var(--t-callout); margin: 0; }
</style>
