<!-- The theme editor: a window over the dimmed page with a live preview of the theme, a close-up of where each colour is used, and five pages of settings (Colours, Text & shape, Effects, Background, Logo). -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import ThemeMini from './ThemeMini.svelte';
	import EditorInfo, { type EditInfo } from './EditorInfo.svelte';
	import ColoursPage from './options/colours/ColoursPage.svelte';
	import { partLabel, spotIn, zoomTo, type Rect } from './editor-spot.ts';
	import BgOptions from './options/background/BgOptions.svelte';
	import EffectsOptions from './options/effects/EffectsOptions.svelte';
	import TextShapeOptions from './options/text-shape/TextShapeOptions.svelte';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { untrack } from 'svelte';
	import { fileOK, fontState, LIMITS, mediaUrl, newBg, newLogo, newParts, putFile, type Custom } from './theme-custom.svelte.ts';
	import LogoOptions from './options/logo/LogoOptions.svelte';
	import LogoMarks from './options/logo/LogoMarks.svelte';
	import { AUTO_KEYS, AUTO_PARENT, assetUrl, autoColour, BUILT_IN, checkTheme, contrast, formatColour, hasHat, hatOf, keepFiles, parseColour, SCHEMA, type Mode, type ThemeFile } from './theme-file.ts';
	import { themeModes, FONTS } from './theme-apply.ts';
	import { fishCount } from './particles-aquarium.ts';
	import { rainLevel } from './particles-citynight.ts';
	import { snowLevel } from './snow.ts';
	import { activeTheme, dropOwnTheme, keepOwnTheme, pickKey, previewTheme, setThemePick, switchTheme, theme } from './theme.svelte.ts';
	import { clearOverride, setOverride } from './theme-overrides.svelte.ts';

	// Save keeps the changes on the theme itself (your own theme on the server, any other as this theme's own changes on this
	// device, reset from the theme's menu). Save as new theme makes a separate copy. copy: start as a copy (Save makes a new theme).
	let { open = $bindable(false), copy = false, blurb = '', file: given, info, live = true, key: ovKeyGiven, mineId }: { open?: boolean; copy?: boolean; /** The description the theme window shows, for themes without their own. */ blurb?: string; /** The theme being customized (the switch to it may not have landed yet). */ file?: ThemeFile; /** What the info card in the close-up box shows. */ info?: EditInfo; /** The edited theme is the one in use (only then does the app around follow the edit). */ live?: boolean; /** Its overrides key. */ key?: string; /** Its own-theme id, when it is one of yours. */ mineId?: number } = $props();

	let base = $state<ThemeFile>(activeTheme());
	let mine = $state(0);
	// Name and description belong to the author; only your own themes (or a new copy) can change them.
	let naming = $state(false);
	// Hovering a colour lights up where it is used in the live preview and zooms the close-up box onto it.
	let spotNone = $state(false);
	let pw = $state(0), zw = $state(0), zh = $state(0);
	let spots = $state<Rect[]>([]);
	let spotKey = $state('');
	let focusLabel = $state('');
	const main = $derived(spots[0] ?? null);
	const previewStage = () => panel?.querySelector<HTMLElement>('[data-testid=theme-editor-preview] .stage') ?? null;
	// Leaving a swatch clears the close-up a moment later, so moving to the next swatch pans the same close-up instead of fading it out and in.
	let spotTimer: ReturnType<typeof setTimeout> | undefined;
	let hoverKey = $state('');
	function spot(key: string) {
		clearTimeout(spotTimer);
		hoverKey = key;
		if (!key) { spotTimer = setTimeout(() => spotNow(''), 140); return; }
		spotNow(key);
	}
	function spotNow(key: string) {
		focusLabel = key ? cname(key) : '';
		const stage = previewStage();
		if (!stage) return;
		const r = spotIn(stage, key);
		spots = r.spots;
		spotNone = r.none;
		spotKey = key;
	}
	const FONT_OPTS = $derived([{ value: 'geist', label: 'Geist' }, { value: 'anton', label: 'Anton' }, { value: 'chakra', label: 'Chakra Petch' }, { value: 'vt323', label: 'VT323' }, { value: 'serif', label: 'Serif' }, { value: 'system', label: t('accounts.theme.system') }]);
	// Five pages instead of one long scroll; the last one used comes back next time.
	const PAGE_IDS = ['colours', 'text', 'effects', 'background', 'logo'];
	const PAGES = $derived(PAGE_IDS.map((value) => ({ value, label: t('accounts.theme.ed.page.' + value) })));
	const PAGE_KEY = 'holyarrs.theme-editor.page';
	let page = $state(((p) => (PAGE_IDS.includes(p) ? p : 'colours'))((typeof localStorage !== 'undefined' && localStorage.getItem(PAGE_KEY)) || 'colours'));
	$effect(() => { try { localStorage.setItem(PAGE_KEY, page); } catch { /* private mode: the page is simply not remembered */ } });
	const canName = $derived(!!mine || copy || naming);
	let draft = $state<ThemeFile>(copyOf(activeTheme(), 0));
	let editMode = $state<Mode>('light');
	let busy = $state(false);
	let panel = $state<HTMLElement | null>(null);
	const modes = $derived(themeModes(draft));
	const hatVars = $derived.by(() => { const h = hatOf(draft, editMode); return h ? [`--logo-hat: url("${h.anim}")`, `--logo-hat-still: url("${h.still}")`] : []; });
	const logoVars = $derived(SCHEMA.palette.filter((k) => k.startsWith('logo-')).map((k) => `--${k}: ${draft[editMode]?.[k] ?? (BUILT_IN[0][editMode] as Record<string, string>)?.[k]}`).concat(hatVars).join(';'));
	// The small preview shows only the mode being edited; the page itself stays in the mode in use.
	const shownDraft = $derived.by(() => {
		const d = $state.snapshot(draft) as ThemeFile;
		return { ...d, light: editMode === 'light' ? d.light : undefined, dark: editMode === 'dark' ? d.dark : undefined };
	});
	const modeTabs = $derived(modes.map((m) => ({ value: m, label: t(m === 'light' ? 'accounts.theme.light' : 'accounts.theme.dark') })));

	// Opening takes a fresh copy of the theme in use; closing puts the picked theme back on the page.
	$effect(() => {
		if (!open) return;
		untrack(() => {
			base = given ?? activeTheme();
			mine = copy ? 0 : given ? (mineId ?? 0) : theme.mine;
			naming = false;
			// Changes to a theme you did not make keep its name and id: they belong to that theme.
			draft = copyOf(base, copy ? 0 : 1);
			editMode = draft[theme.value] ? theme.value : themeModes(draft)[0];
			initAuto();
		});
		// The dialog itself takes focus: nothing in the colour grid lights up until someone points at it or tabs to it.
		queueMicrotask(() => panel?.focus());
		return () => previewTheme(null);
	});
	$effect(() => {
		if (open && live) previewTheme($state.snapshot(draft) as ThemeFile);
	});

	function copyOf(f: ThemeFile, own: number): ThemeFile {
		const c = structuredClone($state.snapshot(f)) as ThemeFile;
		c.description ??= '';
		if (!own) {
			keepFiles(c);
			const slug = c.name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 28) || 'theme';
			c.id = `${slug}-${Math.random().toString(36).slice(2, 8)}`;
			c.name = `${c.name} 2`.slice(0, SCHEMA.nameMax);
			c.author = '';
			// The copy is yours: the first maker's links stay behind.
			delete c.github;
			delete c.contact;
		}
		return c;
	}

	// <input type=color> takes #rrggbb only; a see-through colour keeps its alpha.
	function hexOf(v: string): string {
		const c = parseColour(v);
		return c ? formatColour([c[0], c[1], c[2], 1]) : '#000000';
	}
	function setColour(key: string, hex: string) {
		const old = parseColour(draft[editMode]![key]);
		const c = parseColour(hex);
		if (!c) return;
		draft[editMode]![key] = formatColour([c[0], c[1], c[2], old?.[3] ?? 1]);
		if (autoOn[editMode]) autoOn[editMode][key] = false;
		followAuto(editMode);
	}

	// The 17-colour plan: some colours follow a parent colour (Auto) until the theme sets them.
	const cname = (k: string) => t('accounts.theme.c.' + k);
	let autoOn = $state<Record<string, Record<string, boolean>>>({});
	function palOf(m: Mode) {
		const p = draft[m] as Record<string, string>;
		return Object.fromEntries(SCHEMA.palette.map((k) => [k, parseColour(p?.[k] ?? (BUILT_IN[0][m] as Record<string, string>)?.[k])]));
	}
	const autoOf = (k: string, m: Mode) => formatColour(autoColour(k, palOf(m), m));
	function initAuto() {
		const out: Record<string, Record<string, boolean>> = {};
		for (const m of themeModes(draft)) {
			out[m] = {};
			const p = draft[m] as Record<string, string>;
			for (const k of AUTO_KEYS) {
				const v = p[k];
				out[m][k] = v === undefined || v.toLowerCase() === autoOf(k, m).toLowerCase();
			}
		}
		autoOn = out;
		for (const m of themeModes(draft)) followAuto(m);
	}
	/** Auto colours take their parent's new value; order matters (accent text and on accent read the accent and surfaces). */
	function followAuto(m: Mode) {
		const p = draft[m] as Record<string, string> | undefined;
		if (!p) return;
		for (const k of ['surface-3', 'line-strong', 'inverse', 'scrim', 'accent-text', 'on-accent']) if (autoOn[m]?.[k]) p[k] = autoOf(k, m);
	}
	function toAuto(k: string) {
		if (!autoOn[editMode]) autoOn[editMode] = {};
		autoOn[editMode][k] = true;
		followAuto(editMode);
	}

	const colOf = (k: string) => draft[editMode]?.[k] ?? (BUILT_IN[0][editMode] as Record<string, string>)?.[k] ?? '#000000';
	const isLinked = (k: string) => AUTO_KEYS.includes(k) && !!autoOn[editMode]?.[k];
	// A person's own background, logo decoration, particles and fonts (theme "custom"; the files stay in this browser).
	const cu = (): Custom => (draft.custom ??= {});
	let upErr = $state('');
	function pickFile(accept: string, multiple = false): Promise<File[]> {
		return new Promise((res) => {
			const i = document.createElement('input');
			i.type = 'file';
			i.accept = accept;
			i.multiple = multiple;
			i.onchange = () => res([...(i.files ?? [])]);
			i.click();
		});
	}
	async function store(f: File | undefined, kind: Parameters<typeof fileOK>[1]): Promise<string> {
		if (!f) return '';
		const e = fileOK(f, kind);
		upErr = e;
		if (e) return '';
		return putFile(f);
	}
	// Background, per mode (follows the Light/Dark switch).
	const bgm = $derived(draft.custom?.bg?.[editMode]);
	// The theme's own picture (built-ins and packs keep it under backdrop), shown as the picked Picture until one of your own replaces it.
	const themePic = $derived.by(() => { const b = draft.backdrop?.[editMode]; return typeof b?.image === 'string' ? assetUrl(base, b.image) : ''; });
	const bgView = $derived<typeof bgm>(bgm ?? (themePic ? { ...newBg(), type: 'picture', wash: Math.min(80, Number(draft.backdrop?.[editMode]?.wash ?? 40)) } : undefined));
	const bgUrl = $derived(bgm?.file ? mediaUrl(bgm.file) : bgView?.type === 'picture' ? themePic : '');
	function bgSet<K extends keyof ReturnType<typeof newBg>>(k: K, v: ReturnType<typeof newBg>[K]) {
		const c = cu();
		c.bg ??= {};
		c.bg[editMode] ??= bgView ? { ...bgView } : newBg();
		c.bg[editMode]![k] = v;
	}
	async function bgUpload(files: File[]) {
		const f = files[0];
		if (!f) return;
		const video = /\.(mp4|webm)$/i.test(f.name);
		const key = await store(f, video ? 'video' : 'image');
		if (!key) return;
		bgSet('file', key);
		bgSet('type', video ? 'video' : 'picture');
	}
	function bgDrop(e: DragEvent) {
		e.preventDefault();
		bgUpload([...(e.dataTransfer?.files ?? [])]);
	}
	const POS = ['0% 0%', '50% 0%', '100% 0%', '0% 50%', '50% 50%', '100% 50%', '0% 100%', '50% 100%', '100% 100%'];
	// Readability: Text against the picture's average colour under the wash.
	let avg = $state<[number, number, number] | null>(null);
	$effect(() => {
		const u = bgm && bgm.type !== 'none' ? mediaUrl(bgm.file) : '';
		avg = null;
		if (!u) return;
		const el = bgm!.type === 'video' ? Object.assign(document.createElement('video'), { muted: true, src: u, preload: 'auto' }) : Object.assign(new Image(), { src: u });
		const read = () => {
			try {
				const c = Object.assign(document.createElement('canvas'), { width: 8, height: 8 });
				const g = c.getContext('2d')!;
				g.drawImage(el as CanvasImageSource, 0, 0, 8, 8);
				const d = g.getImageData(0, 0, 8, 8).data;
				let r = 0, gg = 0, b = 0;
				for (let i = 0; i < d.length; i += 4) { r += d[i]; gg += d[i + 1]; b += d[i + 2]; }
				avg = [r / 64, gg / 64, b / 64];
			} catch { avg = null; }
		};
		if (el instanceof HTMLVideoElement) el.addEventListener('loadeddata', read, { once: true });
		else el.addEventListener('load', read, { once: true });
	});
	const readable = $derived.by(() => {
		if (!avg || !bgm) return 0;
		const pg = parseColour(draft[editMode]?.bg) ?? [0, 0, 0, 1];
		const tx = parseColour(draft[editMode]?.text) ?? [255, 255, 255, 1];
		const w = bgm.wash / 100;
		const mixed = [pg[0] * w + avg[0] * (1 - w), pg[1] * w + avg[1] * (1 - w), pg[2] * w + avg[2] * (1 - w), 1];
		return Math.round(contrast(tx, mixed) * 10) / 10;
	});
	function fixWash() {
		if (!bgm) return;
		let w = bgm.wash;
		const pg = parseColour(draft[editMode]?.bg) ?? [0, 0, 0, 1];
		const tx = parseColour(draft[editMode]?.text) ?? [255, 255, 255, 1];
		while (w < 80 && avg) {
			const k = w / 100;
			if (contrast(tx, [pg[0] * k + avg[0] * (1 - k), pg[1] * k + avg[1] * (1 - k), pg[2] * k + avg[2] * (1 - k), 1]) >= 4.5) break;
			w += 5;
		}
		bgSet('wash', Math.min(80, w));
	}
	// Logo decoration.
	const lg = $derived(draft.custom?.logo);
	const ownLogo = $derived(!!lg?.on);
	const logoChoice = $derived(ownLogo ? '__own' : draft.effects.logo);
	function setLogoChoice(v: string) {
		if (v === '__own') {
			const c = cu();
			c.logo ??= newLogo();
			c.logo.on = true;
			draft.effects.logo = 'none';
		} else {
			if (draft.custom?.logo) draft.custom.logo.on = false;
			draft.effects.logo = v;
		}
	}
	async function logoUpload() {
		const key = await store((await pickFile('.png,.webp,.svg,image/png,image/webp,image/svg+xml'))[0], 'logo');
		if (key) { const c = cu(); c.logo ??= newLogo(); c.logo.file = key; c.logo.on = true; draft.effects.logo = 'none'; }
	}
	function logoReset() {
		if (draft.custom) delete draft.custom.logo;
		draft.effects.logo = base.effects.logo;
	}
	const nudgeLogo = (dx: number, dy: number) => { if (lg) { lg.x = Math.max(-60, Math.min(120, lg.x + dx)); lg.y = Math.max(-60, Math.min(120, lg.y + dy)); } };
	const decoVars = $derived(lg?.on && mediaUrl(lg.file) ? `--logo-deco: url("${mediaUrl(lg.file)}"); --logo-deco-size: ${lg.size}%; --logo-deco-x: ${lg.x}%; --logo-deco-y: ${lg.y}%; --logo-deco-rot: ${lg.rot}deg;` : '--logo-deco: none;');
	// What the Logo decoration block works with.
	const logoCtx = $derived({ lg, own: ownLogo, choice: logoChoice, choices: [{ value: 'none', label: t('accounts.theme.none') }, ...(hasHat(draft) ? [{ value: 'santa-hat', label: t('accounts.theme.logoSantaHat') }] : []), { value: '__own', label: t('accounts.theme.ed.yourOwn') }], setChoice: setLogoChoice, upload: logoUpload, reset: logoReset, drop: logoDrop, drag: logoDrag, key: logoKey, patch: (p: Partial<NonNullable<typeof lg>>) => { if (lg) Object.assign(lg, p); }, url: lg?.file ? mediaUrl(lg.file) : undefined, vars: `${logoVars};${decoVars}`, mode: editMode, mark: draft.effects.logo, title: t('accounts.theme.logoDecor') });
	function logoKey(e: KeyboardEvent) {
		const d = e.shiftKey ? 10 : 2;
		const m: Record<string, [number, number]> = { ArrowLeft: [-d, 0], ArrowRight: [d, 0], ArrowUp: [0, -d], ArrowDown: [0, d] };
		if (m[e.key]) { e.preventDefault(); nudgeLogo(...m[e.key]); }
	}
	function logoDrop(e: DragEvent) {
		e.preventDefault();
		const f = e.dataTransfer?.files?.[0];
		if (f) store(f, 'logo').then((key) => { if (key) { const c = cu(); c.logo ??= newLogo(); c.logo.file = key; c.logo.on = true; draft.effects.logo = 'none'; } });
	}
	let dragging = false;
	function logoDrag(e: PointerEvent) {
		if (!lg?.on) return;
		const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
		const move = (ev: PointerEvent) => {
			const s = lg.size / 100;
			lg.x = Math.round(((ev.clientX - box.left) / box.width) * 100 - (s * 100) / 2);
			lg.y = Math.round(((ev.clientY - box.top) / box.height) * 100 - (s * 100) / 2);
		};
		dragging = true;
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		move(e);
		const el = e.currentTarget as HTMLElement;
		const up = () => { dragging = false; el.removeEventListener('pointermove', move); el.removeEventListener('pointerup', up); };
		el.addEventListener('pointermove', move);
		el.addEventListener('pointerup', up);
	}
	// Particles.
	const pt = $derived(draft.custom?.particles);
	const ownParts = $derived(!!pt?.on);
	function setParticles(v: string) {
		if (v === '__own') {
			const c = cu();
			c.particles ??= newParts();
			c.particles.on = true;
			draft.effects.particles = 'none';
		} else {
			if (draft.custom?.particles) draft.custom.particles.on = false;
			draft.effects.particles = v;
		}
	}
	async function spriteUpload() {
		const files = (await pickFile('.png,.webp,.svg,image/png,image/webp,image/svg+xml', true)).slice(0, 3);
		const keys: string[] = [];
		for (const f of files) { const k = await store(f, 'sprite'); if (k) keys.push(k); }
		if (keys.length && pt) pt.files = [...pt.files, ...keys].slice(-3);
	}
	// Fonts: only on themes you own or a new copy.
	async function fontUpload(slot: 'display' | 'ui') {
		const f = (await pickFile('.woff2,.woff,.ttf,.otf'))[0];
		const key = await store(f, 'font');
		if (!key || !f) return;
		const c = cu();
		c.fonts ??= {};
		c.fonts[slot] = { file: key, name: f.name.replace(/\.[^.]+$/, '') };
	}
	function ftKey(e: KeyboardEvent, slot: 'display' | 'ui', opts: { value: string }[], i: number) {
		const d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
		const j = e.key === 'Home' ? 0 : e.key === 'End' ? opts.length - 1 : d ? (i + d + opts.length) % opts.length : -1;
		if (j < 0) return;
		e.preventDefault();
		(e.currentTarget as HTMLElement).parentElement?.querySelectorAll<HTMLButtonElement>('.ftile')[j]?.focus();
		// Arrows pick the font straight away; "Your own" opens the file picker only on Enter, Space or a click.
		if (opts[j].value !== '__own') setFont(slot, opts[j].value);
	}
	const fontVal = (slot: 'display' | 'ui') => (draft.custom?.fonts?.[slot] ? '__own' : slot === 'display' ? draft.type.display : draft.type.ui);
	function setFont(slot: 'display' | 'ui', v: string) {
		if (v === '__own') { if (!draft.custom?.fonts?.[slot]) fontUpload(slot); return; }
		if (draft.custom?.fonts) delete draft.custom.fonts[slot];
		if (slot === 'display') draft.type.display = v; else draft.type.ui = v;
	}
	function reset() {
		draft = copyOf(base, mine);
	}
	async function save(asNew = false) {
		if (asNew && !canName) {
			naming = true;
			draft.name = `${draft.name} 2`.slice(0, SCHEMA.nameMax);
			draft.description = '';
			queueMicrotask(() => panel?.querySelector<HTMLInputElement>('[data-testid=theme-editor-name]')?.select());
			return;
		}
		if (naming) asNew = true;
		const snap = $state.snapshot(draft) as ThemeFile;
		// Auto colours are left out so they keep following their parent colour.
		for (const m of ['light', 'dark'] as Mode[]) if (snap[m]) for (const k of AUTO_KEYS) if (autoOn[m]?.[k]) delete (snap[m] as Record<string, string>)[k];
		const c = checkTheme(asNew ? (naming ? { ...copyOf(snap, 0), name: snap.name, description: snap.description } : copyOf(snap, 0)) : snap);
		if (!c.ok) {
			toasts.push(t('accounts.theme.couldntSave'), 'fail', { body: c.error });
			return;
		}
		if (!asNew && !mine && !copy) {
			setOverride(ovKeyGiven ?? pickKey(theme), c.theme);
			if (live) {
				previewTheme(null);
				setThemePick({});
			}
			toasts.push(t('accounts.theme.ed.savedTo', { name: c.theme.name }), 'ok', { body: t('accounts.theme.ed.savedToBody') });
			open = false;
			return;
		}
		busy = true;
		try {
			const r = await keepOwnTheme(c.theme, asNew ? 0 : mine);
			// The server keeps no own media; this browser keeps it with the theme as its own changes.
			if (c.theme.custom) { r.theme.custom = c.theme.custom; setOverride(asNew ? `mine:${r.id}` : (ovKeyGiven ?? pickKey(theme)), r.theme); }
			// Saved without own pictures or fonts: older kept changes must not hide the saved theme.
			else if (!asNew) clearOverride(ovKeyGiven ?? pickKey(theme));
			if (live) {
				previewTheme(null);
				switchTheme({ id: r.theme.id, mine: r.id, file: r.theme });
			}
			toasts.push(t('accounts.theme.saved', { name: r.theme.name }), 'ok', { body: c.nudged.length ? t('accounts.theme.nudged') : undefined });
			open = false;
		} catch (e) {
			toasts.push(t('accounts.theme.couldntSave'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}
	async function remove() {
		if (!mine || !(await ask(t('accounts.theme.deleteAsk', { name: base.name }), { yes: t('accounts.theme.delete'), danger: true }))) return;
		busy = true;
		try {
			await dropOwnTheme(mine);
			toasts.push(t('accounts.theme.deleted'), 'ok');
			open = false;
		} catch (e) {
			toasts.push(t('accounts.theme.couldntSave'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}
	// The panel lives on <body> so a page's own layers (the sticky top bar) can never sit over its header.
	function toBody(node: HTMLElement) {
		document.body.appendChild(node);
		return { destroy: () => node.remove() };
	}
	function keys(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.stopPropagation();
			open = false;
		}
	}
</script>

{#snippet ftiles(slot: 'display' | 'ui', label: string, opts: { value: string; label: string }[])}
	{@const cur = fontVal(slot)}
	<div class="line">
		<span id="th-ft-{slot}">{label}</span>
		<div class="ftiles" role="radiogroup" aria-labelledby="th-ft-{slot}" data-testid="theme-editor-font-{slot}">
			{#each opts as o, i (o.value)}
				{@const on = o.value === cur}
				<button type="button" class="ftile" role="radio" aria-checked={on} tabindex={on || (!opts.some((x) => x.value === cur) && i === 0) ? 0 : -1} title={o.label} onclick={() => setFont(slot, o.value)} onkeydown={(e) => ftKey(e, slot, opts, i)}>
					{#if o.value === '__own'}
						<span class="ft-aa ft-ico" aria-hidden="true"><Icon name={draft.custom?.fonts?.[slot] ? 'upload' : 'plus'} size={18} /></span>
					{:else}
						<span class="ft-aa" aria-hidden="true" style:font-family={FONTS[o.value] ?? 'inherit'}>Aa</span>
					{/if}
					<span class="ft-n">{o.label}</span>
				</button>
			{/each}
		</div>
	</div>
{/snippet}
{#if open}
	<div class="ed-dim" use:toBody aria-hidden="true" onclick={() => (open = false)}></div>
	<div class="editor" role="dialog" tabindex="-1" aria-modal="true" aria-labelledby="th-ed-t" bind:this={panel} use:toBody onkeydown={keys} data-testid="theme-editor">
		<header class="thead">
			<h2 id="th-ed-t">{t('accounts.theme.ed.title')}</h2>
			<IconButton icon="x" size="sm" label={t('accounts.theme.close')} onclick={() => (open = false)} />
		</header>
		<div class="hd2">
			<details class="pv" open><summary>{t('accounts.theme.ed.preview')}</summary>
				<div class="preview" data-testid="theme-editor-preview" data-mode={editMode} bind:clientWidth={pw}>
					<ThemeMini k="editor-draft" file={shownDraft} mode={editMode} label={t('accounts.theme.ed.livePreview')} alerts />
					{#if spotNone}<span class="spotnone">{t('accounts.theme.ed.notUsed')}</span>{/if}
				</div>
			</details>
			<!-- The docked close-up: fits the hovered part, up to 3x, and fades between parts. -->
			<div class="zbox" data-testid="editor-mag">
				<EditorInfo {info} {canName} bind:name={draft.name} bind:description={draft.description} {blurb} away={!!main} />
				{#if main}
					<div class="m-fade">
						<div class="zhead"><i style:background={draft[editMode]?.[spotKey] ?? '#000'}></i><b>{focusLabel}</b><span class="mono">{hexOf(draft[editMode]?.[spotKey] ?? '#000000')}</span><span class="zpart">{partLabel(main.label)}</span></div>
						<div class="zview" bind:clientWidth={zw} bind:clientHeight={zh}><div class="zoomer" style:width="{zw}px" style:transform={zoomTo(zw, zh, pw, main)}><ThemeMini k="editor-zoom" file={shownDraft} mode={editMode} label="" alerts /></div></div>
					</div>
				{/if}
			</div>
		</div>
		<div class="tabs"><span class="pgs"><SegmentedControl label={t('accounts.theme.ed.pagesLabel')} options={PAGES} bind:value={page} size="sm" /></span>{#if modes.length > 1}<span class="mode"><SegmentedControl label={t('accounts.theme.mode')} options={modeTabs} bind:value={editMode} size="sm" /></span>{/if}</div>
		<div class="scroll pg-{page}">
			{#if page === 'colours'}
			<section aria-labelledby="th-ed-c">
				<h3 id="th-ed-c">{t('accounts.theme.colours')}</h3>
				<ColoursPage {colOf} {cname} hex={hexOf} linked={isLinked} parentOf={(k) => AUTO_PARENT[k]} set={setColour} {spot} {hoverKey} />
			</section>
			{:else if page === 'text'}
						{#snippet tsFont()}
				{@render ftiles('display', t('accounts.theme.font'), [...FONT_OPTS, { value: '__own', label: t('accounts.theme.ed.yourOwn') }])}
				{@render ftiles('ui', t('accounts.theme.ed.bodyFont'), [{ value: 'geist', label: t('accounts.theme.ed.themeFont') }, { value: 'system', label: t('accounts.theme.system') }, { value: '__own', label: t('accounts.theme.ed.yourOwn') }])}
				{#if draft.custom?.fonts?.display || draft.custom?.fonts?.ui}
					<div class="ownfonts">
						{#each (['display', 'ui'] as const) as slot (slot)}
							{@const fo = draft.custom?.fonts?.[slot]}
							{#if fo}
								{@const st = fontState(fo.file)}
								<div class="ofont" data-testid="theme-editor-own-font-{slot}">
									<span class="ofs" style:font-family={st === 'ok' ? `'own-${fo.file.slice(4)}', inherit` : 'inherit'}>{t('accounts.theme.ed.fontSample')}</span>
									<span class="ofn">{t(slot === 'display' ? 'accounts.theme.ed.ownFontTitle' : 'accounts.theme.ed.ownFontBody', { name: fo.name })}{st === 'fail' ? ' · ' + t('accounts.theme.ed.fontFailed') : ''}</span>
									<button type="button" class="lnk" onclick={() => fontUpload(slot)}>{t('accounts.theme.ed.replace')}</button>
								</div>
							{/if}
						{/each}
						<label class="chk"><input type="checkbox" checked={!!draft.custom?.fonts?.ok} onchange={(e) => { const c = cu(); c.fonts ??= {}; c.fonts.ok = e.currentTarget.checked; }} data-testid="theme-editor-font-licence" /> {t('accounts.theme.ed.fontRight')}</label>
					</div>
				{/if}
				<label class="switch"><input type="checkbox" bind:checked={draft.type.uppercase} /><span class="sw" aria-hidden="true"></span><span>{t('accounts.theme.uppercase')}</span></label>
			{/snippet}
			{#snippet tsRadius()}
				<label class="line range">
					<span>{t('accounts.theme.radius')}</span>
					<input type="range" min={SCHEMA.shape.radius[0]} max={SCHEMA.shape.radius[1]} step="1" bind:value={draft.shape.radius} data-testid="theme-editor-radius" />
					<output>{draft.shape.radius}px</output>
				</label>
			{/snippet}
			{#snippet tsShadow()}
				<div class="line shg">
					<span>{t('accounts.theme.shadow')}</span>
					<SegmentedControl label={t('accounts.theme.shadow')} size="sm" options={[{ value: 'soft', label: t('accounts.theme.shadowSoft') }, { value: 'none', label: t('accounts.theme.none') }, { value: 'hard', label: t('accounts.theme.shadowHard') }]} bind:value={draft.shape.shadow} />
				</div>
			{/snippet}
			{#snippet tsControls()}
				<div class="line">
					<span>{t('accounts.theme.controls')}</span>
					<SegmentedControl label={t('accounts.theme.controls')} size="sm" options={[{ value: 'modern', label: t('accounts.theme.controlsModern') }, { value: 'square', label: t('accounts.theme.controlsSquare') }, { value: 'classic', label: t('accounts.theme.controlsClassic') }]} bind:value={draft.shape.controls} />
				</div>
			{/snippet}
			{#snippet tsEdges()}
				<div class="sws">
					<label class="switch"><input type="checkbox" checked={draft.shape.border > 1} onchange={(e) => (draft.shape.border = e.currentTarget.checked ? 2 : 1)} /><span class="sw" aria-hidden="true"></span><span>{t('accounts.theme.thickEdges')}</span></label>
					<label class="switch" title={t('accounts.theme.ed.glowTip')}><input type="checkbox" bind:checked={draft.effects.glow} data-testid="theme-editor-glow" /><span class="sw" aria-hidden="true"></span><span>{t('accounts.theme.glow')}</span></label>
					<label class="switch" title={t('accounts.theme.ed.glassTip')}><input type="checkbox" bind:checked={draft.effects.glass} data-testid="theme-editor-glass" /><span class="sw" aria-hidden="true"></span><span>{t('accounts.theme.glass')}</span></label>
				</div>
			{/snippet}
			<TextShapeOptions bind:draft {canName} bgUrl={bgUrl} bgType={bgm?.type ?? ''} bgColour={draft[editMode]?.bg ?? ''} fontOpts={FONT_OPTS} {upErr} onSaveNew={() => save(true)} fontEdit={tsFont} radius={tsRadius} shadow={tsShadow} controls={tsControls} edges={tsEdges} file={shownDraft} mode={editMode} />
			{:else if page === 'effects'}
			<section class="fx" aria-label={t('accounts.theme.ed.page.effects')} style="grid-column: 1 / -1"><EffectsOptions {draft} mode={editMode === 'light' ? 'light' : 'dark'} {ownParts} {setParticles} {spriteUpload} {upErr} amountText={() => `${ownParts ? `${Math.min(150, Math.round(draft.effects.amount * 1.5))}` : draft.effects.particles === 'aquarium' ? t('accounts.theme.fishCount', { n: fishCount(draft.effects.amount / 50) }) : draft.effects.particles === 'snow' ? t('accounts.theme.snow.' + snowLevel(draft.effects.amount)) : draft.effects.particles === 'neon' ? t('accounts.theme.rain.' + rainLevel(draft.effects.amount / 50)) : draft.effects.amount}`} /></section>
			{:else if page === 'background'}
						{#snippet bgBehind()}
				<SegmentedControl label={t('accounts.theme.pattern')} size="sm" options={[{ value: 'none', label: t('accounts.theme.none') }, { value: 'grid', label: t('accounts.theme.patternGrid') }, { value: 'dots', label: t('accounts.theme.patternDots') }]} bind:value={draft.effects.pattern} />
			{/snippet}
			<section class="bgx" aria-labelledby="th-ed-bgx">
				<h3 id="th-ed-bgx" class="bgx-h">{t('accounts.theme.ed.page.background')}</h3>
				<BgOptions own={!!bgm?.file} bgm={bgView} url={bgUrl} colour={draft[editMode]?.bg ?? ''} modeName={editMode === 'dark' ? 'dark' : 'light'} limitText={t(bgm?.type === 'video' ? 'accounts.theme.ed.limitVideo' : 'accounts.theme.ed.limitImage', { mb: (bgm?.type === 'video' ? LIMITS.video : LIMITS.image) / 1048576 })} {readable} {upErr} set={(k, val) => bgSet(k, val as never)} pick={async () => bgUpload(await pickFile(bgm?.type === 'video' ? '.mp4,.webm' : '.jpg,.jpeg,.png,.webp,.avif'))} drop={bgDrop} remove={() => bgSet('file', undefined)} {fixWash} behind={bgBehind} pattern={draft.effects.pattern ?? 'none'} />
			</section>
			{:else}
			<section aria-labelledby="th-ed-ld2">
				<div class="ldk-hd"><h3 id="th-ed-ld2">{t('accounts.theme.logoDecor')}</h3>{#if ownLogo && lg}<button type="button" class="ghost" onclick={logoReset}>{t('accounts.theme.ed.backToOwn')}</button>{/if}</div>
				<LogoOptions c={logoCtx} />
				{#if upErr}<p class="uperr" role="alert">{upErr}</p>{/if}
			</section>
			<section class="lgs"><LogoMarks vars="{logoVars};{decoVars}" mark={draft.effects.logo} mode={editMode} own={ownLogo} {colOf} hex={hexOf} set={setColour} drag={logoDrag} /></section>
			{/if}
		</div>
		<footer>
			{#if mine}<Button variant="destructive" disabled={busy} onclick={remove}>{t('accounts.theme.delete')}</Button>{/if}
			<Button variant="secondary" disabled={busy} onclick={reset}>{t('accounts.theme.reset')}</Button>
			{#if !copy && !naming}<Button variant="secondary" disabled={busy} onclick={() => save(true)} data-testid="theme-editor-save-new">{t('accounts.theme.ed.saveNew')}</Button>{/if}
			<Button variant="primary" {busy} disabled={busy || (naming && !draft.name.trim())} onclick={() => save()} data-testid="theme-editor-save">{copy || naming ? t('accounts.theme.ed.saveNew') : t('accounts.theme.ed.saveChanges')}</Button>
		</footer>
	</div>
{/if}

<style>
	/* A centred card over a dimmed page; the body has one height for every page, so switching pages never resizes the window. */
	.ed-dim { position: fixed; inset: 0; z-index: 59; background: color-mix(in srgb, var(--shade, #000) 50%, transparent); }
	.editor { position: fixed; z-index: 60; inset: 0; margin: auto; display: flex; flex-direction: column; width: min(960px, calc(100vw - 32px)); height: min(860px, calc(100dvh - 48px)); overflow: hidden; border-radius: var(--r-modal, var(--r-panel)); background: var(--surface-1); box-shadow: var(--shadow-modal), 0 0 0 1px var(--line); color: var(--text); --row: 36px; --sw: 28px; }
	.editor :global(.ui-seg) { max-width: 100%; flex-wrap: wrap; height: auto; }
	header { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 12px 16px; box-shadow: inset 0 -1px 0 var(--line); }
	h2 { margin: 0; font: var(--t-headline); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	/* Preview | close-up box, 55/45. */
	.hd2 { position: relative; flex: none; display: grid; grid-template-columns: minmax(0, 55fr) minmax(0, 45fr); gap: 16px; align-items: stretch; padding: 16px; }
	.pv { position: relative; }
	.pv summary { display: none; }
	.preview { --hl: var(--accent); position: relative; display: block; border: 1px solid var(--line-strong); border-radius: 12px; overflow: hidden; contain: paint; clip-path: inset(0 round 12px); isolation: isolate; }
	.spotnone { position: absolute; inset-inline: 0; bottom: 8px; width: max-content; margin-inline: auto; padding: 4px 10px; border-radius: 999px; background: color-mix(in srgb, var(--inverse, #000) 85%, transparent); color: var(--inverse-text, #fff); font: 600 12px/1.2 var(--font-ui); }
	.zbox { position: relative; display: flex; flex-direction: column; min-height: 0; border-radius: 12px; overflow: hidden; contain: paint; background: var(--bg); border: 1px solid var(--line-strong); }
	.m-fade { position: absolute; inset: 0; z-index: 1; display: flex; flex-direction: column; animation: m-fade 220ms ease-out both; }
	@keyframes m-fade { from { opacity: 0; } }
	.zhead { flex: none; display: flex; align-items: center; gap: 8px; height: 32px; padding: 0 10px; background-color: var(--bg); background-image: linear-gradient(var(--surface-1), var(--surface-1)); box-shadow: inset 0 -1px 0 var(--line); font: 600 12px/1 var(--font-ui); }
	.zhead i { width: 14px; height: 14px; border-radius: 4px; box-shadow: inset 0 0 0 1px var(--line-strong); }
	.zhead .mono { color: var(--text-muted); font-family: var(--font-mono, ui-monospace, monospace); font-weight: 500; }
	.zpart { margin-inline-start: auto; color: var(--text-muted); font-weight: 500; }
	.zview { position: relative; flex: 1; min-height: 0; overflow: hidden; }
	.zoomer { transform-origin: 0 0; transition: transform 230ms cubic-bezier(0.22, 1, 0.36, 1); will-change: transform; }
	/* First view zooms in from the whole page. */
	@starting-style { .zbox .zoomer { transform: translate(0px, 0px) scale(1); } }
	.tabs { flex: none; display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 8px; padding: 12px 16px; box-shadow: inset 0 -1px 0 var(--line); }
	.tabs .pgs { flex: 1 1 440px; min-width: 0; }
	.tabs .pgs :global(.ui-seg) { width: 100%; }
	.tabs .mode { flex: none; }
	.scroll { flex: 1; min-height: 0; display: grid; align-content: start; padding: 0 16px 8px; overflow: auto; overflow-x: hidden; overscroll-behavior: contain; }
	section { display: grid; align-content: start; gap: 12px; padding-block: 12px; }
	section :global(.ui-seg) { width: 100%; }
	h3 { display: flex; align-items: center; min-height: 20px; margin: 0; color: var(--text-muted); font: var(--t-caption); letter-spacing: .08em; text-transform: uppercase; }
	/* Settings rows (the Text & shape snippets): label above, control full width. */
	.line { display: grid; gap: 8px; font: var(--t-subhead); }
	.line.shg > :global(.ui-seg) { min-width: 0; }
	.line.range { grid-template-columns: minmax(0, 1fr) 44px; align-items: center; column-gap: 8px; row-gap: 4px; }
	.line.range > span { grid-column: 1 / -1; }
	.line input[type='range'] { width: 100%; min-width: 0; height: 28px; margin: 0; accent-color: var(--accent); }
	output { text-align: end; font: var(--t-footnote); color: var(--text); font-variant-numeric: tabular-nums; }
	.ftiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); gap: 8px; }
	.ftile { display: grid; grid-template-rows: 26px auto; place-items: center; min-width: 0; height: 54px; padding: 5px 8px; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line); color: var(--text-muted); font: inherit; cursor: pointer; transition: box-shadow .15s, color .15s; }
	.ft-aa { font-size: 21px; line-height: 26px; color: var(--text); }
	.ft-ico { display: grid; place-items: center; width: 26px; height: 26px; border-radius: 50%; border: 1px dashed currentColor; opacity: .8; }
	.ft-n { max-width: 100%; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; font: var(--t-footnote); }
	@media (hover: hover) { .ftile:not([aria-checked='true']):hover { color: var(--text); } }
	.ftile[aria-checked='true'] { background: var(--seg-thumb, var(--surface-2)); color: var(--text); font-weight: 600; box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text) 35%, transparent); }
	.ftile:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.ownfonts { display: grid; gap: 4px; }
	.ofont { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 10px; align-items: baseline; }
	.ofs { font-size: 18px; white-space: nowrap; }
	.ofn { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--t-footnote); color: var(--text-muted); }
	.lnk { padding: 0; border: 0; background: none; color: var(--accent-text); font: 600 12px/1.2 var(--font-ui); cursor: pointer; }
	.chk { display: inline-flex; align-items: center; gap: 6px; font: var(--t-footnote); color: var(--text-muted); }
	/* Thick edges on top, Glow and Glass side by side under it. */
	.sws { display: grid; grid-template-columns: auto auto; justify-content: start; gap: 4px 16px; }
	.sws > :first-child { grid-column: 1 / -1; }
	.ldk-hd { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 32px; }
	.ghost { height: 32px; padding: 0 12px; border: 0; border-radius: var(--r-btn); background: transparent; color: var(--text-muted); font: 600 13px/1 var(--font-ui); cursor: pointer; }
	.ghost:hover { background: var(--surface-2); color: var(--text); }
	.ghost:active { transform: scale(0.97); }
	.uperr { margin: 0; color: var(--fail-text, var(--fail)); font: var(--t-footnote); }
	footer { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; padding: 12px 16px; box-shadow: inset 0 1px 0 var(--line); }
	/* "Where is this colour used": everything dims, the parts using it get a pulsing ring. */
	:global(.tmini-probe), :global(.tmini-probe *), :global(.tmini-probe *::before), :global(.tmini-probe *::after) { transition: none !important; }
	:global(.tmini-dim) { filter: brightness(0.7) saturate(0.7); }
	:global(.tmini-dim .tmini-hl) { outline: 6px solid var(--hl, #ffd400) !important; outline-offset: 3px; animation: tmini-pulse 1.1s ease-in-out infinite; }
	@keyframes -global-tmini-pulse { 50% { outline-color: color-mix(in srgb, var(--hl, #ffd400) 35%, transparent); } }
	@media (prefers-reduced-motion: reduce) { :global(.tmini-dim .tmini-hl), .m-fade { animation: none; } .zoomer { transition: none; } }
	@media (min-width: 768px) {
		.editor { --bodyh: clamp(300px, calc(100dvh - 430px), 340px); height: fit-content; max-height: calc(100dvh - 24px); }
		.scroll { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); flex: none; height: var(--bodyh); align-content: stretch; grid-auto-rows: minmax(0, 1fr); padding-bottom: 0; }
		.scroll > :global(*) { min-height: 0; }
		.scroll > section + section { padding-inline-start: 16px; }
		.scroll.pg-colours { grid-template-columns: minmax(0, 1fr); }
		.pg-colours > section { grid-template-rows: auto minmax(0, 1fr); }
		/* Logo: decoration 40%, the two marks 60%. */
		.scroll.pg-logo { grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); }
		.scroll.pg-background, .scroll.pg-logo { --row: 32px; }
	}
	/* Short desktop screens: the preview row narrows (16:9, 55/45 kept) so every page fits without scrolling. */
	@media (min-width: 768px) and (max-height: 820px) { .hd2 { width: min(100%, var(--hdw, 560px)); margin-inline: auto; } }
	@media (max-width: 767px) {
		.editor { width: 100%; height: 100dvh; border-radius: 0; padding-bottom: env(safe-area-inset-bottom); }
		.hd2 { display: block; padding: 0; }
		.pv { padding: 8px 16px; }
		.pv summary { display: list-item; cursor: pointer; color: var(--text-muted); font: var(--t-caption); letter-spacing: .08em; text-transform: uppercase; }
		.pv[open] summary { margin-bottom: 8px; }
		.zbox { height: 160px; margin: 0 16px 8px; }
	}
</style>
