<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { DEFAULT_RATINGS, MAX_RATINGS, RATING_SOURCES, ratingPicks, resetRatingPicks, setRatingPick } from '#lib/ui/rating-picks.svelte.ts';
	import { ThemePicker, ThemeAdmin, motionPref, setMotionPref, particlesPref, setParticlesPref, setParticlesAmount, type MotionChoice, backdrop, setBackdrop, type Backdrop, ABOUT_ITEMS, aboutIsDefault, aboutPicks, resetAboutPicks, setAboutPick, Table, LanguagePicker, LanguageRetry } from '#lib/accounts/index.ts';
	import { onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { setAutoplaySetting } from '#lib/core/trailer/autoplay.svelte.ts';
	import { look, setLook, minimalLook, type Look } from '#lib/core/look.svelte.ts';
	import { rowStatLines, type RowStat } from '#lib/discover/index.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	const aboutGroups = ['Information', 'Production', 'Links', 'Ratings', 'Feel'] as const;
	const isDefault = $derived(!ratingPicks.custom && ratingPicks.list.length === DEFAULT_RATINGS.length && DEFAULT_RATINGS.every((r) => ratingPicks.list.includes(r)));

	let backdropChoice = $state<Backdrop>(backdrop.value);
	const backdrops = $derived<{ value: Backdrop; label: string }[]>([
		{ value: 'plain', label: t('settings.appearance.plain') },
		{ value: 'posters', label: t('settings.appearance.posterWall') }
	]);
	let motionChoice = $state<MotionChoice>(motionPref.value);
	const motions = $derived<{ value: MotionChoice; label: string }[]>([
		{ value: 'system', label: t('settings.appearance.automatic') },
		{ value: 'reduce', label: t('settings.appearance.motionReduce') }
	]);
	let lookChoice = $state<Look>(look.value);
	const looks = $derived<{ value: Look; label: string }[]>([
		{ value: 'full', label: t('settings.appearance.lookFull') },
		{ value: 'minimal', label: t('settings.appearance.lookMinimal') }
	]);

	// App-wide looks (settings people only): trailers and the sign-in page.
	type AppLooks = { autoplay_trailers: boolean; signin_library_art?: boolean; discreet_signin?: boolean };
	let autoplay = $state<boolean | null>(null);
	let signinArt = $state(false);
	let discreetSignin = $state(false);
	let busy = $state(false);
	let appError = $state('');
	async function loadApp() {
		try {
			const s = await api.get<AppLooks>('/settings/ui');
			autoplay = s.autoplay_trailers;
			signinArt = s.signin_library_art === true;
			discreetSignin = s.discreet_signin === true;
		} catch {
			autoplay = null;
		}
	}
	async function saveApp(field: keyof AppLooks, on: boolean, box: HTMLInputElement) {
		busy = true;
		appError = '';
		try {
			const s = await api.put<AppLooks>('/settings/ui', { [field]: on });
			if (field === 'autoplay_trailers') {
				autoplay = s.autoplay_trailers ?? on;
				setAutoplaySetting(autoplay);
				toasts.push(autoplay ? t('settings.appearance.autoplayOn') : t('settings.appearance.autoplayOff'), 'ok');
			} else if (field === 'signin_library_art') {
				signinArt = s.signin_library_art ?? on;
				toasts.push(signinArt ? t('settings.appearance.artLibrary') : t('settings.appearance.artTrending'), 'ok');
			} else {
				discreetSignin = s.discreet_signin ?? on;
				toasts.push(t('settings.appearance.discreetSigninSaved'), 'ok');
			}
		} catch (e) {
			// Put the box back and say why next to it, so a failed save is never silent.
			box.checked = !on;
			appError = t('settings.appearance.notSaved', { reason: message(e) });
			toasts.push(t('settings.appearance.couldntSave'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}

	// Explore row titles: smart titles against plain ones, counted on this server only (owner).
	type TitleStat = { layer: string; shown: number; opens: number; asks: number; rate: string };
	let titleStats = $state<TitleStat[] | null>(null);
	const layerWords = $derived<Record<string, string>>({
		occasion: t('settings.appearance.layerOccasion'),
		time: t('settings.appearance.layerTime'),
		genre: t('settings.appearance.layerGenre'),
		taste: t('settings.appearance.layerTaste'),
		reason: t('settings.appearance.layerReason'),
		plain: t('settings.appearance.layerPlain')
	});
	async function loadTitleStats() {
		try {
			const a = await api.get<{ layers: Omit<TitleStat, 'rate'>[] }>('/explore/title-stats');
			titleStats = a.layers.map((l) => ({ ...l, layer: layerWords[l.layer] ?? l.layer, rate: l.shown ? `${(((l.opens + l.asks) / l.shown) * 100).toFixed(1)}%` : '–' }));
		} catch {
			titleStats = null;
		}
	}
	// Explore rows: opens and requests per row, summed over everyone, counted on this server only (owner and admins).
	const seesRowStats = $derived(session.s.role === 'owner' || session.s.role === 'admin');
	let rowStats = $state<RowStat[] | null>(null);
	const rowStatRows = $derived(rowStats ? rowStatLines(rowStats, serverWords, (type) => t('settings.appearance.row.' + type)) : []);
	async function loadRowStats() {
		try {
			rowStats = (await api.get<{ rows: RowStat[] }>('/explore/row-stats')).rows;
		} catch {
			rowStats = null;
		}
	}
	onMount(() => {
		if (session.can('settings')) void loadApp();
		if (seesRowStats) void loadRowStats();
		if (session.s.role === 'owner' && !session.held('row_title_stats')) void loadTitleStats();
	});
</script>

<svelte:head><title>{t('core.settings.appearance.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('settings.appearance.title')} />


<SettingsCard id="theme-card" title={t('accounts.theme.themesTitle')} description={t('accounts.theme.themesDesc')} icon="appearance">
	<div id="theme" tabindex="-1"><ThemePicker /></div>
</SettingsCard>

{#if session.s.role === 'owner' || session.s.role === 'admin'}
	<SettingsCard id="theme-admin-card" title={t('settings.appearance.themeAdmin')} description={t('settings.appearance.themeAdminDesc')} icon="appearance">
		<ThemeAdmin />
	</SettingsCard>
{/if}

<SettingsCard id="look-card" title={t('settings.appearance.look')} description={t('settings.appearance.lookDesc')} icon="appearance">
	<div id="look" tabindex="-1">
		<SegmentedControl label={t('settings.appearance.look')} options={looks} bind:value={lookChoice} onchange={(v) => setLook(v)} />
	</div>
</SettingsCard>

<SettingsCard id="language-card" title={t('accounts.language.label')} description={t('accounts.language.hint')} icon="appearance">
	<LanguagePicker id="language" />
	<LanguageRetry />
</SettingsCard>

<SettingsCard id="backdrop-card" title={t('settings.appearance.background')} description={t('settings.appearance.backgroundDesc')} icon="appearance">
	<div id="backdrop" tabindex="-1">
		<SegmentedControl label={t('settings.appearance.background')} options={backdrops} bind:value={backdropChoice} onchange={(v) => setBackdrop(v)} />
		{#if minimalLook()}<p class="look-hint" data-testid="wall-off-minimal">{t('settings.appearance.wallOffMinimal')}</p>{/if}
	</div>
</SettingsCard>

<SettingsCard id="ratings-card" title={t('settings.appearance.ratings')} description={t('settings.appearance.ratingsDesc')} icon="star">
	<ul class="picks" id="ratings" tabindex="-1">
		{#each RATING_SOURCES as r (r.id)}
			<li>
				<label class="switch" data-testid="rating-pick-{r.id}">
					<input type="checkbox" checked={ratingPicks.list.includes(r.id)} disabled={!ratingPicks.list.includes(r.id) && ratingPicks.list.length >= MAX_RATINGS} onchange={(e) => setRatingPick(r.id, e.currentTarget.checked)} />
					<span class="sw" aria-hidden="true"></span>
					<span><b>{r.name}</b><br /><span class="hint">{r.about}</span></span>
				</label>
			</li>
		{/each}
	</ul>
	{#if !isDefault}<Button variant="secondary" onclick={resetRatingPicks}>{t('settings.appearance.reset')}</Button>{/if}
</SettingsCard>

<SettingsCard id="about-card" title={t('settings.appearance.about')} description={t('settings.appearance.aboutDesc')} icon="info">
	{#each aboutGroups as g (g)}
		<h3 class="grp">{t('settings.appearance.group.' + g.toLowerCase())}</h3>
		<ul class="picks">
			{#each ABOUT_ITEMS.filter((i) => i.group === g) as it (it.id)}
				<li>
					<label class="switch" data-testid="about-pick-{it.id}">
						<input type="checkbox" checked={aboutPicks.list.includes(it.id)} onchange={(e) => setAboutPick(it.id, e.currentTarget.checked)} />
						<span class="sw" aria-hidden="true"></span>
						<span><b>{it.name}</b></span>
					</label>
				</li>
			{/each}
		</ul>
	{/each}
	{#if !aboutIsDefault()}<Button variant="secondary" onclick={resetAboutPicks}>{t('settings.appearance.reset')}</Button>{/if}
</SettingsCard>

{#if autoplay !== null}
	<SettingsCard id="autoplay-card" title={t('settings.appearance.everyone')} description={t('settings.appearance.everyoneDesc')} icon="tv">
		<div data-testid="autoplay-setting">
			<label class="checkline">
				<input id="autoplay-trailers" type="checkbox" checked={autoplay} disabled={busy} onchange={(e) => saveApp('autoplay_trailers', e.currentTarget.checked, e.currentTarget)} />
				<span><b>{t('settings.appearance.autoplay')}</b><br /><span class="hint">{t('settings.appearance.autoplayHint')}</span></span>
			</label>
			<label class="checkline" data-testid="signin-art-setting">
				<input id="signin-art" type="checkbox" checked={signinArt} disabled={busy || discreetSignin} onchange={(e) => saveApp('signin_library_art', e.currentTarget.checked, e.currentTarget)} />
				<span><b>{t('settings.appearance.signinArt')}</b><br /><span class="hint">{t('settings.appearance.signinArtHint')}</span></span>
			</label>
			<label class="checkline">
				<input id="discreet-signin" type="checkbox" checked={discreetSignin} disabled={busy} onchange={(e) => saveApp('discreet_signin', e.currentTarget.checked, e.currentTarget)} />
				<span><b>{t('settings.appearance.discreetSignin')}</b><br /><span class="hint">{t('settings.appearance.discreetSigninHint')}</span></span>
			</label>
			{#if appError}<p class="app-error" role="alert" data-testid="autoplay-error">{appError}</p>{/if}
		</div>
	</SettingsCard>
{/if}

{#if seesRowStats && rowStats}
	<SettingsCard id="row-stats-card" title={t('settings.appearance.rowStats')} description={t('settings.appearance.rowStatsDesc')} icon="compass">
		<Table
			caption={t('settings.appearance.rowStats')}
			columns={[{ key: 'row', label: t('settings.appearance.colRow') }, { key: 'opens', label: t('settings.appearance.colOpens'), align: 'end' }, { key: 'asks', label: t('settings.appearance.colRequests'), align: 'end' }]}
			rows={rowStatRows}
			rowKey={(r) => r.key}
			empty={t('settings.appearance.noRows')}
		/>
	</SettingsCard>
{/if}

{#if session.s.role === 'owner' && titleStats}
	<SettingsCard id="row-titles-card" title={t('settings.appearance.rowTitles')} description={t('settings.appearance.last30')}>
		<Table
			caption={t('settings.appearance.rowTitles')}
			columns={[{ key: 'layer', label: t('settings.appearance.colFrom') }, { key: 'shown', label: t('settings.appearance.colShown'), align: 'end' }, { key: 'opens', label: t('settings.appearance.colOpens'), align: 'end' }, { key: 'asks', label: t('settings.appearance.colRequests'), align: 'end' }, { key: 'rate', label: t('settings.appearance.colRate'), align: 'end' }]}
			rows={titleStats}
			rowKey={(r) => r.layer}
			empty={t('settings.appearance.noRows')}
		/>
	</SettingsCard>
{/if}

<SettingsCard id="motion-card" title={t('settings.appearance.motion')}>
	<div id="motion" tabindex="-1">
		<SegmentedControl label={t('settings.appearance.motion')} options={motions} bind:value={motionChoice} onchange={(v) => setMotionPref(v)} />
		{#if motionChoice === 'system'}<p class="motion-line">{t('settings.appearance.motionNote')}</p>{/if}
	</div>
	<label class="switch particles-row" data-testid="show-particles"><input type="checkbox" checked={particlesPref.on} onchange={(e) => setParticlesPref(e.currentTarget.checked)} /><span class="sw" aria-hidden="true"></span><span>{t('accounts.theme.showParticles')}</span></label>
	<p class="motion-line particles-note">{t('accounts.theme.showParticlesNote')}</p>
	{#if particlesPref.on}
		<label class="amount-row" data-testid="particle-amount">
			<span>{t('accounts.theme.particleAmount')}</span>
			<input type="range" min="0" max="100" step="5" value={particlesPref.amount} oninput={(e) => setParticlesAmount(Number(e.currentTarget.value))} aria-valuetext="{particlesPref.amount * 2}%" />
			<output>{particlesPref.amount * 2}%</output>
		</label>
		<p class="motion-line particles-note">{t('accounts.theme.particleAmountNote')}</p>
	{/if}
</SettingsCard>

<style>
	.app-error { margin: 8px 0 0; color: var(--fail-text, var(--fail)); font: var(--t-subhead); overflow-wrap: anywhere; }
	/* Group names inside the sheet: room above, no divider lines through or under them. */
	.grp { padding-top: 22px !important; padding-bottom: 2px !important; box-shadow: none !important; }
	.grp:first-child { padding-top: 16px !important; }
	/* One row height and one divider for every switch row. */
	.picks { display: flex; flex-direction: column; gap: 0; margin: 0; padding-block: 0 !important; list-style: none; box-shadow: none !important; }
	.picks > li { padding: 6px 0; }
	.picks > li + li { box-shadow: inset 0 1px 0 var(--line); }
	.look-hint { margin: 8px 0 0; color: var(--text-muted); font: var(--t-subhead); }
	.motion-line { margin: 0; padding-block: 14px; color: var(--text-muted); font: var(--t-subhead); }
	.particles-row { min-height: 44px; box-shadow: inset 0 1px 0 var(--line); }
	.particles-note { padding-block: 0 14px; }
	/* Label, slider and value on one line, with the same divider as the switch rows. */
	.amount-row { display: grid; grid-template-columns: max-content minmax(80px, 1fr) 5ch; align-items: center; gap: 12px; min-height: 44px; box-shadow: inset 0 1px 0 var(--line); font: var(--t-body); color: var(--text); }
	.amount-row span { white-space: nowrap; }
	.amount-row input { width: 100%; accent-color: var(--accent); }
	.amount-row output { color: var(--text-muted); font-variant-numeric: tabular-nums; text-align: end; }
</style>
