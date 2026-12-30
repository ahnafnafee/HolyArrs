<script lang="ts">
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	// What happened to one History row, for the row opened in place, the side panel and the phone sheet. Wide: who and what on the left (cover, title, one plain sentence, the buttons), the steps, the facts and the release name on the right. Narrow: the same, stacked. A line is left out when the Events never kept it, and nothing is said twice.
	import PersonText from '#lib/ui/PersonText.svelte';
	import Poster from '#lib/ui/Poster.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { copyText } from '#lib/ui/clipboard.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { bytes } from '../core/format.ts';
	import { clock, dayKey, dayLabel, verbOf } from './history-kinds.ts';
	import { FACT_LABEL, glue, panelView, pathBits, shortPath, type Fact } from './history-panel.ts';
	import type { HistoryRow } from './history.ts';
	import { rowStep } from './history-search.ts';
	import type { TitleView } from '../core/types.ts';
	import type { Snippet } from 'svelte';

	let { row, titleById, people, me, actions, oncollapse, down = false }: { row: HistoryRow; titleById: Map<number, TitleView>; people?: Map<number, string>; me?: number; actions: Snippet<[HistoryRow]>; /** Shows the fold button (opened in place, or in a sheet) and what it does. */ oncollapse?: () => void; /** The fold button points down, for a sheet. */ down?: boolean } = $props();

	const v = $derived(panelView(row, { titles: titleById, people, me }));
	const str = (x: unknown) => (typeof x === 'string' ? x.trim() : '');
	const num = (x: unknown) => (typeof x === 'number' && Number.isFinite(x) ? x : 0);
	const first = (read: (d: Record<string, unknown>) => string) => {
		for (const e of row.events) {
			const x = read(e.Data ?? {});
			if (x) return x;
		}
		return '';
	};
	const fact = (l: Fact['label']) => v.facts.find((f) => f.label === l);

	// "Imported yesterday"; an older day keeps its date. The time is in the steps.
	const stamp = $derived.by(() => {
		const key = dayKey(row.head.At);
		const label = dayLabel(key);
		const rel = label === t('downloads.day.today') || label === t('downloads.day.yesterday');
		return t('downloads.hdet.stamp', { verb: v.verb.word, day: rel ? label.toLocaleLowerCase(appLocale('en-US')) : label });
	});

	const quality = $derived(fact('Quality')?.value || first((d) => str(d.quality)));
	const size = $derived(fact('Size')?.value || (() => { const n = first((d) => String(num(d.size_bytes) || num(d.size) || num(d.bytes) || '')); return n ? bytes(Number(n)) : ''; })());
	// A search that no Source answered keeps the Sources it asked in a list.
	const asked = (d: Record<string, unknown>) => (Array.isArray(d.sources) ? [...new Set((d.sources as unknown[]).map((x) => (x && typeof x === 'object' ? str((x as Record<string, unknown>).name) : '')).filter(Boolean))].join(', ') : '');
	const sourceRaw = $derived(fact('Source')?.value || first((d) => str(d.source_name) || str(d.indexer) || str(d.source) || str(d.provider) || str(d.site) || asked(d)));
	const downloader = $derived(fact('Downloader')?.value || first((d) => str(d.downloader)));
	const folder = $derived.by(() => {
		const f = fact('Folder');
		if (f) return { value: f.value, full: f.full ?? f.value };
		const file = fact('File')?.full;
		const i = file ? Math.max(file.lastIndexOf('/'), file.lastIndexOf('\\')) : -1;
		return file && i > 0 ? { value: shortPath(file.slice(0, i), row.head.title_name ?? ''), full: file.slice(0, i) } : null;
	});
	const failed = $derived(rowStep(row).failed);
	// Time between the grab and the import, from the Events' own times.
	const span = $derived.by(() => {
		if (failed || !v.steps.some((s) => s.key === 'imported' && s.state === 'done')) return '';
		const at = (re: RegExp, newest: boolean) => (newest ? row.events : [...row.events].reverse()).find((e) => re.test(e.Kind))?.At;
		const a = at(STEP.sent, false), b = at(STEP.imported, true);
		const ms = a && b ? new Date(b).getTime() - new Date(a).getTime() : NaN;
		if (!(ms >= 0)) return '';
		const m = Math.round(ms / 60000), h = Math.floor(m / 60);
		return m < 1 ? t('downloads.hdet.span.less') : m < 60 ? t('downloads.hdet.span.min', { n: m }) : h >= 48 ? t('downloads.hdet.span.days', { n: Math.floor(h / 24) }) : m % 60 ? t('downloads.hdet.span.hm', { h, m: m % 60 }) : t('downloads.hdet.span.h', { h });
	});
	// Known reasons in plain words; anything else stays as the Events kept it.
	const plain = (x: string) => {
		const m = /^no Source answered: (.+): not reachable\.?$/i.exec(x);
		return m ? t('downloads.hdet.noAnswer', { name: m[1] }) : x;
	};
	// A search nobody answered keeps each Source it asked and why it did not answer.
	const asking = $derived.by(() => {
		for (const e of row.events) {
			const list = e.Data?.sources;
			if (!Array.isArray(list)) continue;
			const got = list.filter((x): x is Record<string, unknown> => !!x && typeof x === 'object' && !!str((x as Record<string, unknown>).name));
			if (got.length) return got;
		}
		return [];
	});
	const askedNames = $derived(failed ? [...new Set(asking.map((x) => str(x.name)))].join(', ') : '');
	const askedWhy = $derived.by(() => {
		if (!failed) return '';
		const ws = [...new Set(asking.map((x) => str(x.why)).filter(Boolean))];
		return ws.map((w) => (w === 'down' ? t('downloads.hdet.down') : w.charAt(0).toUpperCase() + w.slice(1))).join(', ');
	});
	const sentence = (x: string) => (x && !/[.!?…]$/.test(x) ? x + '.' : x);
	// One plain sentence, built from what the Events kept: the reason for a failure, the time a download took, else the row's own line.
	const hero = $derived.by(() => {
		// What to do about a refused folder says more than the server's code, which stays under Why.
		if (row.head.Kind === 'media_server_failed' && v.full) return sentence(serverWords(v.line));
		if (failed) return plain(sentence(fact('Why')?.value || (v.steps.length ? serverWords(v.line) : '')));
		if (span) return t('downloads.hdet.afterGrab', { span });
		return sentence(serverWords(v.line));
	});
	const said = (x: string) => !!hero && !!x && hero.toLocaleLowerCase().includes(x.toLocaleLowerCase());
	const source = $derived(said(sourceRaw) ? '' : sourceRaw);
	const release = $derived(fact('Release')?.value ?? '');
	const USED = new Set<Fact['label']>(['When', 'Quality', 'Size', 'Source', 'Folder', 'Release']);
	const rest = $derived(v.facts.filter((f) => !USED.has(f.label) && !(f.label === 'Why' && (said(f.value) || askedNames)) && !(f.label === 'File' && folder && !f.full)));
	const filed = $derived([
		...(quality ? [{ k: 'q', label: FACT_LABEL.Quality, value: quality }] : []),
		...(size ? [{ k: 's', label: FACT_LABEL.Size, value: size }] : []),
		...(source && !askedNames ? [{ k: 'o', label: FACT_LABEL.Source, value: source }] : []),
		...(askedNames ? [{ k: 'i', label: t('downloads.hdet.indexer'), value: askedNames }] : []),
		...(askedWhy ? [{ k: 'p', label: t('downloads.hdet.problem'), value: askedWhy }] : [])
	]);

	// When each step of a download happened, from the Events it was folded from.
	const STEP: Record<string, RegExp> = { sent: /^(release_chosen|download_(sent|queued))/, downloaded: /^download_(finished|seeding)$/, imported: /^(import_|file_replaced)/ };
	const stepTime = (k: string) => {
		const e = [...row.events].reverse().find((x) => STEP[k]?.test(x.Kind));
		return e ? clock(e.At) : '';
	};
	const join = (...p: (string | false | undefined)[]) => p.filter(Boolean).join(' · ');
	const small = (k: string) => (k === 'imported' ? (folder?.value ?? '') : k === 'downloaded' ? join(size, downloader) : k === 'sent' ? join(source, quality) : '');
	// Newest step first.
	const timeline = $derived(
		v.steps.length
			? [...v.steps].reverse().map((s) => ({ key: s.key, state: s.state, label: s.label, small: small(s.key), time: stepTime(s.key) }))
			: [{ key: 'one', state: (failed ? (rowStep(row).needs ? 'needs' : 'failed') : 'done') as 'needs' | 'failed' | 'done', label: failed ? verbOf(row.head.Kind).word : v.verb.word, small: hero ? '' : serverWords(v.line), time: clock(row.head.At) }]
	);
	async function copy(text: string, ok = t('downloads.hes.copied')) {
		try {
			if (!(await copyText(text))) throw new Error('copy');
			toasts.push(ok, 'ok');
		} catch {
			toasts.push(t('downloads.hes.copyFailed'), 'fail', { body: t('updates.goBack.copyFailedBody') });
		}
	}
	// The cover's colour tints the left pane: a hue from the title.
	const hue = $derived(Array.from(v.title).reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 360, 7));
