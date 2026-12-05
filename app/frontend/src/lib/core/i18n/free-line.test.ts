// The folder row puts the free size where {unit} sits in each language's line (#1298), so every language needs exactly one.
import { describe, expect, it } from 'vitest';

const files = import.meta.glob<Record<string, string>>('./messages/*/*.json', { eager: true, import: 'default' });

describe('free-space line', () => {
	const lines = Object.entries(files)
		.map(([path, words]) => [path.split('/').at(-2)!, words['settings.libraryFolders.free']] as const)
		.filter(([, line]) => line !== undefined);

	it('exists in all 44 languages', () => {
		expect(new Set(lines.map(([lang]) => lang)).size).toBe(44);
	});

	it.each(lines)('%s has the size placeholder once', (_lang, line) => {
		expect(line.split('{unit}')).toHaveLength(2);
	});
});
