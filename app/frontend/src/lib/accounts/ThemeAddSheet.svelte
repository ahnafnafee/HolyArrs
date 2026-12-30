<!-- The + window of Add-ons › Themes, like the Plugins page's: make your own (a short create step), build with AI, or import a theme file. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import AddChoices, { type AddChoice } from '#lib/ui/AddChoices.svelte';
	import ThemeMini from './ThemeMini.svelte';
	import { readShared } from './theme-share.ts';
	import { keepOwnTheme } from './theme.svelte.ts';
	import { BUILT_IN, keepFiles, SCHEMA, type ThemeFile } from './theme-file.ts';

	type Start = { key: string; name: string; file: ThemeFile };
	let {
		open = $bindable(false),
		back = $bindable(''),
		canManage = false,
		starts = [],
		activeKey = '',
		ownNames = [],
		reload,
		onstep,
		oncreated
	}: {
		open?: boolean;
		back?: string;
		canManage?: boolean;
		/** Installed themes a new one can start from. */
		starts?: Start[];
		activeKey?: string;
		/** Names of the person's own themes; a new name must differ. */
		ownNames?: string[];
		reload: () => Promise<void>;
		onstep: (s: 'ai') => void;
		oncreated: (r: { id: number; theme: ThemeFile }) => void;
	} = $props();

	let step = $state<'' | 'create' | 'import'>('');
	// Where the import step's back arrow goes: the list, or the Build with AI step it was opened from.
	let importFrom = $state<'' | 'ai'>('');
	// `back` opens the window on a spot: 'import' / 'import-ai' open the import step (from Settings / from Build with AI);
	// any other id is the option a step came back from, focused once the step window has finished closing (its close moves focus).
	$effect(() => {
		if (!open || !back) return;
		const id = back;
		back = '';
		if (id === 'import' || id === 'import-ai') return startImport(id === 'import-ai' ? 'ai' : '');
		setTimeout(() => (document.querySelector(`[data-testid="themes-add-${id}"]`) as HTMLElement | null)?.focus(), 240);
	});

	let file = $state<File | null>(null);
	let importing = $state(false);
	let unsigned = $state(false);
	let problem = $state('');
	let over = $state(false);
	$effect(() => {
		if (!open) (step = ''), (importFrom = ''), (file = null), (unsigned = false), (problem = ''), (over = false);
	});

	function take(f: File | null | undefined) {
		file = f ?? null;
		unsigned = false;
		problem = '';
	}
	// A .holytheme file is one theme of your own; a .theme or .zip bundle is a theme pack (admins), and an unsigned one asks first.
	const isPack = (f: File) => /\.(theme|zip)$/i.test(f.name);
	async function add(anyway = false) {
		if (!file || importing) return;
		importing = true;
		problem = '';
		try {
			if (!isPack(file)) {
				// Read no more than a theme may be, so a huge file never fills the memory.
				const c = await readShared(file.size > SCHEMA.maxBytes ? 'x'.repeat(SCHEMA.maxBytes + 1) : await file.text());
				if (!c.ok) {
					problem = c.error === 'too big' ? t('accounts.theme.importTooBig') : t('accounts.theme.importBad');
					return;
				}
				const r = await keepOwnTheme(c.theme);
				await reload();
				toasts.push(t('accounts.theme.imported', { name: r.theme.name }), 'ok', { body: c.nudged.length ? t('accounts.theme.nudged') : undefined });
				open = false;
				return;
			}
			const fd = new FormData();
			fd.append('file', file);
			const r = await api.request<{ installed: string[] }>(`/theme-packs/import${anyway ? '?unsigned=1' : ''}`, { method: 'POST', raw: fd });
			await reload();
			toasts.push(t('accounts.theme.packImported', { name: r.installed.join(', ') }), 'ok');
			open = false;
		} catch (e) {
			if (e instanceof ApiError && e.status === 409 && /not signed/i.test(e.message) && canManage) unsigned = true;
			else problem = message(e);
		} finally {
			importing = false;
		}
	}
	function startImport(from: '' | 'ai' = '') {
		importFrom = from;
		take(null);
		step = 'import';
		setTimeout(() => (document.querySelector('[data-testid="themes-import-choose"]') as HTMLElement | null)?.focus(), 60);
	}
	function backFromImport() {
		if (importFrom === 'ai') {
			open = false;
			onstep('ai');
			// Land back on the AI step's Import button, once that window has opened.
			setTimeout(() => (document.querySelector('[data-testid="theme-ai-import"]') as HTMLElement | null)?.focus(), 300);
			return;
		}
		step = '';
		setTimeout(() => (document.querySelector('[data-testid="themes-add-import"]') as HTMLElement | null)?.focus(), 60);
	}
	let fileInput = $state<HTMLInputElement>();
	const packBlocked = $derived(!!file && isPack(file) && !canManage);

	// Make your own: name, description, what to start from, and which modes.
	const NAME_MAX = SCHEMA.nameMax;
	const DESC_MAX = 140;
	// Blank is the plain HolyArrs default, the first built-in theme.
	const BLANK = BUILT_IN[0];
	let name = $state('');
	let desc = $state('');
	let from = $state('');
	let modes = $state<'both' | 'dark' | 'light'>('both');
	let creating = $state(false);
	let createProblem = $state('');
	let touched = $state(false);
	const options = $derived<Start[]>([{ key: 'blank', name: t('accounts.theme.add.blank'), file: BLANK }, ...starts]);
	const taken = $derived(new Set(ownNames.map((n) => n.trim().toLowerCase())));
	const nameError = $derived(!name.trim() ? (touched ? t('accounts.theme.add.nameNeeded') : '') : taken.has(name.trim().toLowerCase()) ? t('accounts.theme.add.nameTaken') : '');
	const valid = $derived(!!name.trim() && !taken.has(name.trim().toLowerCase()));
	function startCreate() {
		name = '';
		desc = '';
		touched = false;
		createProblem = '';
		modes = 'both';
		from = starts.some((s) => s.key === activeKey) ? activeKey : 'blank';
		step = 'create';
		setTimeout(() => (document.querySelector('[data-testid="themes-create-name"]') as HTMLInputElement | null)?.focus(), 60);
	}
	function backToList() {
		step = '';
		setTimeout(() => (document.querySelector('[data-testid="themes-add-edit"]') as HTMLElement | null)?.focus(), 60);
	}
	// Arrow keys move the pick through the start tiles (one tab stop, like a radio group).
	function startKeys(e: KeyboardEvent) {
		const k = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1, Home: -999, End: 999 }[e.key];
		if (!k) return;
		e.preventDefault();
		const dir = getComputedStyle(e.currentTarget as Element).direction === 'rtl' && (e.key === 'ArrowLeft' || e.key === 'ArrowRight') ? -k : k;
		const i = options.findIndex((o) => o.key === from);
		const n = Math.max(0, Math.min(options.length - 1, i + dir));
		from = options[n].key;
		(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>(':scope > [role=radio]')[n]?.focus();
	}
	async function create() {
		touched = true;
		if (!valid || creating) return;
		const start = options.find((o) => o.key === from)?.file ?? BLANK;
		const f = structuredClone($state.snapshot(start)) as ThemeFile;
		const slug = name.trim().toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 28) || 'theme';
		keepFiles(f);
		f.id = `${slug}-${Math.random().toString(36).slice(2, 8)}`;
		f.name = name.trim().slice(0, NAME_MAX);
		f.author = '';
		delete f.github;
		delete f.contact;
		f.version = '1.0.0';
		if (desc.trim()) f.description = desc.trim().slice(0, DESC_MAX);
		else delete f.description;
		// A mode the start lacks is taken from HolyArrs, so Light + Dark always has both.
		if (modes !== 'dark') f.light = f.light ?? BLANK.light;
		if (modes !== 'light') f.dark = f.dark ?? BLANK.dark;
		if (modes === 'dark') delete f.light;
		if (modes === 'light') delete f.dark;
		creating = true;
		createProblem = '';
		try {
			const r = await keepOwnTheme(f);
			open = false;
			oncreated(r);
		} catch (e) {
			createProblem = message(e);
		} finally {
			creating = false;
		}
	}

	const choices: AddChoice[] = $derived([
		{ id: 'edit', icon: 'pencil', title: t('accounts.theme.makeOwn'), body: t('accounts.theme.add.editBody'), testid: 'themes-add-edit' },
		{ id: 'ai', icon: 'sparkle', title: t('accounts.theme.buildAi'), body: t('accounts.theme.add.aiBody'), testid: 'themes-add-ai' },
		{ id: 'import', icon: 'upload', title: t('accounts.theme.importPack'), body: t('accounts.theme.add.importBody'), testid: 'themes-add-import' }
	]);
	function onpick(id: string) {
		if (id === 'import') startImport();
		else if (id === 'edit') startCreate();
		else {
			open = false;
			onstep('ai');
		}
	}
