<!-- The rows under the theme cards: light or dark, accent colour, colour-blind status colours and this device only. Each row has a name and one line on what it does. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { theme, switchTheme, setThemePick, activeTheme, type ThemeChoice } from './theme.svelte.ts';
	import { themeModes } from './theme-apply.ts';

	type AccentWay = 'theme' | 'custom' | 'poster';
	const dual = $derived(themeModes(activeTheme()).length === 2);
	let mode = $state<ThemeChoice>(theme.choice);
	let way = $state<AccentWay>(theme.posterAccent ? 'poster' : theme.accent ? 'custom' : 'theme');
	let colour = $state(theme.accent || activeTheme()[theme.value]?.accent || '#ff453a');
	$effect(() => {
		mode = theme.choice;
	});

	const modes = $derived<{ value: ThemeChoice; label: string; icon: 'sun' | 'moon' | 'settings'; disabled?: boolean }[]>([
		{ value: 'light', label: t('accounts.theme.light'), icon: 'sun', disabled: !activeTheme().light },
		{ value: 'dark', label: t('accounts.theme.dark'), icon: 'moon', disabled: !activeTheme().dark },
		{ value: 'system', label: t('accounts.theme.system'), icon: 'settings', disabled: !dual }
	]);
	const ways = $derived<{ value: AccentWay; label: string }[]>([
		{ value: 'theme', label: t('accounts.theme.accentTheme') },
		{ value: 'custom', label: t('accounts.theme.accentCustom') },
		{ value: 'poster', label: t('accounts.theme.accentPoster') }
	]);

	function setWay(v: AccentWay) {
		way = v;
		switchTheme({ accent: v === 'custom' ? colour : '', posterAccent: v === 'poster' });
	}
	// The picker fires on every drag step: the page follows at once, the account is saved when the person lets go.
	function liveColour(v: string) {
		colour = v;
		setThemePick({ accent: v });
	}
</script>

<div class="rows">
	<div class="row">
		<div class="say"><b id="th-mode">{t('accounts.theme.mode')}</b><span class="hint">{t('accounts.theme.modeDesc')}</span></div>
		<div class="ctl"><SegmentedControl label={t('accounts.theme.mode')} options={modes} bind:value={mode} testid="theme-mode" onchange={(v) => switchTheme({ mode: v })} /></div>
	</div>
	<!-- No accent setting; every theme uses its own accent. -->
	<div class="row">
		<label class="switch">
			<input type="checkbox" checked={theme.colourBlind} data-testid="theme-colour-blind" onchange={(e) => switchTheme({ colourBlind: e.currentTarget.checked }, false)} />
			<span class="sw" aria-hidden="true"></span>
			<span class="say"><b>{t('accounts.theme.colourBlind')}</b><span class="hint">{t('accounts.theme.colourBlindDesc')}</span></span>
		</label>
	</div>
	<div class="row">
		<label class="switch">
			<input type="checkbox" checked={theme.deviceOnly} data-testid="theme-device-only" onchange={(e) => switchTheme({ deviceOnly: e.currentTarget.checked }, false)} />
			<span class="sw" aria-hidden="true"></span>
			<span class="say"><b>{t('accounts.theme.deviceOnly')}</b><span class="hint">{t('accounts.theme.deviceOnlyDesc')}</span></span>
		</label>
	</div>
</div>

<style>
	.rows { display: grid; padding-bottom: 4px; margin-bottom: 8px; box-shadow: inset 0 -1px 0 var(--line); }
	.row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; padding-block: 12px; }
	.row + .row { box-shadow: inset 0 1px 0 var(--line); }
	.say { display: grid; gap: 2px; min-width: min(100%, 220px); flex: 1 1 220px; }
	.say b { font: 600 15px/1.35 var(--font-ui); }
	.hint { color: var(--text-muted); font: var(--t-subhead); }
	.ctl { flex: 0 1 auto; min-width: 0; }
	.switch { width: 100%; }
	@media (max-width: 560px) { .ctl { flex-basis: 100%; } }
</style>
