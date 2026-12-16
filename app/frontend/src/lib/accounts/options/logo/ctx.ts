// What every part of the Logo decoration block receives from ThemeEditor.
import type { LogoSpec } from '../../theme-custom.svelte.ts';
export type LogoCtx = {
	lg: LogoSpec | undefined;
	own: boolean;
	choice: string;
	choices: { value: string; label: string }[];
	setChoice: (v: string) => void;
	upload: () => void;
	reset: () => void;
	drop: (e: DragEvent) => void;
	drag: (e: PointerEvent) => void;
	key: (e: KeyboardEvent) => void;
	patch: (p: Partial<LogoSpec>) => void;
	url: string | undefined;
	vars: string;
	mode: string;
	mark: string;
	title: string;
};
export const clamp = (v: number, a: number, b: number) => Math.max(a, Math.min(b, v));
export const CORNER = { x: 62, y: -30 };
