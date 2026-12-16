// The personal Requests tile: one status per request, a colour and a plain reason.
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import { date } from '#lib/core/format.ts';
import type { Ask } from '#lib/core/types.ts';

/** green: on its way; yellow: waiting, nothing for the person to do; red: it will not arrive unless someone acts. */
export type RequestTone = 'green' | 'yellow' | 'red';

export interface RequestStatus {
	tone: RequestTone;
	/** One short plain line: why it is that colour. */
	reason: string;
}

/**
 * requestStatus says where one of the person's own open requests stands, in the
 * words the Requests page already uses. Nothing is fetched: it reads the ask.
 */
export function requestStatus(a: Pick<Ask, 'state' | 'problem' | 'title_id' | 'adding' | 'step'>): RequestStatus {
	if (a.state === 'turned_down') return { tone: 'red', reason: t('home.requestTurnedDown') };
	if (a.state === 'asked') return { tone: 'yellow', reason: t('home.requestWaitingApproval') };
	if (a.state === 'available') return { tone: 'green', reason: t('home.requestInLibrary') };
	// Approved from here on.
	if (a.problem) return { tone: 'red', reason: serverWords(a.problem) };
	if (a.adding) return { tone: 'yellow', reason: t('home.requestAdding') };
	if (!a.title_id) return { tone: 'red', reason: t('requests.cards.couldNotAdd') };
	switch (a.step?.kind) {
		case 'downloading':
			return { tone: 'green', reason: t('requests.cards.step.downloading') };
		case 'importing':
			return { tone: 'green', reason: t('requests.cards.step.importing') };
		case 'searching':
			return { tone: 'yellow', reason: t('home.requestLooking') };
		case 'waiting':
			return a.step.failed ? { tone: 'red', reason: t('requests.cards.step.failed') } : { tone: 'yellow', reason: t('home.requestLooking') };
		case 'not_out':
			return { tone: 'yellow', reason: a.step.out_at ? t('requests.cards.step.outOn', { date: date(a.step.out_at) }) : t('requests.cards.step.notOut') };
		case 'waiting_on_admin':
			return { tone: 'red', reason: t('requests.cards.step.waitingAdmin') };
		case 'not_kept':
			return { tone: 'red', reason: t('requests.cards.step.notKept') };
	}
	return { tone: 'yellow', reason: t('home.requestLooking') };
}
