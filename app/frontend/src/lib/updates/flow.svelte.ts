// One update from the press to the new version. The page asks once, opens the Updates tab, starts the update and follows it over the restart; the update screen (UpdateScreen.svelte) draws what `flow.run` says.
import { goto } from '$app/navigation';
import { page, updated } from '$app/state';
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import { ask } from '#lib/ui/ask.svelte.ts';
import { api, ApiError, message } from '../core/api.ts';
import { appPath, to as path } from '../core/paths.ts';
import { session } from '../core/session.svelte.ts';
import { toasts } from '../core/toasts.svelte.ts';
import { inTheMiddle, leaveWord } from './new-build.ts';
import { awayFrom, canInstall, isView, same, stepOf, verdict, type Away, type InstallView, type StepId } from './steps.ts';
import { plainVersion } from './update-notice.ts';

export type Run = {
	from: string;
	/** '' when this page only knows that HolyArrs is updating. */
	to: string;
	back: boolean;
	step: StepId;
	seen: StepId[];
	/** What it waits for. */
	what: string;
	got: number;
	size: number;
	away: Away;
	/** When the server went away, 0 while it answers. */
	awayAt: number;
	hidden: boolean;
	/** What the server says when it can't start. */
	why: string;
	/** Why it ended without the new version. */
	end: string;
	/** Another person's update, on a page that may not read its steps. */
	guest: boolean;
	/** The press is still on its way: what the server says until then is about before it. */
	sending: boolean;
	/** The press got no answer, so nobody knows yet whether it started. */
	lost: boolean;
	/** When the last going back and the last failure were, as this began. */
	note?: string;
	failed?: string;
	at: number;
};

export const flow = $state<{ run: Run | null; view: InstallView | null }>({ run: null, view: null });

const EVERY = 1000;
const BLIP_MS = 10_000;
const TAB = '/health?tab=updates';
/** Where the steps are read; page=1 is for pages that follow an update over the restart (see installGet). */
const INSTALL = '/app/update/install?page=1';
let timer: ReturnType<typeof setTimeout> | undefined;
let asking = false;

/** Closing hides the screen; the update goes on. Not once the server restarts, and not while going back. */
export const canHide = (r: Run) => !!r.end || r.lost || (!r.back && !r.guest && !r.away && r.step !== 'restarting' && r.step !== 'copying');

export function hide(): void {
	const r = flow.run;
	if (!r || !canHide(r)) return;
	if (r.end) flow.run = null;
	else r.hidden = true;
}

/** Every Update button: opens the Updates tab, asks once and starts there. */
export async function startUpdate(latest?: string): Promise<void> {
	const r = flow.run;
	if (r && !r.end) return void (r.hidden = false);
	if (asking) return;
	asking = true;
	try {
		if (!session.can('users')) return void (await openTab());
		let v: InstallView;
		try {
			v = await read();
		} catch (e) {
			// Signed out: the sign-in page says enough.
			if (!(e instanceof ApiError && e.status === 401)) toasts.push(t('updates.inApp.updateFailed'), 'fail', { body: plainly(e) });
			return;
		}
		// This page is older than the server: that update is done already.
		if (same(v.running, latest)) return arrive(v.running, false);
		if (v.installing) return follow(v, true);
		const version = v.ready || latest;
		if (!version || !canInstall(v)) return void (await openTab());
		flow.view = v;
		const said = [
			t('updates.flow.ask', { version: plainVersion(version) }),
			v.skipped ? t(v.skipped === 'failed' ? 'updates.flow.askFailed' : 'updates.flow.askLeft', { version: plainVersion(version) }) : '',
			v.ready && v.one_way ? t('updates.inApp.oneWay') : ''
		];
		// First to the tab: unsaved changes ask their own question on the way, and then a yes here always starts it.
		await openTab();
		if (!onTab()) return;
		if (!(await ask(said.filter(Boolean).join('\n\n'), { yes: t('health.sx.update'), danger: v.skipped === 'failed' }))) return;
		await press(v.running, version, !!v.ready && !!v.one_way);
	} finally {
		asking = false;
	}
}

/** The way out when this page can't read the update any more: a reload brings up the sign-in of whatever is in front. Not while nothing answers at all, or only to say the server is away: this page then comes back by itself. */
export async function wayOut(): Promise<void> {
	const said = await fetch(path('/healthz'), { cache: 'no-store', redirect: 'manual' }).then((r) => r.status, () => -1);
	if (said >= 0 && ![502, 503, 504].includes(said)) location.reload();
	else look();
}

