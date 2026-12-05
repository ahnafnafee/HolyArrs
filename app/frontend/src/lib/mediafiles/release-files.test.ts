import { describe, expect, it } from 'vitest';
import type { ReleaseView } from '#lib/core/types.ts';
import { fileCount } from './release-files.ts';

describe('fileCount', () => {
	it('is the count the Source gave, and 0 when it gave none or nonsense', () => {
		const r = (files?: unknown) => ({ id: 1, name: 'x', files }) as unknown as ReleaseView;
		expect(fileCount(r(14))).toBe(14);
		expect(fileCount(r())).toBe(0);
		expect(fileCount(r(0))).toBe(0);
		expect(fileCount(r(-2))).toBe(0);
		expect(fileCount(r('3'))).toBe(0);
	});
});
