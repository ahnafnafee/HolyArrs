// Stopping one copy (Version) of a movie or show: no longer keep it up to date, with or without its files.
import { api, ApiError, message } from '#lib/core/api.ts';
import { toasts } from '#lib/core/toasts.svelte.ts';
import { t, tn } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import { ask } from '#lib/ui/ask.svelte.ts';
import type { MenuItem } from '#lib/ui/Menu.svelte';
import type { VersionView } from '#lib/core/types.ts';

type Plan = { delete_at_once?: boolean; held: unknown[]; kept: { why: string; reason?: string }[] };

// A show always offers to stop: episodes kept on their own can stay wanted while the Version's own switch is off.
export function stopItems(titleId: number, v: VersionView, opts: { show?: boolean; hasFiles?: boolean }, onchange: () => void | Promise<void>): MenuItem[] {
	const out: MenuItem[] = [];
	const label = v.label;
	if (!v.keep_up_to_date && !v.look_only) out.push({ label: t('mediafiles.version.keep', { label }), icon: 'bell', onselect: () => void keep(titleId, v, onchange) });
	if (v.keep_up_to_date || opts.show) out.push({ label: t('mediafiles.version.stop', { label }), icon: 'pause', onselect: () => void stop(titleId, v, onchange) });
	if (opts.hasFiles && !v.look_only) out.push({ label: t('mediafiles.version.stopDelete', { label }), icon: 'trash', destructive: true, onselect: () => void stopDelete(titleId, v, onchange) });
	return out;
}

async function keep(titleId: number, v: VersionView, onchange: () => void | Promise<void>) {
	await run(async () => { await api.put(`/titles/${titleId}/versions/${v.id}`, { keep_up_to_date: true }); }, onchange);
}

async function stop(titleId: number, v: VersionView, onchange: () => void | Promise<void>) {
	if (!(await ask(t('mediafiles.version.stopConfirm', { label: v.label }), { yes: t('mediafiles.version.stopYes') }))) return;
	await run(async () => { await api.post(`/titles/${titleId}/delete`, { version_id: v.id, apply: true }); }, onchange);
}

// The server plans first, so the question says how many files move.
export async function stopDelete(titleId: number, v: VersionView, onchange: () => void | Promise<void>) {
	const body = { version_id: v.id, delete_files: true, acknowledge_protection: false };
	let nothing = false;
	await run(async () => {
		let plan = await api.post<Plan>(`/titles/${titleId}/delete`, { ...body, apply: false });
		// A protected copy is deleted only once the person says they understand.
		if (!plan.held.length && plan.kept.some((k) => k.reason === 'protected')) {
			if (!(await ask(t('mediafiles.copy.understand'), { yes: t('mediafiles.version.deleteYes'), danger: true }))) return false;
			body.acknowledge_protection = true;
			plan = await api.post<Plan>(`/titles/${titleId}/delete`, { ...body, apply: false });
		}
		if (!plan.held.length) {
			// No files at all, or hands-off mode: what is left to ask is the plain stop.
			nothing = !plan.kept.length;
			if (!nothing) toasts.push(t('mediafiles.version.failed'), 'fail', { body: serverWords(plan.kept[0].why) });
			return false;
		}
		const question = t(plan.delete_at_once ? 'mediafiles.version.forGoodConfirm' : 'mediafiles.version.deleteConfirm', { label: v.label, files: tn('mediafiles.unit.file', plan.held.length) })
			+ (plan.kept.length ? ` ${t('mediafiles.version.filesStay', { files: tn('mediafiles.unit.file', plan.kept.length) })}` : '');
		if (!(await ask(question, { yes: t('mediafiles.version.deleteYes'), danger: true }))) return false;
		await api.post(`/titles/${titleId}/delete`, { ...body, apply: true });
	}, onchange);
	if (nothing) await stop(titleId, v, onchange);
}

// Main goes only when the server names the Version that takes over.
export function canRemove(v: Pick<VersionView, 'hands_main_to'> & { main: boolean }): boolean {
	return !v.main || !!v.hands_main_to;
}

// Adds to the remove question which Version becomes main, when the main one goes.
export function removeQuestion(question: string, v: VersionView, versions: VersionView[]): string {
	const next = v.main ? versions.find((o) => o.id === v.hands_main_to) : undefined;
	return next ? `${question} ${t('movies.versions.becomesMain', { next: next.label })}` : question;
}

// Removes a copy. While its deleted files wait in Recently deleted the server asks first, since they can't come back after.
export async function removeCopy(titleId: number, v: VersionView): Promise<boolean> {
	const path = `/titles/${titleId}/versions/${v.id}`;
	try {
		await api.del(path);
		return true;
	} catch (e) {
		const held = e instanceof ApiError && e.status === 409 ? e.body.held : undefined;
		if (typeof held !== 'number') throw e;
		if (!(await ask(t('mediafiles.version.removeHeld', { label: v.label, files: tn('mediafiles.unit.file', held) }), { yes: t('ui.ask.remove'), danger: true }))) return false;
		await api.del(`${path}?held=drop`);
		return true;
	}
}

async function run(save: () => Promise<boolean | void>, onchange: () => void | Promise<void>) {
	try {
		if ((await save()) === false) return;
	} catch (e) {
		toasts.push(t('mediafiles.version.failed'), 'fail', { body: message(e) });
	}
	// Also after a failure: part of a delete may have happened.
	await onchange();
}
