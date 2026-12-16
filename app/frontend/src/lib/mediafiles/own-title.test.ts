import { describe, expect, it } from 'vitest';
import { ownName } from './own-title.ts';

describe('ownName', () => {
	it('sends the trimmed own title', () => {
		expect(ownName('  Dom z papieru ', { name: 'Money Heist', provider_name: 'Money Heist' })).toBe('Dom z papieru');
	});
	it('goes back to the source name when empty or the same', () => {
		expect(ownName('', { name: 'Dom z papieru', provider_name: 'Money Heist' })).toBe('');
		expect(ownName('Money Heist', { name: 'Dom z papieru', provider_name: 'Money Heist' })).toBe('');
	});
});