</script>

<div class="dt" data-testid="history-detail" style="--h:{hue}">
	<div class="dp">
	<div class="l">
		<div class="hh">
			{#if v.art}<span class="cv" class:square={v.art.square}><Poster src={v.art.src} name={v.art.name} /></span>{/if}
			<div class="hw">
				<h3><PersonText text={v.title} />{#if v.meta}<span class="mt">{' · ' + v.meta}</span>{/if}</h3>
				<p class="sub">{stamp}</p>
			</div>
		</div>
		{#if hero}<p class="sum" data-testid="history-sentence"><PersonText text={hero} /></p>{/if}
		{#if v.find || v.actions.length || failed}<div class="acts">{@render actions(row)}</div>{/if}
	</div>
	<div class="r">
		<div class="rh">
			<h4 id="hd-what">{t('downloads.hdet.what')}</h4>
			{#if oncollapse}<button type="button" class="clp" data-testid="history-collapse" aria-expanded="true" aria-label={t('downloads.hdet.collapse')} title={t('downloads.hdet.collapse')} onclick={oncollapse}><Icon name={down ? 'chevronDown' : 'chevronUp'} size={18} /></button>{/if}
		</div>
		<ol class="tv" aria-labelledby="hd-what" data-testid="history-steps">
			{#each timeline as s (s.key)}
				<li class={s.state} data-state={s.state}>
					<i aria-hidden="true"></i>
					<span class="tw"><b>{s.label}</b><span class="sr-only">: {s.state === 'done' ? t('downloads.hes.done') : s.state === 'failed' ? t('downloads.hes.failed') : s.state === 'needs' ? t('downloads.hes.waiting') : t('downloads.hes.notYet')}</span>{#if s.small}<small><PersonText text={s.small} /></small>{/if}</span>
					{#if s.time}<time>{s.time}</time>{/if}
				</li>
			{/each}
		</ol>
		{#if filed.length || folder || rest.length}
			<hr />
			<section aria-labelledby="hd-file">
				<h4 id="hd-file">{(filed.length || folder) && !askedNames ? t('downloads.hdet.file') : t('downloads.hdet.details')}</h4>
				<dl class="kv">
					{#each filed as f (f.k)}<dt>{f.label}</dt><dd>{f.value}</dd>{/each}
					{#if folder}
						<dt>{FACT_LABEL.Folder}</dt>
						<dd class="mono"><span class="path"><span class="pv" title={folder.full}>{#each pathBits(folder.value) as b, i (i)}{glue(b)}<wbr>{/each}</span><button type="button" class="cp" aria-label={t('downloads.hes.copyPath')} title={t('downloads.hes.copyPath')} onclick={() => copy(folder.full)}><Icon name="copy" size={14} /></button></span></dd>
					{/if}
					{#each rest as f (f.label)}
						<dt>{FACT_LABEL[f.label]}</dt>
						<dd class:mono={f.mono}>
							{#if f.full}<span class="path"><span class="pv" title={f.full}>{#each pathBits(f.value) as b, i (i)}{glue(b)}<wbr>{/each}</span><button type="button" class="cp" aria-label={t('downloads.hes.copyPath')} title={t('downloads.hes.copyPath')} onclick={() => copy(f.full ?? '')}><Icon name="copy" size={14} /></button></span>
							{:else}<PersonText text={f.value} />{/if}
						</dd>
					{/each}
				</dl>
			</section>
		{/if}
		{#if release}
			<div class="rel" data-testid="history-release">
				<div><span class="k">{FACT_LABEL.Release}</span><code>{release}</code></div>
				<button type="button" class="cb" aria-label={t('downloads.hdet.copyRelease')} title={t('downloads.hdet.copyRelease')} onclick={() => copy(release, t('downloads.hdet.releaseCopied'))}><Icon name="copy" size={16} /></button>
			</div>
		{/if}
	</div>
	</div>
</div>

<style>
	/* Wide: who and what on the left, the steps and facts on the right. Both panes start at the top and take only the height they need. */
	.dt { container-type: inline-size; min-width: 0; }
	.dp { display: flex; flex-direction: column; min-width: 0; }
	.l { --tint: hsl(var(--h) 45% 55% / .16); display: flex; flex-direction: column; gap: 16px; min-width: 0; padding-bottom: 20px; }
	.r { display: flex; flex-direction: column; gap: 20px; min-width: 0; padding-top: 20px; box-shadow: inset 0 .5px 0 var(--line); }
	.hh { display: flex; align-items: flex-start; gap: 16px; min-width: 0; }
	.cv { flex: none; width: 96px; --poster-ratio: 2 / 3; }
	.cv.square { --poster-ratio: 1; }
	.cv :global(.poster) { border-radius: 10px; box-shadow: 0 0 0 1px var(--line); }
	.hw { min-width: 0; flex: 1; }
	h3 { margin: 0; font: 700 20px/1.2 var(--font-ui); letter-spacing: -.01em; overflow-wrap: anywhere; }
	.mt { color: var(--text-muted); font-weight: 500; }
	.sub { margin: 3px 0 0; color: var(--text-muted); font: 500 14px/1.4 var(--font-ui); }
	.sum { margin: 0; color: var(--text); font: 500 15px/1.4 var(--font-ui); overflow-wrap: anywhere; }
	hr { width: 100%; height: 1px; margin: 0; border: 0; background: var(--line); }
	h4 { margin: 0; font: 700 15px/1.2 var(--font-ui); }
	section h4 { margin-bottom: 12px; }
	.rh { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 36px; margin: -8px 0 -8px; }
	.clp { flex: none; display: grid; place-items: center; width: 36px; height: 36px; padding: 0; border: 0; border-radius: var(--r-btn); background: color-mix(in srgb, var(--text) 7%, transparent); color: var(--text-muted); cursor: pointer; }
	.clp:hover { color: var(--text); background: color-mix(in srgb, var(--text) 12%, transparent); }
	.clp:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.tv { display: flex; flex-direction: column; margin: 0; padding: 0; list-style: none; }
	.tv li { position: relative; display: flex; align-items: flex-start; gap: 14px; padding-bottom: 16px; }
	.tv li:last-child { padding-bottom: 0; }
	.tv li:not(:last-child)::before { content: ''; position: absolute; left: 4px; top: 14px; bottom: -2px; width: 1px; background: var(--surface-3, var(--line)); }
	.tv i { flex: none; width: 9px; height: 9px; margin-top: 5px; border-radius: 50%; background: color-mix(in srgb, var(--text) 55%, transparent); }
	.tv .waiting i { background: none; box-shadow: inset 0 0 0 1.5px var(--text-muted); }
	.tv .failed i { background: var(--fail); }
	.tv .needs i { background: var(--wait); }
	.tv .waiting b { color: var(--text-muted); }
	.tw { display: flex; flex-direction: column; min-width: 0; flex: 1; }
	.tw b { font: 600 14px/1.3 var(--font-ui); }
	.tw small { color: var(--text-muted); font: 500 13px/1.3 var(--font-ui); overflow-wrap: anywhere; }
	.tv time { flex: none; margin-inline-start: auto; color: var(--text-muted); font: 500 13px/1.3 var(--font-ui); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.kv { display: grid; grid-template-columns: 92px minmax(0, 1fr); gap: 9px 16px; margin: 0; font: 500 14px/1.4 var(--font-ui); }
	.kv dt { color: var(--text-muted); }
	.kv dd { margin: 0; min-width: 0; overflow-wrap: anywhere; font-weight: 600; font-variant-numeric: tabular-nums; }
	.kv dd.mono { font: 500 12.5px/1.5 var(--font-mono); }
	.path { display: inline-flex; align-items: flex-start; gap: 4px; min-width: 0; max-width: 100%; }
	.pv { min-width: 0; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: anywhere; }
	.cp { flex: none; display: grid; place-items: center; width: 24px; height: 24px; margin-top: -4px; padding: 0; border: 0; border-radius: var(--r-sm); background: none; color: var(--text-muted); cursor: pointer; }
	.cp:hover { background: var(--surface-2); color: var(--text); }
	.cp:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.rel { display: flex; align-items: center; gap: 12px; padding: 8px 8px 8px 14px; border-radius: var(--r-btn); background: var(--surface-2); }
	.rel > div { flex: 1; display: flex; flex-direction: column; gap: 2px; min-width: 0; }
	.rel .k { color: var(--text-muted); font: 500 13px/1.3 var(--font-ui); }
	.rel code { font: 500 12.5px/1.45 var(--font-mono); color: var(--text); overflow-wrap: anywhere; }
	.cb { flex: none; display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border: 0; border-radius: var(--r-btn); background: none; color: var(--text-muted); cursor: pointer; }
	.cb:hover { background: var(--surface-3, var(--surface-1)); color: var(--text); }
	.cb:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.acts { min-width: 0; }
	.acts:empty { display: none; }
	.acts > :global(.da) { --well: var(--surface-2); }
	.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

	@container (min-width: 620px) {
		.dp { display: grid; grid-template-columns: 340px minmax(0, 1fr); align-items: start; }
		.l { padding: 20px; background: linear-gradient(180deg, var(--tint), transparent 70%); }
		.r { padding: 20px 24px 22px; box-shadow: inset 1px 0 0 var(--line); }
	}
</style>
