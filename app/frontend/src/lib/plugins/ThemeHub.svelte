<script lang="ts" module>
	import type { ThemeFile as TF } from '#lib/accounts/index.ts';
	/** One pack as GET /theme-packs lists it. */
	interface PackRow { id: string; name: string; author?: string; description?: string; updated?: string; state: 'installed' | 'available' | 'needs_app'; version?: string; installed?: string; update?: boolean; size?: number; needs_app?: string; source?: string; asset_base?: string; downloads?: number; stats?: { listed?: string; week?: number } }
	/** An installed pack as GET /my/themes lists it. */
	interface PackTheme { id: string; version: string; source: string; asset_base: string; assets: string[] | null; theme: TF }
	type Kind = 'builtin' | 'pack' | 'mine' | 'plugin';
	/** One theme as the page shows it, whatever it came from. */
	interface Item { key: string; kind: Kind; id: string; name: string; author: string; version: string; size?: number; updated?: string; installed: boolean; update: boolean; needsApp?: string; file?: TF; row?: PackRow; pic: string; mine?: number; plugin?: string; pluginName?: string }
	// List errors already sent to the bell this visit.
	const toldErrors = new Set<string>();
</script>

<!-- Add-ons › Themes, built like Plugins: search, group chips, a filter menu (sort, show), the + window, and every theme as a row that opens its own window. -->
<script lang="ts">
	import { onMount, tick, untrack } from 'svelte';
	import { copyText } from '#lib/ui/clipboard.ts';
	import { t, appLocale, lang } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { date, bytes } from '#lib/core/format.ts';
	import Button from '#lib/ui/Button.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import SegBar from './SegBar.svelte';
	import TileCard from './TileCard.svelte';
	import LargeCard from './LargeCard.svelte';
	import ListRow from './ListRow.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import './abox.css';
	import Sheet from '#lib/ui/Sheet.svelte';
	import NoMatchRow from './NoMatchRow.svelte';
	import Avatar from '#lib/ui/Avatar.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import { DlFind } from '#lib/downloads/index.ts';
	import { barTools, barLead, pluginScope } from '#lib/core/search-field.svelte.ts';
	import { fitChips, arrowKeys } from './actions.ts';
	import { devLink, devPicture, shortDate, numDate, readPluginsLook, savePluginsLook, shortCount, isNew, trendingIds, themeModes, theirContact, type PluginsLook } from './view.ts';
	import type { Plugin } from './types.ts';
	import { ThemeEditor, ThemeSheets, ThemeAddSheet, ThemeMini, BUILT_IN, activeTheme, dropOwnTheme, loadAccountTheme, loadOwnThemes, ownThemes, setThemePick, switchTheme, theme, overrides, overrideFor, clearOverride, type ThemeFile, type EditInfo } from '#lib/accounts/index.ts';


	const canManage = $derived(session.s.role === 'owner' || session.s.role === 'admin');
	// The last answer is kept on this device, so the cards draw at once and the server's answer, which waits on the theme list
	// server, only updates them.
	const CACHE = 'holyarrs.theme-packs';
	const cached = (() => { try { return JSON.parse(localStorage.getItem(CACHE) ?? 'null') as { list: { packs: PackRow[]; error?: string } | null; packs: PackTheme[] } | null; } catch { return null; } })();
	let list = $state<{ packs: PackRow[]; error?: string; offline?: boolean } | null>(cached?.list ?? null);
	// Offline mode: Install, Update, Update all and Refresh are turned off with the note.
	const offline = $derived(!!list?.offline);
	const offTip = $derived(offline ? t('plugins.offline') : undefined);
	let listFailed = $state('');
	let packs = $state<PackTheme[]>(cached?.packs ?? []);
	let loaded = $state(!!cached);
	let busy = $state('');
	let editing = $state(false);
	// The editor saves a copy (Customize on a theme you did not make, or from its window) instead of changing the theme itself.
	let editCopy = $state(false);
	// Light, dark or system, one tap each in turn (the top bar's button).
	const MODES = [{ v: 'light', icon: 'sun', label: 'accounts.theme.hub.modeLight' }, { v: 'dark', icon: 'moon', label: 'accounts.theme.hub.modeDark' }, { v: 'system', icon: 'contrast', label: 'accounts.theme.hub.modeAuto' }] as const;
	const modeNow = $derived(MODES.find((m) => m.v === theme.choice) ?? MODES[2]);
	function nextMode() {
		const i = MODES.findIndex((m) => m.v === theme.choice);
		switchTheme({ mode: MODES[(i + 1) % MODES.length].v });
	}
	let sheet = $state<'' | 'ai' | 'share'>('');
	let addBack = $state('');
	let addOpen = $state(false);
	let openKey = $state('');
	let modalOpen = $state(false);
	let removing = $state<Item | null>(null);
	let removeOpen = $state(false);
	let pageWidth = $state(1200);
	let vw = $state(typeof window === 'undefined' ? 1200 : window.innerWidth);
	const phone = $derived(pageWidth < 640);

	async function loadPacks() {
		try {
			const [l, mine] = await Promise.all([api.get<{ packs: PackRow[]; error?: string }>('/theme-packs'), api.get<{ packs?: PackTheme[] }>('/my/themes')]);
			list = l;
			packs = mine.packs ?? [];
			listFailed = '';
			try { localStorage.setItem(CACHE, JSON.stringify({ list: l, packs: packs })); } catch { /* full or off */ }
		} catch (e) {
			listFailed = message(e);
		}
	}
	// Refresh, as on Plugins: the owner fetches the signed lists now (theme packs come from them), then the list is read again.
	let refreshing = $state(false);
	async function refresh() {
		if (refreshing) return;
		refreshing = true;
		const before = JSON.stringify(list);
		try {
			if (session.s.role === 'owner') await api.post('/plugins/refresh');
			await loadPacks();
			if (listFailed) throw new Error(listFailed);
			const changed = JSON.stringify(list) !== before;
			toasts.push(changed ? t('accounts.theme.hub.listUpdated') : t('accounts.theme.hub.listSame'), changed ? 'ok' : 'info');
		} catch {
			toasts.push(t('accounts.theme.hub.listUnreachable'), 'fail');
		} finally {
			refreshing = false;
		}
	}
	async function reload() {
		await Promise.all([loadPacks(), loadOwnThemes().catch(() => {})]);
		loaded = true;
	}
	onMount(() => {
		pluginScope.on = true;
		pluginScope.term = '';
		void reload();
		return () => {
			barTools.snippet = null;
			barLead.snippet = null;
			pluginScope.on = false;
			pluginScope.term = '';
			pluginScope.placeholder = '';
		};
	});
	// In an effect, so it follows the language: its words may arrive after the page.
	$effect(() => {
		pluginScope.placeholder = t('accounts.theme.hub.search');
	});
	$effect(() => {
		barTools.snippet = vw >= 768 ? pageTools : null;
		barLead.snippet = vw >= 768 ? addBtn : null;
	});

	// Categories, like the Plugins page. A theme can be in several; light, dark and animated come from the file itself.
	const CATS = [
		{ id: 'animated' }, { id: 'seasonal' }, { id: 'retro' }, { id: 'minimal' }, { id: 'colourful' }, { id: 'nature' }, { id: 'scifi' }
	] as const;
	type Cat = (typeof CATS)[number]['id'];
	const TAGS: Record<string, Cat[]> = { holyarrs: ['minimal'], retro: ['retro', 'colourful'], matrix: ['scifi', 'retro'], glass: ['colourful', 'minimal'], christmas: ['seasonal'], ocean: ['nature'] };
	function catsOf(it: Item): Cat[] {
		const f = it.file;
		const on = new Set<Cat>(TAGS[it.id] ?? []);
		const video = !!(f?.backdrop?.dark?.video || f?.backdrop?.light?.video);
		if (f && ((f.effects?.particles && f.effects.particles !== 'none') || video)) on.add('animated');
		return CATS.map((c) => c.id).filter((c) => on.has(c));
	}
	const catLabel = (c: Cat | undefined) => (c ? t(`accounts.theme.cat.${c}`) : '');
	// The card's category: the first that says more than light or dark.
	const mainCat = (it: Item) => catLabel(catsOf(it)[0]);
	// Light and dark are not categories: a small mode tag at the end of the badge row says which modes the theme has.
	// Read from the installed file, or the one fetched for the preview; not known gives no tag.
	const modeOf = (it: Item) => themeModes(it.file ?? peeks[it.id]);
	const MODE_TIP = { both: 'accounts.theme.lightDark', dark: 'accounts.theme.darkOnly', light: 'accounts.theme.lightOnly' } as const;
	// Versions always read x.y.z ("1" is 1.0.0).
	function full(v: string | undefined): string {
		const m = /^(\d+)(?:\.(\d+))?(?:\.(\d+))?(.*)$/.exec((v ?? '').trim());
		return m ? `${m[1]}.${m[2] ?? 0}.${m[3] ?? 0}${m[4]}` : v || '1.0.0';
	}
	// The built-in themes' About text and how to reach their maker (a theme file can carry its own: description, contact).
	const ABOUT: Record<string, string> = {
		holyarrs: 'accounts.theme.about.holyarrs',
		retro: 'accounts.theme.about.retro',
		matrix: 'accounts.theme.about.matrix',
		glass: 'accounts.theme.about.glass',
		christmas: 'accounts.theme.about.christmas',
		ocean: 'accounts.theme.about.ocean'
	};
	// Ours by where it comes from: built in, or one of our ids from the signed list. Never by the author's name, which anyone can write.
	const isOurs = (it: Pick<Item, 'kind' | 'id' | 'row'>) => it.kind === 'builtin' || (it.kind === 'pack' && Object.hasOwn(ABOUT, it.id) && it.row?.source !== 'unsigned');
	// Somebody else's theme that names us as its author gets no name.
	const maker = (name = '') => (name.normalize('NFKC').toLowerCase().replace(/[^\p{L}\p{N}]/gu, '').includes('holyarrs') ? '' : name);
	// Our own themes' words in the picked language; English, and a copy someone made, keeps the theme file's own.
	const ours = (it: Item) => (lang.value !== 'en' && ABOUT[it.id] && isOurs(it) ? t(ABOUT[it.id]) : '');
	// The maker's own links come from the theme's file: installed, or fetched for the preview. Somebody else's never lead to us.
	const saysWho = (it: Item) => it.file ?? (it.kind === 'pack' && it.row?.source !== 'unsigned' ? peeks[it.id] : undefined);
	const contactOf = (it: Item) => (isOurs(it) ? it.file?.contact || 'support@holyarrs.com' : theirContact(saysWho(it)?.contact));
	/** The maker's GitHub profile, as on Plugins; '' when the file names none. */
	function profileOf(it: Item): string {
		if (isOurs(it)) return devLink('HolyArrs');
		const f = saysWho(it);
		return it.author && f?.author && f.github && maker(f.github) ? devLink(f.github) : '';
	}

	// A pack not installed yet: its signed file is fetched for a look (GET /theme-packs/{id}/preview), never installed or put in use.
	let peeks = $state<Record<string, TF>>({});

	// Every theme as one list: built in, packs (installed or on the list), your own, and plugins' themes.
	const items = $derived.by<Item[]>(() => {
		const out: Item[] = BUILT_IN.map((f) => ({ key: f.id, kind: 'builtin' as const, id: f.id, name: f.name, author: 'HolyArrs', version: full(f.version), installed: true, update: false, file: f, pic: '' }));
		const rows: PackRow[] = list?.packs ?? packs.map((p) => ({ id: p.id, name: p.theme.name, state: 'installed' as const, installed: p.version, source: p.source }));
		for (const r of rows) {
			const pt = packs.find((x) => x.id === r.id);
			// A theme that is also built in shows once: the built-in card takes the newer version and its Update state.
			const twin = out.find((b) => b.kind === 'builtin' && (b.id === r.id || b.id === r.id.replace(/^pack-/, '') || b.name.toLowerCase() === r.name.toLowerCase()));
			if (twin) {
				const v = full(r.installed ?? r.version);
				if (v.localeCompare(twin.version, undefined, { numeric: true }) > 0) twin.version = v;
				twin.update = !!r.update;
				twin.row = r;
				continue;
			}
			// The signed file's own author first (installed, or fetched for the preview), then the list's; not known stays empty. A file added by hand may be another theme with a listed id, so it only speaks for itself.
			const author = isOurs({ kind: 'pack', id: r.id, row: r }) ? 'HolyArrs' : maker(pt?.theme.author || (r.source === 'unsigned' ? '' : peeks[r.id]?.author || r.author));
			out.push({ key: `pack-${r.id}`, kind: 'pack', id: r.id, name: r.name, author, version: full(r.installed ?? r.version), size: r.size, updated: r.updated, installed: r.state === 'installed', update: !!r.update, needsApp: r.state === 'needs_app' ? r.needs_app : undefined, file: pt?.theme, row: r, pic: '' });
		}
		for (const o of ownThemes.list) out.push({ key: `mine-${o.id}`, kind: 'mine', id: o.theme.id, name: o.theme.name, author: o.theme.author ? maker(o.theme.author) : session.s.name, version: full(o.theme.version), installed: true, update: false, file: o.theme, pic: '', mine: o.id });
		for (const p of ownThemes.plugins) out.push({ key: `plugin-${p.plugin}-${p.theme.id}`, kind: 'plugin', id: p.theme.id, name: p.theme.name, author: maker(p.theme.author) || p.plugin_name, version: full(p.theme.version), installed: true, update: false, file: p.theme, pic: '', plugin: p.plugin, pluginName: p.plugin_name });
		return out;
	});
	const selected = $derived(theme.mine ? `mine-${theme.mine}` : theme.plugin ? `plugin-${theme.plugin}-${theme.id}` : packs.some((p) => p.id === theme.id) && !BUILT_IN.some((b) => b.id === theme.id) ? `pack-${theme.id}` : theme.id);
	const inUse = (it: Item) => it.key === selected;
	// Categories, search, sort and show, as Plugins has them.
	const tabs = $derived(CATS.filter((c) => items.some((i) => catsOf(i).includes(c.id))));
	let tab = $state<'all' | Cat>('all');
	let sortBy = $state<'name' | 'new'>('name');
	let showOnly = $state<'all' | 'installed' | 'updates'>('all');
	let view = $state<PluginsLook>(readPluginsLook());
	function setView(v: PluginsLook) {
		view = v;
		savePluginsLook(v);
	}
	const q = $derived(pluginScope.term.trim().toLowerCase());
	const updates = $derived(items.filter((i) => i.update));
	const shown = $derived(
		items
			.filter((i) => (tab === 'all' || catsOf(i).includes(tab)) && (showOnly === 'all' || (showOnly === 'installed' ? i.installed : i.update)) && (!q || i.name.toLowerCase().includes(q) || i.author.toLowerCase().includes(q)))
			.sort((a, b) => (sortBy === 'new' ? (b.updated ?? '').localeCompare(a.updated ?? '') : 0) || a.name.localeCompare(b.name))
	);
	const plain = $derived(showOnly === 'all' && !q);
	const sections = $derived(
		plain
			? [
					{ key: 'mine', title: '', list: shown.filter((i) => i.installed) },
					{ key: 'more', title: t('accounts.theme.hub.more'), list: shown.filter((i) => !i.installed) }
				].filter((x) => x.key === 'mine' || x.list.length)
			: [{ key: 'all', title: '', list: shown }]
	);
	const filterItems = $derived<MenuItem[]>([
		{ kind: 'heading', label: t('plugins.viewLabel') },
		{ label: t('plugins.viewList'), checked: view === 'list', onselect: () => setView('list') },
		{ label: t('plugins.viewCards'), checked: view === 'cards', onselect: () => setView('cards') },
		{ label: t('plugins.viewLarge'), checked: view === 'large', onselect: () => setView('large') },
		{ kind: 'separator' },
		{ kind: 'heading', label: t('plugins.sortBy') },
		{ label: t('plugins.sortName'), checked: sortBy === 'name', onselect: () => (sortBy = 'name') },
		{ label: t('plugins.sortNew'), checked: sortBy === 'new', onselect: () => (sortBy = 'new') },
		{ kind: 'separator' },
		{ kind: 'heading', label: t('plugins.show') },
		{ label: t('plugins.showAll'), checked: showOnly === 'all', onselect: () => (showOnly = 'all') },
		{ label: t('plugins.showInstalled'), checked: showOnly === 'installed', onselect: () => (showOnly = 'installed') },
		{ label: updates.length ? t('plugins.showUpdatesN', { n: updates.length }) : t('plugins.showUpdates'), checked: showOnly === 'updates', onselect: () => (showOnly = 'updates') }
	]);

	// The words under a theme's name.
	function about(it: Item): string {
		const said = ours(it) || it.file?.description || (it.kind === 'pack' && it.row?.source !== 'unsigned' ? peeks[it.id]?.description || it.row?.description : '');
		if (said) return said;
		if (ABOUT[it.id] && (isOurs(it) || it.kind === 'mine')) return t(ABOUT[it.id]);
		const modes = it.file ? (it.file.light && it.file.dark ? t('accounts.theme.lightDark') : it.file.light ? t('accounts.theme.lightOnly') : t('accounts.theme.darkOnly')) : '';
		const from = it.kind === 'builtin' ? t('accounts.theme.hub.fromApp') : it.kind === 'mine' ? t('accounts.theme.hub.fromYou') : it.kind === 'plugin' ? t('accounts.theme.hub.fromPlugin', { name: it.pluginName ?? it.author }) : it.row?.source === 'unsigned' ? t('accounts.theme.hub.fromHand') : t('accounts.theme.hub.fromList');
		return modes ? t('accounts.theme.hub.aboutLine', { modes, from }) : from;
	}

	// Actions.
	function use(it: Item) {
		if (inUse(it) || !it.file) return;
		const before = switchTheme(it.kind === 'mine' ? { id: it.id, mine: it.mine, file: it.file } : it.kind === 'plugin' ? { id: it.id, mine: 0, plugin: it.plugin, file: it.file } : it.kind === 'pack' ? { id: it.id, mine: 0, plugin: '', file: it.file } : { id: it.id, mine: 0, plugin: '' });
		toasts.push(t('accounts.theme.switched', { name: it.name }), 'info', { ms: 10_000, action: { label: t('accounts.theme.undo'), run: () => switchTheme(before) } });
	}
	// The pencil: this theme's own editor. It is put in use first (the page is the preview); Save keeps the changes on this theme.
	let editBlurb = $state('');
	let editFile = $state<TF | undefined>();
	let editLive = $state(true), editKey = $state<string | undefined>(), editMine = $state<number | undefined>();
	let editInfo = $state<{ name: string; author: string; avatar?: string; bare?: boolean; contact?: string; link?: string; cats: string[]; builtin: boolean; customized: boolean; version: string; downloads?: number; owned: boolean; modes?: 'both' | 'dark' | 'light' } | undefined>();
	function customize(it: Item) {
		// Editing never switches the app's theme; the editor previews it on its own.
		editLive = inUse(it);
		editKey = ovKey(it);
		editMine = it.mine;
		modalOpen = false;
		editCopy = false;
		editBlurb = about(it);
		editFile = shownFile(it);
		editInfo = { name: it.name, author: it.author, avatar: isOurs(it) ? devPicture('HolyArrs') : '', bare: isOurs(it), contact: contactOf(it), link: profileOf(it), cats: catsOf(it).map((c) => catLabel(c)), builtin: it.kind === 'builtin', customized: customized(it), version: it.version, downloads: it.row?.downloads, owned: it.kind === 'mine', modes: modeOf(it) };
		editing = true;
	}
	// The person's changes to a theme (theme-overrides), and the file shown for it with them.
	const ovKey = (it: Item) => (it.kind === 'mine' ? `mine:${it.mine}` : it.kind === 'plugin' ? `plugin:${it.plugin}:${it.id}` : it.id);
	const customized = (it: Item) => !!overrideFor(ovKey(it), it.id);
	const shownFile = (it: Item) => overrideFor(ovKey(it), it.id) ?? it.file ?? peeks[it.id] ?? BUILT_IN.find((b) => b.id === it.id);
	const peeking = new Set<string>();
	async function peek(it: Item, again = false) {
		if (it.kind !== 'pack' || it.installed || it.file || !canManage || (!again && (peeks[it.id] || peeking.has(it.id)))) return;
		peeking.add(it.id);
		try {
			const p = await api.get<PackTheme>(`/theme-packs/${encodeURIComponent(it.id)}/preview`);
			peeks = { ...peeks, [it.id]: p.theme };
		} catch { /* the card keeps the plain look */ } finally {
			peeking.delete(it.id);
		}
	}
	// The cards of packs not installed get their look too, one at a time.
	// Runs again when the list changes (Refresh, install, remove); peek skips the ones already fetched.
	$effect(() => {
		if (!loaded || !list || !packs || !canManage) return;
		// Untracked, the items too (they take the author from each look): a fetch that failed must not start the loop again by itself.
		untrack(() => {
			const todo = items.filter((i) => i.kind === 'pack' && !i.installed && !i.file);
			void (async () => { for (const i of todo) await peek(i); })();
		});
	});
	function resetTheme(it: Item) {
		clearOverride(ovKey(it));
		if (inUse(it)) setThemePick({});
		toasts.push(t('accounts.theme.hub.resetDone', { name: it.name }), 'ok');
	}
	const canRemove = (it: Item) => (it.kind === 'pack' && canManage) || it.kind === 'mine';
	// The gear: Share, Reset to original (only with changes) and Remove (never for built-ins).
	const gearItems = (it: Item): MenuItem[] => [
		{ label: t('accounts.theme.hub.customize'), icon: 'pencil', disabled: !it.file, onselect: () => customize(it) },
		{ label: t('accounts.theme.share'), icon: 'arrowUpRight', disabled: !it.file, onselect: () => share(it) },
		...(customized(it) ? [{ label: t('accounts.theme.hub.reset'), icon: 'refresh' as const, onselect: () => resetTheme(it) }] : []),
		...(canRemove(it) ? [{ kind: 'separator' as const }, { label: it.kind === 'mine' ? t('accounts.theme.delete') : t('accounts.theme.packRemove'), icon: 'trash' as const, destructive: true, disabled: !!busy, onselect: () => askRemove(it) }] : [])
	];
	// A list that cannot be read goes to the bell (where it can be read and cleared), once per reason, not as a banner on the page.
	$effect(() => {
		const reason = listFailed || list?.error || '';
		if (!reason || toldErrors.has(reason)) return;
		toldErrors.add(reason);
		toasts.record(t('accounts.theme.hub.listFailed'), 'fail', { body: reason });
	});
	// Share shows the theme it was opened from; it does not switch the page to it.
	let shareFile = $state<ThemeFile | null>(null);
	function share(it: Item) {
		shareFile = shownFile(it) ?? it.file ?? null;
		modalOpen = false;
		sheet = 'share';
	}
	async function install(it: Item) {
		if (busy) return;
		if (!it.row) return;
		busy = it.key;
		try {
			await api.post(`/theme-packs/${encodeURIComponent(it.id)}`);
			toasts.push(t(it.installed ? 'accounts.theme.packUpdated' : 'accounts.theme.packInstalled', { name: it.name }), 'ok');
			// An account that kept this theme from when it was built in gets its look back now.
			if (!it.installed) void loadAccountTheme();
		} catch (e) {
			toasts.push(t('accounts.theme.packFailed', { name: it.name }), 'fail', { body: message(e) });
		} finally {
			await reload();
			busy = '';
		}
	}
	async function updateAll() {
		for (const it of [...updates]) await install(it);
	}
	function askRemove(it: Item) {
		removing = it;
		removeOpen = true;
	}
	// Removing the theme in use puts HolyArrs back.
	async function remove() {
		const it = removing;
		removeOpen = false;
		if (!it || busy) return;
		busy = it.key;
		try {
			if (it.kind === 'mine') await dropOwnTheme(it.mine!);
			else {
				await api.del(`/theme-packs/${encodeURIComponent(it.id)}`);
				clearOverride(ovKey(it));
			}
			if (inUse(it)) switchTheme({ id: 'holyarrs', mine: 0, plugin: '' });
			toasts.push(it.kind === 'mine' ? t('accounts.theme.deleted') : t('accounts.theme.packRemoved', { name: it.name }), 'ok');
		} catch (e) {
			toasts.push(t('accounts.theme.packRemoveFailed', { name: it.name }), 'fail', { body: message(e) });
		} finally {
			await reload();
			busy = '';
			removing = null;
			modalOpen = false;
		}
	}

	// The theme window: the Plugins window, fed a theme.
	const sel = $derived(items.find((i) => i.key === openKey) ?? null);
	function show(it: Item) {
		openKey = it.key;
		modalOpen = true;
		// Again on open, so the server still holds its pictures and video for the big preview.
		void peek(it, true);
	}
	async function focusTile(key: string) {
		await tick();
		document.querySelector<HTMLElement>(`[data-testid="theme-row"][data-id="${CSS.escape(key)}"] .open`)?.focus();
	}
	let copied = $state(false);
	async function copyContact(email: string) {
		try {
			if (!(await copyText(email))) throw new Error('copy');
			copied = true;
			setTimeout(() => (copied = false), 1600);
		} catch {
			toasts.push(email, 'ok');
		}
	}
	// Downloads and the listed date come from the theme list, as on Plugins; New and Trending follow the same rules.
	const dlOf = (it: Item) => it.row?.downloads ?? 0;
	const statsOf = (it: Item) => ({ listed: it.row?.stats?.listed ?? '', week: it.row?.stats?.week ?? 0 });
	const hotThemes = $derived(trendingIds(items.map((i) => ({ id: i.key, stats: statsOf(i) }) as unknown as Plugin)));
	const day = (d?: string) => (d ? shortDate(d, appLocale()) : '');
