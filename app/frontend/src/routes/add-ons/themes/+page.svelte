<!-- Add-ons › Themes: the theme list, drawn and used like the Plugins page. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { ThemeHub } from '#lib/plugins/index.ts';
	import AddOnsTabs from '../AddOnsTabs.svelte';
	import '../../(frame)/settings-content.css';
</script>

<svelte:head><title>{t('accounts.theme.themesTitle')} · {t('plugins.title')} · HolyArrs</title></svelte:head>
<h1 class="sr-only">{t('plugins.title')}</h1>
<AddOnsTabs />
<div data-testid="addons-themes"><ThemeHub /></div>
