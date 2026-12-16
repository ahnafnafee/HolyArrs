// The Undo toast of decisions that wait out their Undo time on the Requests page.
import { toasts } from '../core/toasts.svelte.ts';
import { t } from '../core/i18n/i18n.svelte.ts';

type Waiting = Record<number, { sending?: boolean; timer: ReturnType<typeof setTimeout> }>;

export function createOfferUndo(pending: Waiting, ms: number) {
	// Each waiting decision's Undo toast, so leaving the page can take the Undo away.
	const undoToast = new Map<number, number>();
	function offerUndo(ids: number[], words: string, body?: string) {
		const toastId = toasts.push(words, 'ok', {
			...(body ? { body } : {}),
			ms,
			action: {
				label: t('requests.page.undo'),
				run: () => {
					for (const id of ids) {
						const p = pending[id];
						if (!p || p.sending) continue;
						clearTimeout(p.timer);
						delete pending[id];
					}
				}
			}
		});
		for (const id of ids) undoToast.set(id, toastId);
	}
	return { offerUndo, undoToast };
}