</script>

<svelte:window bind:innerWidth={vw} />

{#snippet thumb(it: Item, big = false)}
	<span class="thumb" class:big><ThemeMini k={it.key} file={shownFile(it)} {big} label={t('accounts.theme.hub.preview', { name: it.name })} /></span>
{/snippet}

<!-- Who made it: our logo only on our own themes, a neutral mark for everyone else (an author's name is no GitHub login), nothing when not known. -->
{#snippet who(it: Item)}
	{#if it.author}<Avatar name={it.author} src={isOurs(it) ? devPicture('HolyArrs') : ''} bare={isOurs(it)} size={16} /><span class="bn" dir="auto">{it.author}</span>{/if}
{/snippet}

{#snippet by(it: Item)}
	<span class="by xs">{@render who(it)}</span>
{/snippet}

{#snippet stTags(it: Item, down = false)}
	<!-- One highlight at most: Trending wins over New (the Plugins rule). -->
	{#if isNew({ stats: statsOf(it) }) && !hotThemes.has(it.key)}<span class="tag new" data-testid={down ? 'theme-new-down' : 'theme-new'}>{t('plugins.tagNew')}</span>{/if}
	{#if hotThemes.has(it.key)}<span class="tag hot" data-testid={down ? 'theme-trending-down' : 'theme-trending'}>{t('plugins.tagTrending')}</span>{/if}
{/snippet}

{#snippet catChips(it: Item)}
	{#if mainCat(it)}<span class="cat">{mainCat(it)}</span>{/if}{#if it.kind === 'builtin'}<span class="bi">{t('accounts.theme.hub.builtIn')}</span>{/if}{#if customized(it)}<span class="bi cz">{t('accounts.theme.hub.customized')}</span>{/if}{@render modeTag(modeOf(it))}
{/snippet}

{#snippet modeTag(m: 'both' | 'dark' | 'light' | undefined)}
	{#if m}<span class="mtag" title={t(MODE_TIP[m])} aria-label={t(MODE_TIP[m])} role="img" data-testid="theme-mode-{m}">{#if m !== 'dark'}<Icon name="sun" size={12} />{/if}{#if m !== 'light'}<Icon name="moon" size={12} />{/if}</span>{/if}
{/snippet}

{#snippet dlChip(it: Item)}
	{@const dl = shortCount(dlOf(it), appLocale())}
	{#if it.row?.downloads != null}<span class="chip xs dlc" data-drop="1" title={t(dl === '1' ? 'plugins.download' : 'plugins.downloads', { n: dl })} data-testid="theme-downloads"><span class="sr-only">{t(dl === '1' ? 'plugins.download' : 'plugins.downloads', { n: dl })}</span><span class="dnum" aria-hidden="true"><Icon name="download" size={11} />{dl}</span></span>{/if}
{/snippet}

{#snippet footChips(it: Item)}
	<span class="chips" use:fitChips>
		<span class="chip xs mono vchip">{it.version}</span>
		{@render dlChip(it)}
		{#if it.size}<span class="chip xs" data-drop="1">{bytes(it.size)}</span>{/if}
		{#if it.updated}<span class="chip xs dchip" title="{t('plugins.factUpdated')} {date(it.updated + 'T12:00:00Z')}"><span class="dlong">{day(it.updated)}</span><span class="dshort">{numDate(it.updated, appLocale())}</span></span>{/if}
	</span>
{/snippet}

{#snippet cardAct(it: Item)}
	{@const more = it.installed && !it.needsApp && busy !== it.key}
	<span class="abox" class:split={more}>
	{#if busy === it.key}<span class="get step" role="status"><span class="spin" aria-hidden="true"></span>{t('accounts.theme.packInstall')}</span>
	{:else if it.needsApp}<span class="xs muted need nchip">{t('accounts.theme.packNeedsApp', { version: it.needsApp })}</span>
	{:else if !it.installed}<button type="button" class="get" aria-label={t('accounts.theme.packInstallName', { name: it.name })} disabled={!canManage || !!busy || offline} title={offTip} onclick={() => install(it)} data-testid="theme-card-install"><Icon name="plus" size={14} />{t('accounts.theme.packInstall')}</button>
	{:else if it.update}<button type="button" class="get" aria-label={t('accounts.theme.packUpdateName', { name: it.name })} disabled={!canManage || !!busy || offline} title={offTip} onclick={() => install(it)} data-testid="theme-card-update"><Icon name="download" size={14} />{t('accounts.theme.packUpdate')}</button>
	{:else if inUse(it)}<span class="get step" role="status" aria-label={`${it.name}: ${t('accounts.theme.inUse')}`} data-testid="theme-card-inuse"><Icon name="check" size={14} />{t('accounts.theme.inUse')}</span>
	{:else}<button type="button" class="get" aria-label={t('accounts.theme.packUseName', { name: it.name })} disabled={!it.file} onclick={() => use(it)} data-testid="theme-card-use"><Icon name="check" size={14} />{t('accounts.theme.packUse')}</button>{/if}
	{#if more}<span class="get x" data-testid="theme-customize"><Menu label={t('accounts.theme.hub.moreFor', { name: it.name })} variant="icon" icon="chevronDown" items={gearItems(it)} width={184} align="end" portal panelClass="tmenu" /></span>{/if}
	</span>
{/snippet}

{#snippet cardTile(it: Item)}
	<li class="tile card c9 s3 s4" class:picked={modalOpen && openKey === it.key} data-testid="theme-row" data-id={it.key}>
		<button type="button" class="open" aria-label={t('plugins.openDetails', { name: it.name })} onclick={() => show(it)}></button>
		{@render thumb(it)}
		<span class="cats">{@render catChips(it)}</span>
		<h2 class="pname" dir="auto">{it.name}</h2>
		<p class="one small" dir="auto">{about(it)}</p>
		{@render by(it)}
		{#if it.update}<span class="udot" role="img" aria-label={t('accounts.theme.packUpdate')}></span>{/if}
		<div class="ft">{@render footChips(it)}<span class="st">{@render cardAct(it)}</span></div>
	</li>
{/snippet}

{#snippet largeTile(it: Item)}
	{@const desc = about(it)}
	<LargeCard label={t('plugins.openDetails', { name: it.name })} onopen={() => show(it)} picked={modalOpen && openKey === it.key} testid="theme-row" id={it.key}>
		{#snippet media()}<span class="lmedia"><ThemeMini k={it.key} file={shownFile(it)} big label={t('accounts.theme.hub.preview', { name: it.name })} /></span>{/snippet}
		{#snippet name()}{it.name}{@render stTags(it)}{/snippet}
		{#snippet about()}{desc}{/snippet}
		{#snippet by()}{@render who(it)}{/snippet}
		{#snippet chips()}{@render footChips(it)}{/snippet}
		{#snippet actions()}{@render cardAct(it)}{/snippet}
		{#snippet extra()}{#if it.update}<span class="udot" role="img" aria-label={t('accounts.theme.packUpdate')}></span>{/if}{/snippet}
	</LargeCard>
{/snippet}

{#snippet miniTile(it: Item)}
	{@const desc = about(it)}
	<TileCard label={t('plugins.openDetails', { name: it.name })} onopen={() => show(it)} picked={modalOpen && openKey === it.key} testid="theme-row" id={it.key}>
		{#snippet icon()}<span class="pic tpic" style:--pic="64px"><ThemeMini k={it.key} file={shownFile(it)} label={t('accounts.theme.hub.preview', { name: it.name })} /></span>{/snippet}
		{#snippet name()}{it.name}<span class="tin">{@render stTags(it)}</span>{/snippet}
		{#snippet about()}<span class="tdown" aria-hidden="true">{@render stTags(it, true)}</span><span class="otext">{desc}</span>{/snippet}
		{#snippet by()}{@render who(it)}{/snippet}
		{#snippet chips()}<span class="chips" use:fitChips><span class="chip xs mono vchip">{it.version}</span>{@render dlChip(it)}</span>{/snippet}
		{#snippet actions()}{@render cardAct(it)}{/snippet}
		{#snippet extra()}{#if it.update}<span class="udot" role="img" aria-label={t('accounts.theme.packUpdate')}></span>{/if}{/snippet}
	</TileCard>
{/snippet}

{#snippet bigTile(it: Item)}
	<li class="tile card big s3 s4" class:picked={modalOpen && openKey === it.key} data-testid="theme-row" data-id={it.key}>
		<button type="button" class="open" aria-label={t('plugins.openDetails', { name: it.name })} onclick={() => show(it)}></button>
		{@render thumb(it)}
		<div class="bhead"><h2 class="pname" dir="auto">{it.name}</h2><div class="bmeta">{@render by(it)}{@render catChips(it)}</div></div>
		<p class="full small" dir="auto">{about(it)}</p>
		<div class="bfoot">{@render footChips(it)}<span class="st">{@render cardAct(it)}</span></div>
	</li>
{/snippet}

{#snippet row(it: Item)}
	{@const desc = about(it)}
	<ListRow label={t('plugins.openDetails', { name: it.name })} onopen={() => show(it)} picked={modalOpen && openKey === it.key} testid="theme-row" id={it.key}>
		{#snippet icon()}<span class="pic tpic" style:--pic="32px"><ThemeMini k={it.key} file={shownFile(it)} label={t('accounts.theme.hub.preview', { name: it.name })} /></span>{/snippet}
		{#snippet name()}{it.name}{@render stTags(it)}{/snippet}
		{#snippet about()}{desc}{/snippet}
		{#snippet by()}{@render who(it)}{/snippet}
		{#snippet ver()}<span class="mono" title={it.version}>{it.version}</span>{#if it.update}<span class="udot inl" role="img" aria-label={t('accounts.theme.packUpdate')}></span>{/if}{/snippet}
		{#snippet dl()}{#if it.row?.downloads != null}<span data-testid="theme-downloads" title={t(dlOf(it) === 1 ? 'plugins.download' : 'plugins.downloads', { n: shortCount(dlOf(it), appLocale()) })}>{shortCount(dlOf(it), appLocale())}</span>{/if}{/snippet}
		{#snippet actions()}{@render cardAct(it)}{/snippet}
	</ListRow>
{/snippet}


{#snippet acts(it: Item)}
	<span class="st">{@render cardAct(it)}</span>
{/snippet}

<div class="settings-content hub" bind:clientWidth={pageWidth} data-testid="themes-hub">
	<div class="ptools" class:phone role="toolbar" aria-label={t('accounts.theme.hub.tools')}>
		<span class="pfind"><DlFind bind:term={pluginScope.term} shown={shown.length} total={items.length} searchKey="" placeholder={t('accounts.theme.hub.search')} testid="themes-find" /></span>
		{#if vw < 768}{@render addBtn()}{@render pageTools()}{/if}
	</div>
	<SegBar label={t('accounts.theme.hub.cats')} testid="themes-tabs" bind:value={tab} options={[{ id: 'all', label: t('plugins.tabAll') }, ...tabs.map((c) => ({ id: c.id, label: catLabel(c.id) }))]} />
	{#if offline}<p class="offnote xs muted" data-testid="themes-offline">{t('plugins.offline')}</p>{/if}
	<div class="plist" role="region" aria-label={t('accounts.theme.hub.themes')}>
		{#if !loaded && !shown.length}<p class="small muted">…</p>
		{:else if shown.length === 0 && view !== 'list'}
			<NoMatchRow q={pluginScope.term} onclear={() => ((pluginScope.term = ''), (tab = 'all'), (showOnly = 'all'))} />
		{:else if view === 'list'}
			<ul class="lrows v1" data-testid="themes-list" use:arrowKeys>
				<li class="lhead xs muted" aria-hidden="true"><span></span><span>{t('plugins.sortName')}</span><span></span><span>{t('accounts.theme.hub.madeBy')}</span><span>{t('plugins.factVersion')}</span><span>{t('plugins.factDownloads')}</span><span></span></li>
				{#each shown as it (it.key)}{@render row(it)}{/each}
			</ul>
			{#if !shown.length}<NoMatchRow q={pluginScope.term} onclear={() => ((pluginScope.term = ''), (tab = 'all'), (showOnly = 'all'))} />{/if}
		{:else}
			{#each sections as sec (sec.key)}
				{#if sec.title}<h2 class="sech">{sec.title}</h2>{/if}
				<ul class="tiles cards" class:large={view === 'large'} style:--cw={view === 'cards' ? '270px' : '320px'} data-testid="themes-grid" use:arrowKeys>
					{#each sec.list as it (it.key)}{#if view === 'large'}{@render largeTile(it)}{:else}{@render miniTile(it)}{/if}{/each}
				</ul>
				{#if !sec.list.length}<p class="none xs muted">{t('accounts.theme.hub.noneHere')}</p>{/if}
			{/each}
		{/if}
	</div>
</div>

{#snippet addBtn()}
	<span class="cap" data-testid="themes-add"><IconButton icon="plus" label={t('accounts.theme.hub.add')} onclick={() => (addOpen = true)} /></span>
{/snippet}

{#snippet pageTools()}
	<span class="cap" data-testid="themes-refresh"><IconButton icon="refresh" label={offline ? `${t('accounts.theme.hub.refresh')}: ${t('plugins.offline')}` : t('accounts.theme.hub.refresh')} class="trefresh" disabled={refreshing || offline} aria-busy={refreshing || undefined} onclick={refresh} /></span>
	<span class="cap" data-testid="themes-filter"><Menu label={t('plugins.filter')} variant="icon" icon="sliders" items={filterItems} width={220} align="end" /></span>
	<span class="cap" data-testid="themes-mode"><IconButton icon={modeNow.icon} label={t(modeNow.label)} onclick={nextMode} /></span>
	{#if updates.length && canManage}<span class="cap bextra" data-testid="themes-update-all">{#if phone}<IconButton icon="download" label={t('plugins.updateN', { n: updates.length })} disabled={!!busy || offline} onclick={updateAll} />{:else}<Button icon="download" disabled={!!busy || offline} title={offTip} onclick={updateAll}>{t('plugins.updateN', { n: updates.length })}</Button>{/if}</span>{/if}
{/snippet}

<!-- The theme window: the live preview, who made it and how to reach them, the version and About, and the actions. -->
<Sheet bind:open={modalOpen} size="lg" placement={phone ? 'full' : 'center'} title={sel?.name ?? ''} hideTitle onclose={() => void focusTile(openKey)}>
	{#if sel}
		{@const contact = contactOf(sel)}
		<div class="twin" data-testid="theme-detail" data-id={sel.key}>
			<div class="prev">{@render thumb(sel, true)}</div>
			<header class="thead">
				<div class="who">
					<h2 class="tname" dir="auto">{sel.name}</h2>
					<div class="tdevs small">
						{#if isOurs(sel)}<a class="dev" href={devLink('HolyArrs')} target="_blank" rel="noopener noreferrer"><Avatar name="HolyArrs" src={devPicture('HolyArrs')} bare size={20} />HolyArrs</a>{:else if sel.author && profileOf(sel)}<a class="dev" href={profileOf(sel)} target="_blank" rel="noopener noreferrer" data-testid="theme-maker"><Avatar name={sel.author} size={20} /><span class="dn" dir="auto">{sel.author}</span></a>{:else if sel.author}<span class="dev"><Avatar name={sel.author} size={20} /><span class="dn" dir="auto">{sel.author}</span></span>{/if}
						{#if contact}{#if contact.startsWith('https://')}<a class="ct" href={contact} target="_blank" rel="noopener noreferrer"><Icon name="mail" size={14} />{t('accounts.theme.hub.contact')}</a>{:else}<button type="button" class="ct" title={contact} onclick={() => copyContact(contact)}><Icon name={copied ? 'check' : 'mail'} size={14} />{copied ? t('plugins.copied') : t('accounts.theme.hub.contact')}</button>{/if}{/if}
					</div>
					<div class="xs muted tmeta">{#if mainCat(sel)}<span class="cat">{mainCat(sel)}</span>{/if}{#if sel.kind === 'builtin'}<span class="bi">{t('accounts.theme.hub.builtIn')}</span>{:else if sel.kind === 'pack' && sel.row?.source !== 'unsigned'}<span class="bi" data-testid="theme-signed">{t('plugins.signed')}</span>{/if}{#if customized(sel)}<span class="bi cz">{t('accounts.theme.hub.customized')}</span>{/if}{@render modeTag(modeOf(sel))}<span class="mono">{t('accounts.theme.hub.version', { v: sel.version })}</span></div>
				</div>
				<div class="tacts">{@render acts(sel)}</div>
				<span class="shut"><IconButton icon="x" label={t('ui.sheet.close')} variant="tinted" size="sm" tooltip={false} onclick={() => (modalOpen = false)} /></span>
			</header>
			<section class="tabout"><h3>{t('accounts.theme.hub.description')}</h3><p class="small" dir="auto">{about(sel)}</p></section>
		</div>
	{/if}
</Sheet>


<Sheet bind:open={removeOpen} size="sm" title={removing ? (removing.kind === 'mine' ? t('accounts.theme.deleteAsk', { name: removing.name }) : t('accounts.theme.packRemoveTitle', { name: removing.name })) : ''} description={removing?.kind === 'mine' ? '' : t('accounts.theme.packRemoveBody')}>
	<div class="confirm-actions">
		<Button variant="plain" onclick={() => (removeOpen = false)}>{t('accounts.theme.cancel')}</Button>
		<Button variant="destructive" onclick={remove} data-testid="theme-remove-confirm">{removing?.kind === 'mine' ? t('accounts.theme.delete') : t('accounts.theme.packRemove')}</Button>
	</div>
</Sheet>

<ThemeAddSheet bind:open={addOpen} bind:back={addBack} {canManage} {reload} starts={items.filter((i) => i.installed && i.file).map((i) => ({ key: i.key, name: i.name, file: shownFile(i) ?? i.file! }))} activeKey={selected} ownNames={ownThemes.list.map((o) => o.theme.name)} onstep={() => (sheet = 'ai')} oncreated={(r) => ((editFile = r.theme), (editInfo = { name: r.theme.name, author: r.theme.author || session.s.name, cats: [], builtin: false, customized: false, version: r.theme.version, owned: true, modes: r.theme.light && r.theme.dark ? 'both' : r.theme.dark ? 'dark' : 'light' }), (editLive = false), (editKey = `mine:${r.id}`), (editMine = r.id), (editCopy = false), (editBlurb = r.theme.description ?? ''), (editing = true))} />
<ThemeEditor bind:open={editing} copy={editCopy} blurb={editBlurb} file={editFile} info={editInfo} live={editLive} key={editKey} mineId={editMine} />
<ThemeSheets bind:show={sheet} onback={() => ((sheet = ''), (addBack = 'ai'), (addOpen = true))} onimport={() => ((sheet = ''), (addBack = 'import-ai'), (addOpen = true))} sharing={sheet === 'share' ? (shareFile ?? activeTheme()) : null} />

<style>
	/* Copied from the Plugins page (routes/add-ons/+page.svelte): toolbar, chips, cards, large tiles and list rows. */
	.hub { container-type: inline-size; }
	.ptools { position: relative; z-index: 2; grid-column: 1 / -1; display: flex; flex-wrap: nowrap; align-items: center; gap: 8px; }
	.ptools :global(.dlfind) { flex: 1 1 260px; min-width: 0; }
	/* On a phone the search and its buttons share one row. */
	.ptools.phone { gap: 6px; }
	.ptools.phone :global(.dlfind) { flex: 1 1 0; min-width: 0; }
	/* The buttons leave no room for typed words: while there are any, the search takes the whole line and the buttons move under it. */
	.ptools.phone:has(:global(.dlfind.has)) { flex-wrap: wrap; }
	.ptools.phone :global(.dlfind.has) { flex-basis: 100%; }
	.ptools.phone .cap { height: 52px; padding: 3px; }
	.ptools.phone .cap :global(.ui-ibtn), .ptools.phone .cap :global(.trigger) { width: 38px; }
	.ptools.phone :global(.kb), .ptools.phone :global(.note) { display: none; }
	/* While typing, the tools step aside so the words have the whole row. */
	.ptools.phone:has(:global(.dlfind:focus-within:not(.has))) .cap { display: none; }
	.pfind { display: contents; }
	@media (min-width: 768px) { .ptools { display: none; } }
	.cap { display: flex; flex: none; align-items: center; gap: 2px; height: 52px; box-sizing: border-box; padding: 3px; border: 1px solid var(--line); border-radius: calc(14px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--surface-1) 72%, transparent); -webkit-backdrop-filter: blur(18px) saturate(1.4); backdrop-filter: blur(18px) saturate(1.4); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.06), 0 6px 20px -10px rgb(0 0 0 / 0.35); }
	.cap :global(.ui-ibtn), .cap :global(.trigger) { width: 44px; height: 44px; border-radius: var(--r-btn); }
	:global(:is(.btools, .blead)) .cap { height: 44px; padding: 0; border: 1px solid transparent; border-radius: var(--r-pill); background: color-mix(in srgb, var(--surface-2) 70%, transparent); -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); box-shadow: 0 8px 24px rgb(0 0 0 / 0.18), 0 0 0 0.5px color-mix(in srgb, var(--text) 14%, transparent); }
	:global(:is(.btools, .blead)) .cap :global(.ui-ibtn), :global(:is(.btools, .blead)) .cap :global(.trigger) { width: 44px; height: 44px; border-radius: var(--r-pill); }
	:global(:is(.btools, .blead)) .cap :global(.ui-btn) { height: 42px; padding-inline: 16px; border: 0; border-radius: var(--r-pill); background: none; box-shadow: none; }
	.ptools .cap :global(.ui-btn) { height: 44px; border-radius: var(--r-btn); }
	:global(.ui-srow.tabs) { grid-column: 1 / -1; margin-block: calc(var(--s-1) * -1); }
	.offnote { grid-column: 1 / -1; margin: 0; }
	.plist { grid-column: 1 / -1; outline: none; container-type: inline-size; }

	.sech { margin: var(--s-4) 0 var(--s-1); font-size: 15px; font-weight: 600; letter-spacing: normal; }
	.sech:first-child { margin-top: 0; }
	.none { margin: 0 0 var(--s-4); }
	.tiles { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s-3); }
	.tiles.cards { padding: 12px 8px 16px; margin-inline: -8px; grid-template-columns: repeat(auto-fill, minmax(min(var(--cw), 100%), 1fr)); align-items: stretch; }
	.tiles.cards.large { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--s-4); }
	@container (max-width: 640px) { .tiles.cards.large { grid-template-columns: minmax(0, 1fr); } }
	.tiles.cards:not(.large) { grid-auto-rows: 1fr; }
	.lmedia { display: block; width: 100%; height: 100%; }
	.lmedia :global(.tmini) { width: 100%; height: 100%; }
	.tdown { display: none; }
	:global(.card.tagdown) .tin { display: none; }
	:global(.card.tagdown) .tdown { display: flex; height: 18px; align-items: center; }
	:global(.card.tagdown) .tdown .tag:first-child { margin-left: 0; }
	:global(.card.tagdown) .otext { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 1; line-clamp: 1; overflow: hidden; }
	.tile { position: relative; min-width: 0; margin: 0; } /* A stray list gap pushed every card after the first down; all cards share one top. */
	.card.big .bfoot, .card.c9 .ft { margin-top: auto; }
	.open { position: absolute; inset: 0; z-index: 0; border: 0; padding: 0; background: none; border-radius: inherit; cursor: pointer; outline: none; }
	.pic { flex: none; width: var(--pic); height: var(--pic); border-radius: calc(var(--pic) * 0.23); object-fit: contain; pointer-events: none; }
	.pname { margin: 0; font: var(--t-headline); font-size: 15px; font-weight: 600; letter-spacing: normal; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.one { margin: 2px 0 0; color: var(--text-muted); display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
	.by { display: inline-flex; align-items: center; gap: 6px; margin: 0; color: var(--text-muted); min-width: 0; overflow: hidden; white-space: nowrap; }
	.bn { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.cat { justify-self: start; display: inline-flex; align-items: center; background: color-mix(in srgb, var(--accent) 16%, var(--surface-2)); color: var(--text); white-space: nowrap; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.tag { display: inline-flex; align-items: center; margin-left: 6px; vertical-align: 2px; background: color-mix(in srgb, var(--accent) 16%, var(--surface-2)); color: var(--text); height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }

	.card { display: grid; align-items: center; align-content: start; gap: 4px var(--s-2); padding: var(--s-3); overflow: hidden; }
	.card > :not(.open) { position: relative; pointer-events: none; min-width: 0; }
	.card .st { pointer-events: auto; z-index: 1; justify-self: end; display: inline-flex; }
	.card .pname { grid-area: nm; white-space: normal; overflow-wrap: anywhere; line-height: 20px; height: 40px; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
	.card .one { grid-area: ds; margin: 0; line-height: 18px; height: 36px; }
	.card .cats { grid-area: ct; display: flex; align-items: center; gap: 6px; min-width: 0; } .card .by { grid-area: by; }
	/* The large tile: the name on its own line, then the author and the badges in one row that wraps, so nothing overlaps. */
	.card.big .bhead .pname, .card.big .bhead .by, .card.big .bhead .cat { grid-area: auto; }
	.bmeta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px var(--s-2); min-width: 0; }
	.st { display: inline-flex; align-items: center; gap: 8px; }
	@media (max-width: 767px), (pointer: coarse) { .st .abox { height: 44px; } }
	.bi.cz { box-shadow: none; background: color-mix(in srgb, var(--accent) 18%, transparent); color: var(--text); }
	.bi { display: inline-flex; align-items: center; box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text-muted); white-space: nowrap; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.c9 { grid-template-columns: minmax(0, 1fr); grid-template-areas: 'th' 'ct' 'nm' 'ds' 'by' 'ft'; }
	/* The live mini-render on top of each card, 16:9. */
	.thumb { grid-area: th; display: block; min-width: 0; border-radius: calc(14px * var(--radius-scale, 1)); overflow: hidden; box-shadow: 0 0 0 1px var(--line), 0 8px 20px -12px rgb(0 0 0 / 0.5); }
	.card.c9 .thumb { margin-bottom: 8px; }
	.card.big .thumb { margin: 0 calc(-1 * var(--s-4)); border-radius: 0; box-shadow: none; }
	.thumb.big { border-radius: var(--r-card); }
	/* Cards view: the shared add-on card; the icon spot is a square crop of the live preview. */
	.tpic { display: block; position: relative; overflow: hidden; background: var(--surface-2); }
	.tpic :global(.tmini) { position: absolute; top: 0; left: 50%; width: calc(var(--pic) * 16 / 9); translate: -50% 0; }
	.chips .dlc { flex: none; text-overflow: clip; }
	.chips .dnum { display: inline-flex; align-items: center; gap: 3px; }
	.card.c9 .ft { grid-area: ft; display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; }
	.card.s3 { border-radius: calc(22px * var(--radius-scale, 1)); padding: 16px; background: var(--surface-1); box-shadow: inset 0 0 0 5px var(--surface-2), inset 0 0 0 6px var(--line), inset 0 7px 0 -1px rgb(255 255 255 / 0.05), 0 0 0 1px var(--line), 0 14px 32px -20px rgb(0 0 0 / 0.45); }
	.card.s4 { background: linear-gradient(180deg, color-mix(in srgb, var(--accent) 12%, var(--surface-1)) 0%, var(--surface-1) 45%); }
	.card.s3 :global(.pic) { box-shadow: 0 0 0 1px rgb(0 0 0 / 0.08), 0 4px 10px -4px rgb(0 0 0 / 0.35); }
	.card { transition: box-shadow 200ms ease, background-color 200ms ease; }
	.card:is(:hover, :has(.open:focus-visible)) { z-index: 2; background: var(--surface-2); }
	.card:has(.open:focus-visible) { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 3px; }
	.card > .udot { position: absolute; top: 12px; right: 12px; width: 9px; height: 9px; border-radius: 50%; background: var(--accent); box-shadow: 0 0 0 2px var(--surface-1); }
	.udot.inl { display: inline-block; width: 7px; height: 7px; margin-left: 6px; border-radius: 50%; background: var(--accent); vertical-align: middle; }

	.card.big { display: flex; flex-direction: column; align-items: stretch; gap: var(--s-3); padding: 0 var(--s-4) var(--s-4); }
	.bhead { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; min-width: 0; }
	.card.big .bhead .pname { grid-column: 1 / -1; font-size: 18px; line-height: 24px; }
	.card.big .full { margin: 0; color: var(--text-muted); line-height: 20px; }
	.bfoot { display: flex; flex-wrap: nowrap; align-items: center; gap: var(--s-2); min-width: 0; }
	.chips { flex: 1 1 auto; min-width: 0; display: flex; flex-wrap: nowrap; gap: 4px; height: 22px; overflow: hidden; }
	.chips .chip { display: inline-flex; align-items: center; flex: none; background: var(--surface-2); color: var(--text-muted); white-space: nowrap; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	/* A plain fact, not a status: no dot (app.css .chip draws one). */
	.chips .chip::before { content: none; }
	.chips .dshort, .chips:global(.sdate) .dlong { display: none; }
	.chips:global(.sdate) .dshort { display: inline; }
	.chips :global(.chip[hidden]) { display: none; }
	.ft .st, .bfoot .st { flex: none; max-width: 60%; margin-inline-start: auto; }
	.st .nchip { display: inline-block; height: 22px; line-height: 22px; padding: 0 8px; border-radius: var(--r-pill); background: var(--surface-2); }

	.lrows { list-style: none; margin: 0; padding: 4px; display: grid; gap: 6px; }
	.lhead { display: grid; gap: var(--s-3); padding: 0 14px; grid-template-columns: 32px minmax(0, 2fr) minmax(0, 1fr) minmax(0, 1fr) 64px 84px 136px; }
	/* Every column but Name is centred over its values. */
	.lhead > :nth-child(n + 3):not(:last-child) { text-align: center; }
	@container (max-width: 560px) {
		.lhead { display: none; }
	}
	.get { display: inline-flex; align-items: center; justify-content: center; gap: 5px; height: 32px; padding: 0 14px; border: 0; border-radius: var(--r-pill); background: var(--accent-fill, var(--accent)); color: var(--on-accent, #fff); font: inherit; font-size: 13px; font-weight: 600; white-space: nowrap; cursor: pointer; }
	.get:hover:not(:disabled) { filter: brightness(1.08); }
	.get:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.get:disabled { opacity: 0.55; cursor: default; }
	.get.step { cursor: default; color: var(--ok-text, var(--text)); background: transparent; box-shadow: inset 0 0 0 1px var(--line); filter: none; }
	.need { color: var(--text-muted); }
	.spin { width: 12px; height: 12px; border-radius: 50%; border: 2px solid currentColor; border-right-color: transparent; animation: pspin 0.8s linear infinite; }
	@keyframes pspin { to { transform: rotate(360deg); } }
	@media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
	/* The refresh arrow turns while the list is fetched, as on Plugins. */
	:global(.trefresh[aria-busy='true'] svg) { animation: tspin 0.9s linear infinite; }
	@keyframes tspin { to { transform: rotate(1turn); } }
	@media (prefers-reduced-motion: reduce) { :global(.trefresh[aria-busy='true'] svg) { animation: none; } }
	.confirm-actions { display: flex; justify-content: flex-end; gap: var(--s-2); margin-top: var(--s-4); }
	/* The theme window. */
	.twin { display: grid; gap: var(--s-4); min-width: 0; }
	.thead { display: flex; align-items: flex-start; gap: var(--s-3); min-width: 0; }
	.thead .who { display: grid; gap: 6px; min-width: 0; flex: 1; }
	.tname { margin: 0; font: var(--t-headline); font-size: 22px; font-weight: 650; overflow-wrap: anywhere; }
	.tdevs { display: flex; flex-wrap: wrap; align-items: center; gap: 6px var(--s-3); }
	.dev { display: inline-flex; align-items: center; gap: 6px; color: var(--text); text-decoration: none; }
	.dev .dn { min-width: 0; overflow-wrap: anywhere; }
	a.dev:hover { text-decoration: underline; }
	.ct { display: inline-flex; align-items: center; gap: 5px; height: 26px; padding: 0 10px; border: 0; border-radius: var(--r-pill); background: var(--surface-2); box-shadow: 0 0 0 1px var(--line); color: var(--text); font: inherit; font-size: 12px; text-decoration: none; cursor: pointer; }
	.tmeta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px var(--s-2); }
	.shut { flex: none; }
	.thead .tacts { flex: none; margin-inline-start: auto; align-self: flex-start; }
	.tacts { display: flex; flex-wrap: wrap; gap: var(--s-2); }
	.tacts :global(.ui-btn) { height: 32px; min-height: 32px; padding: 0 14px; border-radius: var(--r-btn); font-size: 13px; font-weight: 600; }
	.tabout { display: grid; gap: var(--s-2); }
	.tabout h3 { margin: 0; font-size: 12px; font-weight: 600; color: var(--text-muted); }
	.tabout p { margin: 0; overflow-wrap: anywhere; }
	/* The theme window's extra part: the preview beside light/dark and accent. */
	/* No icon in the theme window: the live preview is the picture. */
	:global(.ui-sheet:has(.wextra .thumb.big) .dhead > .pic) { display: none; }
	:global(.ui-sheet.lg:has(.info.pv11)) { --w: 760px; }

	/* Symmetry pass. Scale: 4 8 12 16 24 32. Radii: cards --r-modal, rows --r-card, thumbs = card radius − 16px padding, tags --tag-r.
	   Controls: 32 (Use, close), 36 (editor footer), 44 (touch). Tags 20. Icons in 32px buttons 16. */
	.card.s3 { border-radius: var(--r-modal); }
	.card.c9 .thumb { border-radius: max(4px, calc(var(--r-modal) - 16px)); }
	.card.c9 .ft { margin-top: 4px; }
	.cat, .bi, .bi.cz { display: inline-flex; align-items: center; background: transparent; box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text-muted); height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.chips .chip { height: 20px; line-height: 20px; }
	.get :global(svg) { width: 16px; height: 16px; }
	.lrows { gap: var(--s-2); }
	.ct { height: auto; padding: 0; background: none; box-shadow: none; color: var(--accent-text); font-weight: 600; }
	.ct:hover { text-decoration: underline; }
	:global(.ui-sheet:has(.twin)) :global(.body) { padding: 20px 9px var(--s-6); scrollbar-gutter: stable both-edges; } /* 9px + the 15px gutter on each side = 24px, both sides alike */ /* the hidden title row adds 4px on top */
	@media (max-width: 560px) { :global(.ui-sheet:has(.twin)) :global(.body) { padding: 12px var(--s-4) var(--s-4); } }
	.mtag { flex: none; display: inline-flex; align-items: center; justify-content: center; gap: 2px; height: 20px; padding: 0 6px; margin-inline-start: auto; border-radius: var(--r-pill); box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text-muted); }
	/* The card's More menu: a compact, solid popover (portalled so the card's blur and clipping never touch it). */
	.get { user-select: none; -webkit-user-select: none; }
</style>
