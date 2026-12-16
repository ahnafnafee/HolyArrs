import { describe, expect, it } from 'vitest';
import { pickedToSend, readChecks, type ReadLibrary } from './read-libraries.ts';

const libs = (on: string[]): ReadLibrary[] =>
	([['1', 'movie'], ['2', 'show'], ['3', 'music']] as const).map(([key, kind]) => ({ key, title: key, kind, on: on.includes(key) }));

describe('libraries to read', () => {
	it('starts with all on when none is picked', () => {
		expect(readChecks(libs([]))).toEqual({ '1': true, '2': true, '3': false });
		expect(readChecks(libs(['2']))).toEqual({ '1': false, '2': true, '3': false });
	});
	it('saves no list when all are on, and keeps music picks', () => {
		expect(pickedToSend(libs([]), { '1': true, '2': true, '3': false })).toEqual([]);
		expect(pickedToSend(libs([]), { '1': true, '2': true, '3': true })).toEqual(['3']);
		expect(pickedToSend(libs([]), { '1': false, '2': true, '3': true })).toEqual(['2', '3']);
	});
});
