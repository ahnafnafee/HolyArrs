import { type MenuItem } from '#lib/ui/Menu.svelte';
import type { HeldBetter } from '#lib/mediafiles/index.ts';
import { ShowVersions } from '#lib/shows/index.ts';
import { fileGone, fileHere, keepWords, leftInDownloader, qualityBadges } from '#lib/mediafiles/index.ts';
import { MovieVersions } from '#lib/movies/index.ts';
import { tick } from 'svelte';
import { pickTab, readTab, visibleTabs, type TitleTab, type TitleTabItem } from '#lib/ui/title-tabs.ts';
import { to } from '#lib/core/paths.ts';
import { api, message } from '#lib/core/api.ts';
import { session } from '#lib/core/session.svelte.ts';
import { views } from '#lib/core/views.svelte.ts';
import { toasts } from '#lib/core/toasts.svelte.ts';
import type { EventRecord, TitleView } from '#lib/core/types.ts';
import { live } from '#lib/core/live.svelte.ts';
import { date } from '#lib/core/format.ts';
import { emptySearchKey, showOwnedWords } from './title-library-words.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';

export type OwnedTitle = ReturnType<typeof createOwnedTitle>;

export function createOwnedTitle() {
		const manage = $derived(session.can('manage_library'));
		// An owned title's library record (files, versions, status), shown on this same page.
		let owned = $state<TitleView | null>(null);
		let ownedEvents = $state<EventRecord[]>([]);
		let ownedFor = 0;
		// Held Releases that would replace a file, and their sheet.
		let held = $state<HeldBetter[]>([]);
		let heldOpen = $state(false);
		// Bumped when files were matched, undone, rescanned or renamed: changes the season counts may not show (a replaced file, a new name).
		let episodesRev = $state(0);
		async function loadOwned(id: number, filesChanged = false) {
			ownedFor = id;
			try {
				// Both asks go out together, in one round trip.
				const events = api.get<{ events?: typeof ownedEvents }>(`/events?title=${id}&limit=30`).catch(() => ({ events: [] }));
				owned = await api.get<TitleView>(`/titles/${id}`);
				// Same tick as the new record, so the Library tab reloads each season once.
				if (filesChanged) episodesRev++;
				ownedEvents = (await events).events ?? [];
				const better = manage && (owned.kind === 'movie' || owned.kind === 'show') ? await api.get<{ held?: HeldBetter[] }>(`/titles/${id}/held-better`).catch(() => null) : { held: [] };
				// A failed ask keeps the button of the same title only.
				if (better) held = better.held ?? [];
				else if (held.some((h) => h.release.title_id !== id)) held = [];
				ownedFailed = false;
			} catch {
				// A failed live refresh keeps what is shown; a first load says so, with Retry.
				if (owned?.id !== id) {
					owned = null;
					ownedFailed = true;
				}
			}
		}
		let ownedFailed = $state(false);
		// The tab a title opens on: the one in the address (links from the Library always carry one), else the person's choice for titles opened from other pages.
		const otherDefault = (): 'overview' | 'library' => (views.get('title.open') === 'library' ? 'library' : 'overview');
		const askedTab = typeof location === 'undefined' ? null : new URLSearchParams(location.search).get('tab');
		// Four tabs: the address names one only if this person may see it (History and Settings are for people who manage the library).
		let ownTab = $state<TitleTab>(pickTab(typeof location === 'undefined' ? null : readTab(location.search), visibleTabs(true, session.can('manage_library')), otherDefault()));
		// Opened on the Library tab by that choice (no tab in the address): the page scrolls to it as a Library link does.
		const landOnOpen = askedTab === null && ownTab === 'library';
		// A question to ask before leaving the Library tab (the show switch's remembered partly kept
		// selection); it answers whether to go.
		let leaveLibrary: (() => Promise<boolean>) | null = null;
		function guardTab(fn: (() => Promise<boolean>) | null) {
			leaveLibrary = fn;
		}
		// The TitleTabs row writes the open tab to the address (?tab=), so reload and Back land on the same tab.
		function setTab(v: TitleTab) {
			if (!visibleTabs(true, manage).includes(v)) return;
			// The remembered selection lasts while any of the three owned tabs is open (the panes stay mounted): only Overview leaves it.
			const ask = ownTab !== 'overview' && v === 'overview' ? leaveLibrary : null;
			if (ask) return void ask().then((go) => go && (ownTab = v));
			ownTab = v;
		}
		// The tabs of an owned title: Overview (this page), Library (status, seasons and episodes, files), History and Settings (people who manage the library).
		const ownTabs = $derived.by((): TitleTabItem[] => {
			const o = owned;
			if (!o) return [];
			const words: Record<TitleTab, string> = { overview: t('discover.titleOwned.overview'), library: t('discover.titleOwned.library'), history: t('discover.titleLibrary.history'), settings: t('discover.titleOwned.settings') };
			const failedN = o.show ? (o.show.failed ?? 0) : (o.slots ?? []).filter((x) => x.state === 'failed').length || (ownState.kind === 'failed' ? 1 : 0);
			return visibleTabs(true, manage).map((v) => ({ v, label: words[v], alert: v === 'history' && failedN > 0 ? t('discover.titleOwned.failedCount', { n: failedN }) : undefined }));
		});
		// Pick a release for the whole title, one season or one episode.
		let pickScope = $state<{ label: string; query: string; body: Record<string, unknown> } | null>(null);
		function openPick(scope: { label: string; query: string; body: Record<string, unknown> } | null) {
			pickScope = scope;
			pickOpen = true;
		}
		let busyAction = $state('');
		const ownFiles = $derived((owned?.slots ?? []).filter((x) => x.file));
		const ownBadges = $derived(qualityBadges(owned?.show_files ?? (ownFiles.some(fileHere) ? ownFiles.filter(fileHere) : ownFiles).map((x) => x.file)));
		const ownDownload = $derived((owned?.slots ?? []).find((x) => x.download?.active || x.state === 'downloading' || x.state === 'importing'));
		const ownFailed = $derived((owned?.slots ?? []).some((x) => x.state === 'failed') || (owned?.show?.failed ?? 0) > 0);
		// One state for the hero button and the status line: have, downloading, failed, missing.
		const ownState = $derived.by((): { kind: 'have' | 'downloading' | 'failed' | 'missing'; label: string; reason?: string; gone?: boolean; guarded?: boolean } => {
			const o = owned;
			if (!o) return { kind: 'missing', label: '' };
			if (o.show) {
				const sh = o.show;
				if ((sh.downloading ?? 0) > 0) return { kind: 'downloading', label: sh.downloading === 1 ? t('discover.titleOwned.downloadingEpisodeOne') : t('discover.titleOwned.downloadingEpisodeOther', { n: sh.downloading ?? 0 }) };
				if ((sh.failed ?? 0) > 0) return { kind: 'failed', label: t('discover.titleOwned.failedCount', { n: sh.failed ?? 0 }) };
				return showOwnedWords(sh);
			}
			if (ownDownload) return { kind: 'downloading', label: ownDownload.download ? t('discover.titleOwned.downloadingPercent', { percent: Math.floor(Math.min(Math.max(ownDownload.download.progress, 0), 1) * 100) }) : t('discover.titleOwned.downloading') };
			if (ownFiles.some(fileHere)) return { kind: 'have', label: t('discover.titleOwned.inLibrary') };
			// Finished in hands-off mode: the file stays in the Downloader.
			if ((o.slots ?? []).some(leftInDownloader)) return { kind: 'have', label: t('discover.titleOwned.downloaded') };
			// A copy that is stuck or waits on a person says so, with the server's reason: never "Not downloaded yet".
			const stuck = (o.slots ?? []).find((x) => x.state === 'stalled' || x.state === 'needs_a_decision' || x.state === 'rejected');
			if (stuck) return { kind: 'failed', label: serverWords(stuck.state_label), reason: serverWords(stuck.reason) || undefined };
			const failedSlot = (o.slots ?? []).find((x) => x.state === 'failed' && x.reason);
			if (failedSlot) return { kind: 'failed', label: t('discover.titleOwned.downloadFailed'), reason: serverWords(failedSlot.reason) };
			if (ownFailed) return { kind: 'failed', label: t('discover.titleOwned.downloadFailed') };
			// Its file was deleted from disk; a protected copy is never looked for again.
			const goneFiles = ownFiles.filter(fileGone);
			if (goneFiles.length) return { kind: 'missing', label: t('mediafiles.state.missingFile'), gone: true, guarded: goneFiles.every((x) => x.file?.Protected) };
			// A new copy is looked for in place of a file that is gone.
			const trying = ownFiles.find((x) => x.state === 'searching' || x.state === 'chosen');
			// A found release that waits (a delay, an indexer's pick limit) says why.
			const held = (o.slots ?? []).find((x) => x.state === 'held' && x.reason);
			return { kind: 'missing', label: trying ? serverWords(trying.state_label) : t('discover.titleOwned.notDownloaded'), reason: held ? serverWords(held.reason) : undefined };
		});
		async function ownRun(what: 'search' | 'refresh' | 'keep') {
			const o = owned;
			if (!o) return;
			busyAction = what;
			try {
				if (what === 'search') {
					const none = emptySearchKey(await api.post(`/titles/${o.id}/search`, {}), o);
					if (none) toasts.push(t(none), 'info');
					else toasts.push(t('discover.titleOwned.searchingFor', { name: o.name }), 'info', { href: `/library/${o.id}` });
				} else if (what === 'refresh') {
					await api.post(`/titles/${o.id}/refresh`);
					toasts.push(t('discover.titleOwned.refreshing', { name: o.name }), 'info', { body: t('discover.titleOwned.refreshingBody'), href: `/library/${o.id}` });
				} else {
					const r = await api.put<{ title: TitleView }>(`/titles/${o.id}`, { keep_up_to_date: !o.keep_up_to_date });
					owned = r.title;
				}
			} catch (e) {
				toasts.push(what === 'search' ? t('discover.titleOwned.couldntSearch') : what === 'refresh' ? t('discover.titleOwned.couldntRefresh') : t('discover.titleOwned.couldntSave'), 'fail', { body: message(e) });
			} finally {
				busyAction = '';
			}
		}
		// Every manager tool, grouped; all of them open on this page (sheets, or the Library tab).
		type OwnTool = { label: string; icon: 'search' | 'list' | 'copy' | 'plus' | 'tools' | 'check' | 'refresh' | 'clock' | 'trash' | 'pencil'; href?: string; run?: () => void; busy?: boolean; danger?: boolean; sub?: string };
		const ownTools = $derived.by((): { group: string; items: OwnTool[] }[] => {
			const o = owned;
			if (!o) return [];
			return [
				{ group: t('discover.titleOwned.groupFind'), items: [
					{ label: t('discover.titleOwned.searchNow'), icon: 'search', run: () => ownRun('search'), busy: busyAction === 'search' },
					{ label: t('discover.titleOwned.chooseRelease'), icon: 'list', run: () => openPick(null) }
				] },
				{ group: t('discover.titleOwned.groupFiles'), items: [
					{ label: t('discover.titleOwned.renameFiles'), icon: 'copy', run: () => (renameOpen = true) },
					{ label: t('discover.titleOwned.addVersion'), icon: 'plus', run: () => void addVersion() },
					{ label: t('discover.titleOwned.settings'), icon: 'tools', run: () => setTab('settings') }
				] },
				{ group: t('discover.titleOwned.groupKeep'), items: [
					{ label: o.keep_up_to_date ? t('discover.titleOwned.stopKeeping') : t('discover.titleOwned.keepUpToDate'), icon: 'check', run: () => ownRun('keep'), busy: busyAction === 'keep', sub: keepWords(o) },
					{ label: t('discover.titleOwned.refreshDetails'), icon: 'refresh', run: () => ownRun('refresh'), busy: busyAction === 'refresh' },
					{ label: t('mediafiles.match.title'), icon: 'pencil', run: () => (matchOpen = true) },
					{ label: t('discover.titleOwned.allHistory'), icon: 'clock', href: to(`/downloads/history?title=${o.id}`) },
					{ label: o.kind === 'show' ? t('discover.titleOwned.deleteShow') : t('discover.titleOwned.deleteMovie'), icon: 'trash', run: () => (deleteOpen = true), danger: true }
				] }
			];
		});
		// Add a Version: the form lives with the Versions on the Library tab.
		let movieVersions: ReturnType<typeof MovieVersions> | undefined = $state();
		let showVersions: ReturnType<typeof ShowVersions> | undefined = $state();
		async function addVersion() {
			setTab('library');
			await tick();
			await (owned?.kind === 'show' ? showVersions : movieVersions)?.openAdd();
		}
		// Keeps the Library record current while the page is open (downloads, imports, renames).
		const ownedId = $derived(owned?.id ?? 0);
		let liveTimer: ReturnType<typeof setTimeout> | undefined;
		function reloadOwned() {
			clearTimeout(liveTimer);
			liveTimer = setTimeout(() => ownedId && void loadOwned(ownedId), 400);
		}
		$effect(() => {
			const id = ownedId;
			if (!id) return;
			const offs = [
				live.on('title', reloadOwned),
				live.on('slot', reloadOwned),
				live.on('download', (x) => {
					const dl = x as { ID?: number; id?: number };
					const dlID = dl?.ID ?? dl?.id;
					if (dlID && owned?.slots.some((s) => s.active_download_id === dlID)) reloadOwned();
				}),
				live.on('event', (x) => {
					const e = x as { TitleID?: number | null; Kind?: string };
					if (e?.TitleID !== id) return;
					// A subtitle changes an episode's details, so the season lists load again.
					if (e.Kind?.startsWith('subtitle_')) episodesRev++;
					reloadOwned();
				}),
				live.on('resync', reloadOwned)
			];
			return () => {
				clearTimeout(liveTimer);
				offs.forEach((off) => off());
			};
		});
		const ownMenu = $derived<MenuItem[]>(ownTools.flatMap((g, i) => [...(i ? [{ kind: 'separator' as const }] : []), ...g.items.map((t) => ({ label: t.label, icon: t.icon, href: t.href, onselect: t.run, destructive: t.danger, disabled: t.busy, sub: t.sub }))]));
		// Report a problem: anyone, on a title with files in the Library; members get it as their only More item.
		let reportOpen = $state(false);
		const mayReport = $derived(!!owned && (ownFiles.length > 0 || (owned.show?.in_library ?? 0) > 0));
		const moreMenu = $derived<MenuItem[]>([...(manage ? ownMenu : []), ...(mayReport ? [...(manage ? [{ kind: 'separator' as const }] : []), { label: t('discover.titleOwned.reportProblem'), icon: 'alert' as const, onselect: () => (reportOpen = true) }] : [])]);
		let renameOpen = $state(false);
		let deleteOpen = $state(false);
		let matchOpen = $state(false);
		let pickOpen = $state(typeof location !== 'undefined' && new URLSearchParams(location.search).has('pick'));

	return {
		get owned() {
			return owned;
		},
		set owned(v) {
			owned = v;
		},
		get ownedEvents() {
			return ownedEvents;
		},
		set ownedEvents(v) {
			ownedEvents = v;
		},
		get busyAction() {
			return busyAction;
		},
		set busyAction(v) {
			busyAction = v;
		},
		get landOnOpen() {
			return landOnOpen;
		},
		get ownTab() {
			return ownTab;
		},
		/** The tab the address leaves out: the person's open-on choice. */
		get defaultTab() {
			return otherDefault();
		},
		set ownTab(v) {
			ownTab = v;
		},
		get held() {
			return owned && held.every((h) => h.release.title_id === owned?.id) ? held : [];
		},
		get heldOpen() {
			return heldOpen;
		},
		set heldOpen(v) {
			heldOpen = v;
		},
		get pickOpen() {
			return pickOpen;
		},
		set pickOpen(v) {
			pickOpen = v;
		},
		get renameOpen() {
			return renameOpen;
		},
		set renameOpen(v) {
			renameOpen = v;
		},
		get deleteOpen() {
			return deleteOpen;
		},
		set deleteOpen(v) {
			deleteOpen = v;
		},
		get matchOpen() {
			return matchOpen;
		},
		set matchOpen(v) {
			matchOpen = v;
		},
		get reportOpen() {
			return reportOpen;
		},
		set reportOpen(v) {
			reportOpen = v;
		},
		get movieVersions() {
			return movieVersions;
		},
		set movieVersions(v) {
			movieVersions = v;
		},
		get showVersions() {
			return showVersions;
		},
		set showVersions(v) {
			showVersions = v;
		},
		get ownedFor() {
			return ownedFor;
		},
		set ownedFor(v) {
			ownedFor = v;
		},
		get manage() {
			return manage;
		},
		get ownedFailed() {
			return ownedFailed;
		},
		get ownTabs() {
			return ownTabs;
		},
		get pickScope() {
			return pickScope;
		},
		get ownFiles() {
			return ownFiles;
		},
		get ownBadges() {
			return ownBadges;
		},
		get ownDownload() {
			return ownDownload;
		},
		get ownState() {
			return ownState;
		},
		get mayReport() {
			return mayReport;
		},
		get moreMenu() {
			return moreMenu;
		},
		get episodesRev() {
			return episodesRev;
		},
		loadOwned,
		setTab,
		guardTab,
		openPick,
		ownRun,
		addVersion
	};
}
