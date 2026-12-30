export type TopbarState = 'bar' | 'away' | 'page' | 'none';

export type TopbarStateInput = {
	shellVisible: boolean;
	topHidden: boolean;
	pageTopbarActive: boolean;
	barHidden: boolean;
};

/** Derives the shell's topbar mode so CSS can match on data-topbar instead of scanning the DOM with :has(). */
export function resolveTopbarState({ shellVisible, topHidden, pageTopbarActive, barHidden }: TopbarStateInput): TopbarState {
	if (!shellVisible) return 'none';
	if (topHidden) return pageTopbarActive ? 'page' : 'none';
	if (barHidden) return 'away';
	return 'bar';
}
