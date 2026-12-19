<script lang="ts">
	import Words from '#lib/ui/Words.svelte';
	import { copyText } from '#lib/ui/clipboard.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import '#lib/ui/sections.css';
	import { IMAGE, goBackBackup, imageTag, type BackupRow } from './update-notice.ts';
	import { api } from '../core/api.ts';
	import { dateTime } from '../core/format.ts';
	import { toasts } from '../core/toasts.svelte.ts';

	let { version, canAct }: { version: string | undefined; canAct: boolean } = $props();

	let goBack = $state<BackupRow | null>(null);
	$effect(() => {
		const v = version;
		if (!canAct || !v) return;
		api.get<{ backups: BackupRow[] }>('/backups')
			.then((r) => (goBack = goBackBackup(r.backups, v)))
			.catch(() => (goBack = null));
	});

	async function copy(text: string) {
		try {
			if (!(await copyText(text))) throw new Error('copy');
			toasts.push(t('updates.goBack.copied'), 'ok');
		} catch {
			toasts.push(t('updates.goBack.copyFailed'), 'fail', { body: t('updates.goBack.copyFailedBody') });
		}
	}
</script>

{#if goBack?.from_version}
	{@const tag = imageTag(goBack.from_version)}
	<section class="sx-sec go-back" aria-labelledby="s-goback" data-testid="go-back">
		<div class="sx-h"><h2 id="s-goback">{t('updates.goBack.title', { version: goBack.from_version })}</h2></div>
		<div class="sx-card pad">
			<p>{t('updates.goBack.intro', { version: goBack.to_version ?? '', when: dateTime(goBack.created_at) })}</p>
			<ol>
				<li>
					{t('updates.goBack.step1a')}
					<span class="sx-code"><code data-testid="go-back-image">{IMAGE}:{tag}</code><button type="button" class="sx-b q" onclick={() => copy(`${IMAGE}:${tag}`)} aria-label={t('updates.goBack.copyImage')}>{t('updates.goBack.copy')}</button></span>
					<Words key="updates.goBack.step1b" vars={{ tag }} />
				</li>
				<li><Words key="updates.goBack.step2" /></li>
				<li><Words key="updates.goBack.step3" vars={{ version: goBack.from_version }} /></li>
			</ol>
			<p class="fine"><Words key="updates.goBack.fine" /></p>
		</div>
	</section>
{/if}

<style>
	.pad { padding: 16px 20px; display: grid; gap: 12px; }
	.go-back p { margin: 0; font: 500 14px/1.55 var(--font-ui); color: var(--text); }
	.go-back ol { margin: 0; padding-left: 1.4em; display: grid; gap: 10px; font: 500 14px/1.55 var(--font-ui); }
	.go-back .fine { font-size: 13px; color: var(--text-muted); }
</style>
