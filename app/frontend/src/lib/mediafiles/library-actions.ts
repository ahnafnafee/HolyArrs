// The Library page's actions on several titles: run one call per title and say how it went.
import { api, message } from '../core/api.ts';
import { appLocale, t as tr } from '../core/i18n/i18n.svelte.ts';
import { serverWords } from '../core/i18n/server-words.ts';
import { plainReason } from '../core/plain.ts';
import { toasts } from '../core/toasts.svelte.ts';
import type { TitleView } from '../core/types.ts';
import type { RelinkResult } from './bulk.ts';

/** Runs run for each id in turn and answers how many failed. */
export async function eachTitle(ids: number[], run: (id: number) => Promise<unknown>): Promise<number> {
	let failed = 0;
	for (const id of ids) {
		try {
			await run(id);
		} catch {
			failed++;
		}
	}
	return failed;
}

/** Says how action went on total titles, failed of them failing. */
export function bulkReport(action: string, failed: number, total: number, note?: string, vars: Record<string, string> = {}) {
	const base = `library.report.${action}`;
	if (failed) toasts.push(tr(`${base}.${total === 1 ? 'partOne' : 'partMany'}`, { ok: total - failed, total, ...vars }), 'info', { body: tr('library.report.failedBody', { n: failed }) });
	else toasts.push(tr(`${base}.${total === 1 ? 'one' : 'many'}`, { n: total.toLocaleString(appLocale()), ...vars }), 'ok', note ? { body: note } : undefined);
}

export async function refreshTitle(t: TitleView) {
	try {
		await api.post(`/titles/${t.id}/refresh`, {});
		toasts.push(tr('library.page.refreshing', { name: t.name }), 'info');
	} catch (e) {
		toasts.push(tr('library.page.refreshFailed'), 'fail', { body: plainReason(message(e)).text });
	}
}

/** Says how a relink went; null when it could not run. */
export function relinkReport(rs: RelinkResult[] | null) {
	if (!rs) toasts.push(tr('mediafiles.bulk.relinkError'), 'info');
	else {
		const bad = rs.filter((r) => r.error);
		const ok = rs.length - bad.length;
		if (bad.length) toasts.push(tr('mediafiles.bulk.relinkDone', { n: ok.toLocaleString(appLocale()) }), 'info', { body: tr('mediafiles.bulk.relinkFailed', { names: bad.map((r) => `${r.name || '#' + r.title_id}: ${serverWords(r.error)}`).join('; ') }) });
		else toasts.push(tr('mediafiles.bulk.relinkDone', { n: ok.toLocaleString(appLocale()) }), 'ok');
	}
}
