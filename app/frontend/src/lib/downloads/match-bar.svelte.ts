// The Downloads toolbar's "needs a match" button reads this: ConfirmMatch (which owns the sheet) fills it in.
export const matchBar = $state<{ count: number; words: string; open: (() => void) | null }>({ count: 0, words: '', open: null });
