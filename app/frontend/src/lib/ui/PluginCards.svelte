<script lang="ts">
	// Cards from plugins (Home widgets, title page sections), drawn by HolyArrs from plain data.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { cardLink, type PluginCard } from './plugin-cards.ts';
	import Icon from './Icon.svelte';

	let { cards, testid = 'plugin-cards' }: { cards: PluginCard[]; testid?: string } = $props();
</script>

{#if cards.length}
	<div class="cards" data-testid={testid}>
		{#each cards as c (c.plugin)}
			<section class="card" aria-label={c.title}>
				<h2 dir="auto">{c.title}</h2>
				{#if c.rows.length}
					<ul>
						{#each c.rows as r, i (i)}
							{@const link = cardLink(r.link)}
							{@const href = link?.href}
							{#if r.value}
								<!-- A figure row reads like a Home tile: the value large, the text beside it at caption size. -->
								<li class="stat">
									{#if href}
										{#if link.external}
											<!-- An external link leaves HolyArrs: it opens in a new tab, marked with the arrow-out icon and the site it opens. -->
											<a class="fig" {href} target="_blank" rel="noopener noreferrer" aria-label="{r.text} {t('plugins.opensOutside', { host: link.host ?? '' })}"><span class="num" dir="auto">{r.value}</span> <span class="what" dir="auto">{r.text}</span> <Icon name="arrowUpRight" size={13} /></a>
										{:else}
											<a class="fig" {href}><span class="num" dir="auto">{r.value}</span> <span class="what" dir="auto">{r.text}</span></a>
										{/if}
									{:else}
										<span class="fig"><span class="num" dir="auto">{r.value}</span> <span class="what" dir="auto">{r.text}</span></span>
									{/if}
									{#if r.sub}<span class="sub" dir="auto">{r.sub}</span>{/if}
								</li>
							{:else}
								<li>
									{#if link}
										{#if link.external}<a {href} dir="auto" target="_blank" rel="noopener noreferrer" aria-label="{r.text} {t('plugins.opensOutside', { host: link.host ?? '' })}">{r.text}<Icon name="arrowUpRight" size={13} /></a>{:else}<a {href} dir="auto">{r.text}</a>{/if}
									{:else}<span dir="auto">{r.text}</span>{/if}
									{#if r.sub}<span class="sub" dir="auto">{r.sub}</span>{/if}
								</li>
							{/if}
						{/each}
					</ul>
				{/if}
			</section>
		{/each}
	</div>
{/if}

<style>
	.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr)); gap: 12px; }
	.card { min-width: 0; padding: 16px; border-radius: var(--r-modal); background: linear-gradient(180deg, var(--sheet-a), var(--sheet-b)); box-shadow: var(--edge), var(--drop); }
	h2 { font: var(--t-headline); overflow-wrap: anywhere; }
	ul { list-style: none; margin: 8px 0 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
	li { display: flex; flex-direction: column; min-width: 0; }
	li a, li span { overflow-wrap: anywhere; }
	li a { color: var(--text); text-decoration: underline; text-underline-offset: 2px; min-height: 24px; }
	li a:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.sub { color: var(--text-muted); font: var(--t-footnote); }
	/* Figure rows use the Home tiles' number and caption exactly (HomeOverview .num, .num small, .sm): same face,
	   size, weight and tracking, so a plugin's figures sit level with the app's own. The whole figure is the link,
	   without an underline, like a tile. */
	li.stat:first-child { margin-top: 8px; }
	li.stat + li.stat { margin-top: 12px; }
	.fig { display: flex; align-items: baseline; flex-wrap: wrap; column-gap: 5px; min-width: 0; color: var(--text); }
	a.fig { text-decoration: none; min-height: 0; border-radius: var(--r-sm); }
	a.fig:hover .what { color: var(--text); }
	.num { font: 800 40px / 1 var(--font-display); letter-spacing: -0.04em; font-variant-numeric: tabular-nums; white-space: nowrap; }
	.what { min-width: 0; font: 500 13px / 1 var(--font-ui); color: var(--text-muted); overflow-wrap: anywhere; }
	.stat .sub { margin-top: 5px; }
	/* Shrink exactly when the Home tiles do (they follow the Home column, not the screen); the screen rule covers title pages. */
	@media (max-width: 767px) { .num { font-size: 30px; } .what { font-size: 12px; } }
	@container home (max-width: 900px) { .num { font-size: 30px; } .what { font-size: 12px; } }
	@media (forced-colors: active) { .card { border: 1px solid CanvasText; } }
</style>