/** Try again on the screen: the person said yes already. */
export async function retry(): Promise<void> {
	const r = flow.run;
	if (r?.end && !r.back) await press(r.from, r.to);
}

// What went wrong in one line; the page of a proxy says nothing about HolyArrs.
export function plainly(e: unknown): string {
	const said = e instanceof ApiError ? message(e) : '';
	return !said || said.startsWith('<') ? t('core.api.notAnswering') : said;
}

async function press(from: string, version: string, agreed = false): Promise<void> {
	begin(from, version, false);
	const r = flow.run;
	if (!r) return;
	r.sending = true;
	try {
		const v = await api.post<InstallView>('/app/update/install', agreed ? { one_way: true } : undefined);
		if (isView(v)) take(v);
		else finish(r, t('core.api.notAnswering'));
	} catch (e) {
		// It became ready, and known to be one way, while the question was open.
		if (e instanceof ApiError && e.body.one_way === true) void oneWay(r);
		else if (e instanceof ApiError && e.status) finish(r, plainly(e));
		// No answer at all may still mean it started: the next look tells.
		else r.lost = true;
	} finally {
		r.sending = false;
	}
}

/** Follows an update or going back that runs already. `mine`: this person pressed something for it; another one never comes over what they are doing. */
export function follow(v: InstallView, mine = false): void {
	if (flow.run && !flow.run.end) return;
	const back = !!v.progress.back;
	flow.view = v;
	begin(v.running, (back ? v.previous : v.progress.version) ?? '', back);
	if (flow.run) flow.run.hidden = !mine && inTheMiddle();
	take(v);
}

/** The server tells every open page right before it restarts. */
export function told(x: unknown): void {
	const e = (x && typeof x === 'object' ? x : {}) as { from?: string; to?: string; back?: boolean };
	if (typeof e.from !== 'string') return;
	const r = flow.run;
	if (r && !r.end) {
		show(r);
		return;
	}
	// An update that ended badly is over; this is the next one.
	flow.run = null;
	// Somebody types or watches something here: the page stays theirs, and loads the new version in a free moment.
	if (inTheMiddle()) return;
	begin(e.from, e.to ?? '', !!e.back, !session.can('settings'));
	if (flow.run) go(flow.run, 'restarting');
}

function begin(from: string, to: string, back: boolean, guest = false): void {
	const step: StepId = back || guest ? 'restarting' : 'downloading';
	flow.run = { from, to, back, step, seen: [], what: '', got: 0, size: 0, away: '', awayAt: 0, hidden: false, why: '', end: '', guest, sending: false, lost: false, note: flow.view?.launch.rollback_at, failed: flow.view?.progress.at, at: Date.now() };
	document.addEventListener('visibilitychange', look);
	next(EVERY);
}

function next(ms: number): void {
	clearTimeout(timer);
	timer = setTimeout(tick, ms);
}

// Timers barely run in a hidden tab or on a locked phone, so coming back looks at once.
function look(): void {
	if (document.visibilityState === 'visible' && flow.run && !flow.run.end) next(0);
}

// A closed screen comes back for the restart, but not over what somebody is doing.
function show(r: Run): void {
	if (r.hidden && !inTheMiddle()) r.hidden = false;
}

export async function read(): Promise<InstallView> {
	const v = await api.alone<InstallView>(INSTALL, AbortSignal.timeout(6000));
	if (!isView(v)) throw new TypeError('not an answer of HolyArrs');
	return v;
}

async function tick(): Promise<void> {
	const r = flow.run;
	if (!r || r.end) return document.removeEventListener('visibilitychange', look);
	if (r.sending) return next(EVERY);
	if (r.guest) await guestLook(r);
	else
		try {
			take(await read());
		} catch (e) {
			// Signed out meanwhile: the sign-in page takes over.
			if (e instanceof ApiError && e.status === 401) flow.run = null;
			else goneOr(r, await health(), true);
		}
	if (flow.run === r) next(EVERY);
}

async function plain(p: string): Promise<[number, string]> {
	const res = await fetch(path(p), { cache: 'no-store', signal: AbortSignal.timeout(6000) });
	return [res.status, await res.text()];
}

async function health(): Promise<Away> {
	try {
		const [status, body] = await plain('/healthz');
		return awayFrom(status, body);
	} catch {
		return 'gone';
	}
}

