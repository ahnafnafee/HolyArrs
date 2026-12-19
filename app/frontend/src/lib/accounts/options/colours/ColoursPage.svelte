<!-- The theme editor's Colours page: one card per place (a small sample plus a strip of its colours). Hovering a colour lights it up in the preview. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	let { colOf, cname, hex, linked, parentOf, set, spot, hoverKey }: {
		colOf: (k: string) => string;
		cname: (k: string) => string;
		hex: (v: string) => string;
		linked: (k: string) => boolean;
		/** The colour an Auto colour follows. */
		parentOf: (k: string) => string;
		set: (k: string, hex: string) => void;
		spot: (k: string) => void;
		hoverKey: string;
	} = $props();

	const PLACES = [
		{ id: 'surfaces', keys: ['bg', 'surface-1', 'surface-2', 'surface-3', 'line', 'line-strong', 'scrim'] },
		{ id: 'words', keys: ['text', 'text-muted', 'text-faint', 'inverse'] },
		{ id: 'buttons', keys: ['accent', 'accent-text', 'on-accent'] },
		{ id: 'alerts', keys: ['ok', 'wait', 'fail', 'info'] }
	];
	/** Put on the outermost element of a swatch only. */
	const hv = (k: string) => ({ onpointerenter: () => spot(k), onpointerleave: () => spot(''), onfocusin: () => spot(k), onfocusout: () => spot('') });
</script>

