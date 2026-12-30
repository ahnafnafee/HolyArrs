// A page left open over an update is older than the server. It reloads by itself, but never while someone is in the middle of something.

const AGAIN = 'holyarrs-new-build';
const TOLD = 'holyarrs-updated';
// A browser or proxy that keeps handing out the old page must not make it reload over and over.
export const NOT_AGAIN_MS = 10 * 60_000;

function store(): Storage | undefined {
	try {
		return sessionStorage;
	} catch {
		return undefined;
	}
}

type Field = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;
const typed = new Set<Field>();

/** Remembers the fields somebody filled in or ticked: some forms have their own Save button and no bar that says there are unsaved changes. What a form sent is no longer unsaved, a switch or list outside a form saves by itself, and search fields hold nothing to lose. Returns the stop function. */
export function noteTyping(): () => void {
	const note = (e: Event) => {
		const f = e.target as Field | null;
		if (f && /^(INPUT|TEXTAREA|SELECT)$/.test(f.tagName) && !/^(search|button|submit)$/.test(f.type) && f.getAttribute('role') !== 'combobox' && (f.form || !/^(checkbox|radio|select)/.test(f.type))) typed.add(f);
	};
	const sent = (e: Event) => {
		for (const f of typed) if (f.form === e.target) typed.delete(f);
	};
	document.addEventListener('input', note, true);
	document.addEventListener('submit', sent, true);
	return () => {
		document.removeEventListener('input', note, true);
		document.removeEventListener('submit', sent, true);
		typed.clear();
	};
}

/** Typing, filled in fields, a dialog (the theme editor is one of its own; the update screen itself doesn't count), unsaved changes (a page may say so with data-unsaved), a page of a plugin or something playing (a trailer in a frame says so itself). */
export function inTheMiddle(doc: Document = document): boolean {
	const at = doc.activeElement as (HTMLElement & { value?: string }) | null;
	if (at?.isContentEditable || at?.tagName === 'IFRAME' || (/^(INPUT|TEXTAREA)$/.test(at?.tagName ?? '') && !!at?.value)) return true;
	for (const f of typed) if (!f.isConnected) typed.delete(f);
	if ([...typed].some((f) => f.value)) return true;
	if (doc.fullscreenElement || doc.querySelector('dialog[open]:not(.upd), [role="dialog"][aria-modal="true"], [data-testid="savebar"], [data-unsaved], [data-heard]')) return true;
	return [...doc.querySelectorAll<HTMLMediaElement>('video, audio')].some((m) => !m.paused && !m.muted);
}

/** Reloads for a new build, at most once in a while. */
export function reloadForNewBuild(now = Date.now(), reload = () => location.reload()): boolean {
	const s = store();
	const last = Number(s?.getItem(AGAIN)) || 0;
	if (!s || now - last < NOT_AGAIN_MS) return false;
	s.setItem(AGAIN, String(now));
	reload();
	return true;
}

/** Waits for a free moment, then reloads. Returns the stop function. */
export function reloadWhenFree(skip: () => boolean): () => void {
	const go = () => {
		if (!skip() && !inTheMiddle()) reloadForNewBuild();
	};
	const first = setTimeout(go, 1000);
	const timer = setInterval(go, 15_000);
	return () => {
		clearTimeout(first);
		clearInterval(timer);
	};
}

export type Told = { version: string; back: boolean };
// A page from before 1.4.16 doesn't read the note, so an old one may still lie there.
const NOTE_MS = 2 * 60_000;

/** Leaves word for the page after the reload. */
export function leaveWord(t: Told, now = Date.now()): void {
	try {
		store()?.setItem(TOLD, JSON.stringify({ ...t, at: now }));
	} catch {
		// Full or blocked: the new page opens without the note.
	}
}

export function takeWord(now = Date.now()): Told | null {
	const s = store();
	const raw = s?.getItem(TOLD);
	if (!raw) return null;
	s?.removeItem(TOLD);
	try {
		const t = JSON.parse(raw) as Told & { at?: number };
		return typeof t.version === 'string' && t.version && now - (t.at ?? 0) < NOTE_MS ? { version: t.version, back: !!t.back } : null;
	} catch {
		return null;
	}
}
