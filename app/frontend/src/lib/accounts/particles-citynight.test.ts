import { describe, expect, it } from 'vitest';
import { rainLevel } from './particles-citynight.ts';

describe('Cyberpunk rain', () => {
	it('names the amount in words', () => {
		expect([0.2, 0.5, 1, 1.5, 2].map(rainLevel)).toEqual(['drizzle', 'light', 'steady', 'heavy', 'downpour']);
	});

});

describe('Christmas snow levels', async () => {
	const { snowLevel, SNOW_LEVEL_AMOUNT } = await import('./snow.ts');
	it('maps the amount to three named levels, Regular being the site default', () => {
		expect([0, 20, 50, 60, 80, 100].map(snowLevel)).toEqual(['barely', 'barely', 'regular', 'regular', 'storm', 'storm']);
		expect(SNOW_LEVEL_AMOUNT.regular).toBe(50);
	});
});
