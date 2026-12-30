// What the server says about an update, and what the update screen makes of it. No page parts here, so it is tested by itself.
import { plainVersion } from './update-notice.ts';

export type Mode = 'off' | 'ask' | 'auto';
export type Progress = { phase: string; version?: string; message?: string; /** About going back, not an update. */ back?: boolean; got?: number; size?: number; at?: string };
export type InstallView = {
	available: boolean;
	mode: Mode;
	mode_locked: boolean;
	check_on: boolean;
	/** HOLYARRS_OFFLINE is on: the check cannot be turned on. */
	offline?: boolean;
	source: 'image' | 'update';
	previous?: string;
	launch: { rollback?: string; rollback_at?: string; exec_error?: string; chosen?: boolean; left?: string; to?: string };
	progress: Progress;
	ready?: string;
	one_way?: boolean;
	/** This install went back from the newest version: a person did ('chosen'), or it didn't start ('failed'). */
	skipped?: 'chosen' | 'failed';
	/** An update or going back runs now, not only a download. */
	installing?: boolean;
	running: string;
};

/** What the Update row shows: its button (can), and the line under the version. */
export type Ready = { can: boolean; down: boolean; busy: boolean; says: string; install: () => void };

export const same = (a: string | undefined, b: string | undefined) => !!a && !!b && plainVersion(a) === plainVersion(b);

/** Whether Update can install here: not in a build without the updater, and not with HOLYARRS_UPDATES=off. */
export function canInstall(v: InstallView): boolean {
	return v.available && v.check_on && !(v.mode_locked && v.mode === 'off');
}

// Phases only a running switch has.
const MOVING = ['starting', 'waiting', 'copying', 'restarting'];

/** A proxy may answer with a page of its own, also with status 200. */
export const isView = (v: unknown): v is InstallView => !!v && typeof (v as InstallView).running === 'string' && !!(v as InstallView).progress && !!(v as InstallView).launch;

export type Verdict = { is: 'on' | 'done' | 'one-way' | 'cut' } | { is: 'failed'; why: string } | { is: 'rolled-back'; why: string };

/** What an answer means for an update the page follows. `note` and `failed` are when the last going back and the last failure were as it began: only newer ones are about this update. */
export function verdict(run: { from: string; to: string; note?: string; failed?: string }, v: InstallView): Verdict {
	if (!same(v.running, run.from)) return { is: 'done' };
	if (v.progress.phase === 'failed' && !(run.failed && run.failed === v.progress.at)) return { is: 'failed', why: v.progress.message ?? '' };
	if (v.installing || MOVING.includes(v.progress.phase)) return { is: 'on' };
	if (v.launch.rollback && v.launch.rollback_at !== run.note && same(v.launch.left, run.to)) return { is: 'rolled-back', why: v.launch.rollback };
	if (v.ready && v.one_way) return { is: 'one-way' };
	return { is: 'cut' };
}

/** What /healthz says while the server is away: '' when it answers as usual. */
export type Away = '' | 'gone' | 'starting' | 'updating' | 'failed';
export function awayFrom(status: number, body: string): Away {
	// The app's own two answers; anything else that is no state of ours comes from something in front of it.
	if ((status === 200 && body.trim() === 'ok') || (status === 503 && body.startsWith('database not answering'))) return '';
	try {
		const state = (JSON.parse(body) as { state?: string }).state;
		if (state === 'starting' || state === 'updating' || state === 'failed') return state;
	} catch {
		// A page of a proxy.
	}
	return 'gone';
}

export type StepId = 'downloading' | 'checking' | 'waiting' | 'copying' | 'restarting' | 'data';
export type Step = { id: StepId; is: 'done' | 'now' | 'todo' };

/** The step an answer is about ('' when it says nothing new). */
export function stepOf(phase: string, away: Away): StepId | '' {
	if (away) return away === 'updating' ? 'data' : 'restarting';
	if (phase === 'starting') return 'restarting';
	return phase === 'downloading' || phase === 'checking' || phase === 'waiting' || phase === 'copying' || phase === 'restarting' ? phase : '';
}

const ORDER: StepId[] = ['downloading', 'checking', 'waiting', 'copying', 'restarting', 'data'];

/** The list on the screen: the steps every update has, plus waiting, copying and getting the data ready once they came up. */
export function stepList(now: StepId, seen: readonly StepId[], back: boolean): Step[] {
	const always: StepId[] = back ? ['restarting'] : ['downloading', 'checking', 'restarting'];
	const at = ORDER.indexOf(now);
	return ORDER.filter((id) => always.includes(id) || seen.includes(id)).map((id) => ({ id, is: ORDER.indexOf(id) < at ? 'done' : id === now ? 'now' : 'todo' }));
}
