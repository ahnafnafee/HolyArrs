import { describe, expect, it } from 'vitest';
import { backdropPress } from './sheet-backdrop.ts';

const box = {} as EventTarget;
const field = {} as EventTarget;
const run = (down: EventTarget | null, up: EventTarget | null, click: EventTarget | null, cancel = false) => {
	const b = backdropPress(() => box);
	b.down(down);
	if (cancel) b.up(null);
	else b.up(up);
	return b.click(click);
};

describe('sheet backdrop', () => {
	it('closes on a press and release on the backdrop', () => {
		expect(run(box, box, box)).toBe(true);
	});
	it('stays open when text is selected in a field and let go outside', () => {
		expect(run(field, box, box)).toBe(false);
	});
	it('stays open when a press outside is let go inside', () => {
		expect(run(box, field, box)).toBe(false);
	});
	it('stays open when the pointer is cancelled, and for clicks inside', () => {
		expect(run(box, box, box, true)).toBe(false);
		expect(run(field, field, field)).toBe(false);
	});
	it('forgets a press once a click is handled', () => {
		const b = backdropPress(() => box);
		b.down(box);
		b.up(box);
		expect(b.click(box)).toBe(true);
		expect(b.click(box)).toBe(false);
	});
	it('does nothing before the dialog exists', () => {
		const b = backdropPress(() => undefined);
		b.down(null);
		b.up(null);
		expect(b.click(null)).toBe(false);
	});
});
