// Reduce motion: follow the device (default) or always keep the app still. Saved in this browser, like the theme.
// The first paint reads the same key in app.html and sets <html data-motion="reduce">; tokens.css then calms everything the way the device setting does.

export type MotionChoice = 'system' | 'reduce';

const KEY = 'holyarrs-motion';

export const motionPref = $state<{ value: MotionChoice }>({ value: typeof document === 'undefined' ? 'system' : current() });

export function setMotionPref(m: MotionChoice) {
	motionPref.value = m;
	if (typeof document !== 'undefined') {
		if (m === 'reduce') document.documentElement.dataset.motion = 'reduce';
		else delete document.documentElement.dataset.motion;
	}
	try {
		if (m === 'reduce') localStorage.setItem(KEY, 'reduce');
		else localStorage.removeItem(KEY);
	} catch {
		// Private windows may refuse storage; the choice then lasts this visit.
	}
}

function current(): MotionChoice {
	return document.documentElement?.dataset?.motion === 'reduce' ? 'reduce' : 'system';
}
