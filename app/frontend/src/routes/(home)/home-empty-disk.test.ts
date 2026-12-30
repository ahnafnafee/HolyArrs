import { describe, expect, it } from 'vitest';
import { libraryEmpty } from './home.ts';

const card = (onDisk: number, missing = 0) => ({ segments: [{ key: 'on_disk' as const, label: '', count: onDisk, share: 0 }, { key: 'missing' as const, label: '', count: missing, share: 0 }] });

describe('libraryEmpty (#2499)', () => {
	it('is empty with no cards (new install)', () => expect(libraryEmpty([])).toBe(true));
	it('is empty when items are only wanted or missing', () => expect(libraryEmpty([card(0, 12), card(0)])).toBe(true));
	it('is not empty once any kind has a file on disk, even with an unrecorded size', () => expect(libraryEmpty([card(0), card(1)])).toBe(false));
	it('ignores counts on other segments', () => expect(libraryEmpty([card(0, 5)])).toBe(true));
});