</script>

<Sheet bind:open size="md" title={step === 'create' ? t('accounts.theme.makeOwn') : step === 'import' ? t('accounts.theme.importTitle') : t('accounts.theme.hub.add')} onback={step === 'create' ? backToList : step === 'import' ? backFromImport : undefined}>
	{#if step === 'create'}
		<form class="create" data-testid="themes-create" novalidate onsubmit={(e) => (e.preventDefault(), void create())}>
			<div class="fld">
				<div class="lrow"><label for="tc-name">{t('accounts.theme.add.name')}</label>{#if name.length >= NAME_MAX - 10}<span class="count" class:full={name.length >= NAME_MAX} aria-live="polite">{name.length}/{NAME_MAX}</span>{/if}</div>
				<input id="tc-name" class="input" bind:value={name} maxlength={NAME_MAX} autocomplete="off" spellcheck="false" aria-invalid={!!nameError} aria-describedby={nameError ? 'tc-name-err' : undefined} onblur={() => (touched = true)} data-testid="themes-create-name" />
				{#if nameError}<span class="err" id="tc-name-err" role="alert">{nameError}</span>{/if}
			</div>
			<div class="fld">
				<div class="lrow"><label for="tc-desc">{t('accounts.theme.hub.description')} <span class="opt">{t('accounts.theme.add.optional')}</span></label>{#if desc.length >= DESC_MAX - 20}<span class="count" class:full={desc.length >= DESC_MAX}>{desc.length}/{DESC_MAX}</span>{/if}</div>
				<textarea id="tc-desc" class="input" rows="2" bind:value={desc} maxlength={DESC_MAX} data-testid="themes-create-desc"></textarea>
			</div>
			<div class="fld">
				<span class="lbl" id="tc-from">{t('accounts.theme.add.startFrom')}</span>
				<!-- svelte-ignore a11y_interactive_supports_focus -->
				<div class="starts" role="radiogroup" aria-labelledby="tc-from" onkeydown={startKeys} data-testid="themes-create-from">
					{#each options as o (o.key)}
						<button type="button" role="radio" class="start" aria-checked={from === o.key} tabindex={from === o.key ? 0 : -1} onclick={() => (from = o.key)} data-testid="themes-create-from-{o.key}">
							<span class="sm">{#if o.key === 'blank'}<span class="blank"><Icon name="plus" size={18} /></span>{:else}<ThemeMini k={`start-${o.key}`} file={o.file} label={t('accounts.theme.hub.preview', { name: o.name })} />{/if}</span>
							<span class="sn" title={o.name}>{o.name}</span>
						</button>
					{/each}
				</div>
			</div>
			<div class="fld">
				<span class="lbl">{t('accounts.theme.add.modes')}</span>
				<SegmentedControl label={t('accounts.theme.add.modes')} size="sm" bind:value={modes} testid="themes-create-modes" options={[{ value: 'both', label: t('accounts.theme.add.both') }, { value: 'dark', label: t('accounts.theme.darkOnly'), icon: 'moon' }, { value: 'light', label: t('accounts.theme.lightOnly'), icon: 'sun' }]} />
			</div>
			{#if createProblem}<p class="err" role="alert">{createProblem}</p>{/if}
			<div class="acts end">
				<Button type="submit" variant="primary" busy={creating} disabled={!valid || creating} data-testid="themes-create-go">{t('accounts.theme.add.create')}</Button>
			</div>
		</form>
	{:else if step === 'import'}
		<section class="panel" data-testid="themes-import">
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div class="drop" class:over ondragover={(e) => (e.preventDefault(), (over = true))} ondragleave={() => (over = false)} ondrop={(e) => (e.preventDefault(), (over = false), take(e.dataTransfer?.files?.[0]))} data-testid="themes-import-drop">
				<Icon name="upload" size={28} />
				<span class="dt" class:hint={!file} dir="auto">{file ? file.name : t('accounts.theme.add.drop')}</span>
				<Button variant={file ? 'secondary' : 'primary'} onclick={() => fileInput?.click()} data-testid="themes-import-choose">{file ? t('accounts.theme.add.chooseAnother') : t('accounts.theme.add.choose')}</Button>
				<span class="ds small muted">{t('accounts.theme.importPackBody')}</span>
				<input bind:this={fileInput} type="file" hidden accept=".holytheme,.json,.theme,.zip" onchange={(e) => take((e.currentTarget as HTMLInputElement).files?.[0])} data-testid="themes-import-file" />
			</div>
			{#if packBlocked}<p class="notice small" role="status"><Icon name="info" size={16} /><span>{t('accounts.theme.packAdminOnly')}</span></p>{/if}
			{#if unsigned}<p class="notice small" role="alert" data-testid="themes-import-unsigned"><Icon name="alert" size={16} /><span>{t('accounts.theme.packUnsigned')}</span></p>{/if}
			{#if problem}<p class="err small" role="alert">{problem}</p>{/if}
			<div class="acts end">
				{#if unsigned}<Button variant="destructive" busy={importing} disabled={importing} onclick={() => add(true)} data-testid="themes-import-anyway">{t('accounts.theme.packAddAnyway')}</Button>
				{:else}<Button variant="primary" busy={importing} disabled={!file || importing || packBlocked} onclick={() => add()} data-testid="themes-import-go">{t('accounts.theme.packAdd')}</Button>{/if}
			</div>
		</section>
	{:else}
		<div class="addsheet" data-testid="themes-add-sheet">
			<p class="small muted">{t('accounts.theme.add.intro')}</p>
			<AddChoices label={t('accounts.theme.hub.add')} items={choices} {onpick} />
		</div>
	{/if}
</Sheet>

<style>
	.addsheet { display: grid; gap: 12px; min-width: 0; }
	.addsheet p, .create p { margin: 0; }
	.panel { display: grid; gap: 12px; min-width: 0; }
	.notice { display: flex; align-items: flex-start; gap: var(--s-2); }
	.notice :global(svg) { flex: none; margin-top: 1px; }
	.err { color: var(--fail-text); font: var(--t-footnote); }
	.acts { display: flex; flex-wrap: wrap; gap: var(--s-2); }
	.acts.end { justify-content: flex-end; }
	.drop { position: relative; display: grid; justify-items: center; gap: 10px; padding: 36px 20px; border-radius: var(--r-card); border: 1.5px dashed var(--line-strong); background: var(--surface-2); text-align: center; transition: border-color 150ms ease, background-color 150ms ease; }
	.drop.over { border-color: color-mix(in srgb, var(--text) 35%, transparent); background: color-mix(in srgb, var(--text) 10%, transparent); }
	.drop :global(svg) { color: var(--text-muted); }
	/* Phones can't drop a file, so the hint only shows where a mouse can. */
	@media (pointer: coarse) { .dt.hint { display: none; } }
	.dt { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
	/* Create step */
	.create { display: grid; gap: 14px; min-width: 0; }
	.fld { display: grid; gap: 6px; min-width: 0; }
	.lrow { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
	.fld label, .lbl { font: 600 13px/1.3 var(--font-ui); }
	.opt { color: var(--text-muted); font-weight: 400; }
	.count { color: var(--text-muted); font: 12px/1 var(--font-ui); font-variant-numeric: tabular-nums; }
	.count.full { color: var(--fail-text); }
	.create textarea { resize: none; min-height: 0; }
	.starts { display: grid; grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); gap: 8px; max-height: 220px; overflow: auto; padding: 3px; margin: -3px; }
	.start { display: grid; gap: 4px; min-width: 0; padding: 4px; border: 0; border-radius: 10px; background: transparent; color: var(--text); text-align: start; cursor: pointer; }
	.start:hover { background: var(--surface-2); }
	.start[aria-checked='true'] { box-shadow: 0 0 0 2px color-mix(in srgb, var(--text) 35%, transparent); }
	.start:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.sm { display: block; aspect-ratio: 16 / 10; overflow: hidden; border-radius: 6px; box-shadow: 0 0 0 1px var(--line); }
	.blank { display: grid; place-items: center; width: 100%; height: 100%; background: var(--surface-2); color: var(--text-muted); }
	.sn { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: 12.5px/1.3 var(--font-ui); padding-inline: 2px; }
	@media (prefers-reduced-motion: reduce) { .drop { transition: none; } }
</style>
