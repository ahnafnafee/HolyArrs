<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	// The "Read from" choice of the read sheet and its From a backup fields: a
	// file picked in the browser, or a path to a config folder on the server.
	let {
		way = $bindable('api'),
		backupFile = $bindable(null),
		backupPath = $bindable(''),
		busy = false,
		again = false,
		onchange
	}: { way?: 'api' | 'backup'; backupFile?: File | null; backupPath?: string; busy?: boolean; again?: boolean; onchange: () => void } = $props();
</script>

{#if !again}
	<div class="srow">
		<div class="txt"><label for="move-way">{t('migrate.readFrom')}</label></div>
		<div class="ctl">
			<select id="move-way" class="input" bind:value={way} {onchange} disabled={busy} data-testid="read-way">
				<option value="api">{t('migrate.wayApi')}</option>
				<option value="backup">{t('migrate.wayBackup')}</option>
			</select>
		</div>
	</div>
{/if}
{#if way === 'backup'}
	<div class="srow">
		<div class="txt"><span class="label">{t('migrate.backupFile')}</span><span class="hint">{backupFile ? backupFile.name : t('migrate.backupFileHint')}</span></div>
		<div class="ctl">
			<label class="pick" aria-disabled={busy || !!backupPath.trim()}>
				{t('migrate.chooseFile')}
				<input id="move-backup-file" class="sr-only" type="file" accept=".zip,.db,.json,.xml,.conf,.ini,application/zip" disabled={busy || !!backupPath.trim()} onchange={(e) => { backupFile = e.currentTarget.files?.[0] ?? null; onchange(); }} data-testid="backup-file" />
			</label>
		</div>
	</div>
	<div class="srow">
		<div class="txt"><label for="move-backup">{t('migrate.backupPath')}</label><span class="hint">{t('migrate.backupPathHint')}</span></div>
		<div class="ctl"><input id="move-backup" class="input mono" type="text" bind:value={backupPath} oninput={onchange} placeholder="/config/import/radarr.zip" autocomplete="off" spellcheck="false" disabled={busy || !!backupFile} /></div>
	</div>
{/if}

<style>
	/* The file picker looks like a small button (as Restore from a file does on Backups). */
	.pick { display: inline-flex; align-items: center; min-height: 36px; padding: 0 16px; border-radius: var(--r-btn); background: var(--surface-2); color: var(--text); font: var(--t-headline); font-size: 15px; cursor: pointer; white-space: nowrap; transition: background var(--dur-fast) var(--ease-out); }
	.pick:hover { background: var(--surface-3); } .pick:has(input:focus-visible) { box-shadow: var(--focus-ring); } .pick[aria-disabled='true'] { opacity: .5; cursor: default; }
	@media (pointer: coarse) { .pick { min-height: 44px; } }
	.srow { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; column-gap: 16px; min-height: 52px; padding: 7px 0; border-top: 1px solid var(--line); }
	.srow:first-child { border-top: 0; } .srow > .txt { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
	.srow > .txt > :is(.label, label) { font: var(--t-callout); color: var(--text); } .srow > .txt > .hint { color: var(--text-muted); font: var(--t-footnote); }
	.srow > .ctl { justify-self: end; display: flex; align-items: center; gap: 8px; min-width: 0; } .srow > .ctl > .input { width: 260px; }
	@media (max-width: 600px) {
		.srow > .ctl > .input { width: min(260px, 46vw); }
	}
</style>