// `unread`: the steps could not be read. With the server itself fine, something in between (a proxy whose sign-in ended) keeps them away: the clock runs, the step stays.
function goneOr(r: Run, away: Away, unread = false): void {
	r.away = away;
	if (!away && !unread) return void (r.awayAt = 0);
	r.awayAt ||= Date.now();
	if (!away) return;
	// One missed answer (a phone that wakes up, a network change) is no restart yet.
	if (r.hidden && r.step !== 'restarting' && Date.now() - r.awayAt < BLIP_MS) return;
	if (r.lost) return;
	show(r);
	go(r, stepOf('', away));
	// It can't open the data: every address then says why, in a line of plain text. A page instead has the way out on it, so that is opened.
	if (away === 'failed') void plain('/api/v1/version').then(([status, why]) => { if (status !== 503 || r.hidden) return; if (why.trimStart().startsWith('<')) location.reload(); else r.why = serverWords(why.trim()); }, () => {});
	else r.why = '';
}

function go(r: Run, step: StepId | ''): void {
	if (!step) return;
	r.step = step;
	if (!r.seen.includes(step)) r.seen.push(step);
	if (step === 'restarting') show(r);
}

function take(v: InstallView): void {
	flow.view = v;
	const r = flow.run;
	if (!r || r.end) return;
	const said = verdict(r, v);
	switch (said.is) {
		case 'done':
			return arrive(v.running, r.back);
		case 'failed':
			return finish(r, said.why ? t(r.back ? 'updates.inApp.goBackStopped' : 'updates.inApp.failed', { message: serverWords(said.why) }) : t('updates.flow.cut'));
		case 'rolled-back':
			return finish(r, /did not start/.test(said.why) ? t('updates.flow.askFailed', { version: plainVersion(r.to) }) : t('updates.inApp.rolledBack', { text: said.why }));
		case 'cut':
			return finish(r, r.lost ? t('core.api.notAnswering') : t('updates.flow.cut'));
		case 'one-way':
			void oneWay(r);
			return;
		case 'on':
			r.away = r.why = '';
			r.awayAt = 0;
			r.lost = false;
			// Kept once the wait is over: the step stays on the list with its name.
			if (v.progress.phase === 'waiting') r.what = v.progress.message ?? '';
			r.got = v.progress.got ?? 0;
			r.size = v.progress.size ?? 0;
			r.to = (r.back ? v.previous : v.progress.version) ?? r.to;
			go(r, stepOf(v.progress.phase, ''));
	}
}

function finish(r: Run, why: string): void {
	r.end = why;
	r.away = '';
	show(r);
	// Closed, and busy with something else: a notice says it, and opens the screen on a press.
	if (r.hidden) toasts.push(t(r.back ? 'updates.inApp.goBackFailed' : 'updates.inApp.updateFailed'), 'fail', { body: r.end, action: { label: t('frame.feeds.open'), run: () => (r.hidden = false) } });
}

// Only known once the version is there, so it is asked then.
async function oneWay(r: Run): Promise<void> {
	flow.run = null;
	// Never a question under somebody's hands: the notice leads to it.
	if (r.hidden && inTheMiddle()) return void toasts.push(t('health.sx.updateReady'), 'info', { action: { label: t('health.sx.update'), run: () => void startUpdate(r.to) } });
	if (await ask(t('updates.inApp.oneWay'), { yes: t('health.sx.update'), danger: true })) await press(r.from, r.to, true);
}

// Somebody without the Settings right sees that HolyArrs is away, and gets the new pages once it is back.
async function guestLook(r: Run): Promise<void> {
	if (await updated.check().catch(() => false)) return location.reload();
	const away = await health();
	const was = r.awayAt;
	goneOr(r, away);
	if (away) return;
	// Back on the same version, or it never left.
	if (was || Date.now() - r.at > 30_000) flow.run = null;
}

function arrive(version: string, back: boolean): void {
	const closed = !!flow.run?.hidden;
	leaveWord({ version: plainVersion(version), back });
	flow.run = null;
	// Closed, and busy with something else: the layout reloads in a free moment.
	if (closed && inTheMiddle()) void updated.check().catch(() => false);
	else location.reload();
}

const onTab = () => appPath(page.url.pathname) === '/health' && page.url.searchParams.get('tab') === 'updates';

async function openTab(): Promise<void> {
	if (!onTab()) await goto(path(TAB));
}
