import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { api, message } from '../core/api.ts';
import { toasts } from '../core/toasts.svelte.ts';
import { recheckSettingsStatus } from './settings-status.svelte.ts';

async function setCopies(folder: number, on: boolean): Promise<boolean> {
	try {
		await api.put(`/library-folders/${folder}`, { copies_expected: on });
		await recheckSettingsStatus('library_folder');
		return true;
	} catch (e) {
		toasts.push(t('settings.libraryFolders.couldntSave'), 'fail', { body: message(e) });
		return false;
	}
}

// The same switch as on Settings > Library folders; the folder checks run again so the warning goes at once.
// The toast offers Undo, since one press here hides a warning that otherwise only comes back from Settings.
// onundo lets the page that pressed it refresh its own list after Undo.
export async function markCopiesExpected(folder: number, onundo?: () => unknown): Promise<void> {
	if (!(await setCopies(folder, true))) return;
	toasts.push(t('settings.libraryFolders.copiesExpectedState'), 'ok', {
		action: { label: t('discover.leftovers.undo'), run: () => void setCopies(folder, false).then((ok) => ok && onundo?.()) }
	});
}