{#snippet linkico()}<svg class="lico" viewBox="0 0 24 24" width="12" height="12" aria-hidden="true"><path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>{/snippet}
{#snippet stripsw(key: string)}
	{@const cv = colOf(key)}
	<label class="ssw" title="{cname(key)} · {hex(cv)}{linked(key) ? ' · ' + t('accounts.theme.ed.linkedTo', { name: cname(parentOf(key)) }) : ''}" {...hv(key)}>
		<span class="sfill" style:background={cv}><input type="color" value={hex(cv)} oninput={(e) => set(key, e.currentTarget.value)} aria-label={cname(key)} data-testid="theme-editor-{key}" />{#if linked(key)}<span class="slink">{@render linkico()}</span>{/if}</span>
		<span class="sname">{cname(key)}</span>
	</label>
{/snippet}
<!-- The small sample: one glance per place. -->
{#snippet pmock(pi: number)}
	<div class="pmock" aria-hidden="true" style:background={colOf('bg')}>
		{#if pi === 0}<i class="pm-card" style:background={colOf('surface-1')} style:box-shadow="0 0 0 1px {colOf('line')}, 0 4px 10px {colOf('scrim')}"><i style:background={colOf('surface-2')}></i></i>
		{:else if pi === 1}<span class="pm-txt"><b style:color={colOf('text')}>{t('accounts.theme.ed.sampleTitle')}</b><small style:color={colOf('text-muted')}>{t('accounts.theme.ed.sampleMeta')}</small><small style:color={colOf('text-faint')}>{t('accounts.theme.ed.sampleAdded')}</small></span>
		{:else if pi === 2}<span class="pm-btns"><i class="pm-btn" style:background={colOf('accent')} style:color={colOf('on-accent')}>{t('accounts.theme.ed.sampleRequest')}</i><b style:color={colOf('accent-text')}>{t('accounts.theme.ed.sampleDetails')}</b></span>
		{:else}<span class="pm-alerts">{#each ['ok', 'wait', 'fail', 'info'] as s (s)}<i style:background="color-mix(in srgb, {colOf(s)} 22%, {colOf('surface-1')})"><i style:background={colOf(s)}></i></i>{/each}</span>{/if}
	</div>
{/snippet}

<div class="cva">
	{#each PLACES as pl, pi (pl.id)}
		{@const hk = pl.keys.includes(hoverKey) ? hoverKey : ''}
		<div class="place">
			{@render pmock(pi)}
			<div class="pbody">
				<div class="phd"><span class="gname">{t('accounts.theme.ed.place.' + pl.id)}</span><span class="pcap" class:on={!!hk}>{#if hk}{cname(hk)} <span class="mono">{hex(colOf(hk))}</span>{:else}{t('accounts.theme.ed.colourCount', { n: pl.keys.length })}{/if}</span></div>
				<div class="strip">{#each pl.keys as key (key)}{@render stripsw(key)}{/each}</div>
			</div>
		</div>
	{/each}
</div>

<style>
	.cva { grid-column: 1 / -1; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; min-width: 0; align-self: stretch; grid-auto-rows: minmax(0, 1fr); }
	.gname { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-faint); font: 600 11px/16px var(--font-ui); letter-spacing: .06em; text-transform: uppercase; }
	.lico { flex: none; }
	.strip { display: flex; height: auto; min-height: 48px; border-radius: var(--r-card); overflow: hidden; box-shadow: 0 0 0 1px var(--line); }
	.ssw { position: relative; flex: 1 1 0; min-width: 0; display: grid; cursor: pointer; transition: flex-grow 200ms cubic-bezier(0.22, 1, 0.36, 1); }
	.sfill { position: relative; display: block; }
	.ssw + .ssw .sfill { box-shadow: inset 1px 0 0 color-mix(in srgb, var(--bg) 70%, transparent); }
	.sfill input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
	.ssw:hover, .ssw:focus-within { flex-grow: 1.6; }
	.ssw:focus-within { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: -2px; z-index: 1; }
	.sname { position: absolute; inset: auto 4px 4px 4px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; padding: 0 4px; border-radius: 4px; background: color-mix(in srgb, var(--surface-1) 85%, transparent); color: var(--text); font: 600 10px/16px var(--font-ui); pointer-events: none; opacity: 0; transition: opacity 150ms ease-out; }
	.ssw:hover .sname, .ssw:focus-within .sname { opacity: 1; }
	.slink { position: absolute; top: 4px; right: 4px; display: grid; place-items: center; width: 16px; height: 16px; border-radius: 50%; background: color-mix(in srgb, var(--surface-1) 80%, transparent); color: var(--text-muted); pointer-events: none; }
	.slink :global(.lico) { width: 10px; height: 10px; }
	.pmock { display: grid; place-items: center; min-height: 64px; border-radius: 8px; box-shadow: inset 0 0 0 1px var(--line); overflow: hidden; }
	.pm-card { display: grid; align-items: end; width: 64px; height: 40px; padding: 4px; border-radius: 6px; }
	.pm-card i { height: 8px; border-radius: 3px; }
	.pm-txt { display: grid; font: 600 13px/1.2 var(--font-ui); }
	.pm-txt small { font: 500 10px/1.3 var(--font-ui); }
	.pm-btns { display: grid; gap: 4px; justify-items: center; font: 600 11px/1 var(--font-ui); }
	.pm-btn { padding: 4px 12px; border-radius: 999px; font-style: normal; }
	.pm-alerts { display: grid; grid-template-columns: 1fr 1fr; gap: 4px; }
	.pm-alerts > i { display: flex; align-items: center; width: 28px; height: 12px; padding-inline: 4px; border-radius: 999px; }
	.pm-alerts > i i { width: 6px; height: 6px; border-radius: 50%; }
	.place { display: grid; grid-template-columns: 96px minmax(0, 1fr); gap: 12px; align-items: stretch; padding: 8px; border-radius: var(--r-card); background: var(--surface-2); }
	.pbody { display: grid; grid-template-rows: auto minmax(48px, 1fr); gap: 8px; min-width: 0; }
	.phd { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; min-width: 0; }
	.pcap { flex: none; font: 500 11px/16px var(--font-ui); color: var(--text-faint); transition: color 150ms ease-out; }
	.pcap.on { color: var(--text); }
	.pcap .mono { color: var(--text-muted); text-transform: uppercase; }
	@media (prefers-reduced-motion: reduce) { .ssw, .pcap { transition: none; } }
	@media (max-width: 767px) { .cva { grid-template-columns: minmax(0, 1fr); gap: 8px; grid-auto-rows: auto; } }
</style>
