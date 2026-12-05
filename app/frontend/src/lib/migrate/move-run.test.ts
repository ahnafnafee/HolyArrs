import { describe, expect, it, vi } from 'vitest';
import { createMoveRun } from './move-run.svelte.ts';

function ctxOf(over: Record<string, unknown> = {}) {
	const ctx: any = {
		moves: [],
		picked: [1],
		step: 'choose',
		dry: { lines: [] },
		stale: true,
		planning: false,
		trying: false,
		checking: false,
		starting: false,
		destroyed: false,
		problems: 0,
		confirmMove: false,
		beforeOpen: false,
		actionError: '',
		runTry: vi.fn(async () => {
			ctx.stale = false;
		}),
		...over
	};
	return ctx;
}

describe('moveNow on a stale plan', () => {
	it('waits for a replan that is running, then carries on with the same click', async () => {
		// A run started while the replan is still going is cancelled by it (the real runTry does this).
		const ctx = ctxOf({ planning: true, runTry: vi.fn(async () => { if (!ctx.planning) ctx.stale = false; }) });
		setTimeout(() => (ctx.planning = false), 150);
		await createMoveRun(ctx).moveNow();
		expect(ctx.confirmMove).toBe(true);
		expect(ctx.actionError).toBe('');
		expect(ctx.checking).toBe(false);
	});

	it('says why when the plan is still old after the retries', async () => {
		const ctx = ctxOf({ runTry: vi.fn(async () => {}) });
		await createMoveRun(ctx).moveNow();
		expect(ctx.runTry).toHaveBeenCalledTimes(3);
		expect(ctx.confirmMove).toBe(false);
		expect(ctx.actionError).toContain('still being planned');
	});

	it('does not open the confirm when the test run failed (its own error stays)', async () => {
		const ctx = ctxOf({ runTry: vi.fn(async () => { ctx.tryFailed = true; ctx.actionError = 'boom'; }) });
		await createMoveRun(ctx).moveNow();
		expect(ctx.actionError).toBe('boom');
		expect(ctx.confirmMove).toBe(false);
	});
	it('stays quiet when the new plan marked a folder or failed (that shows its own message)', async () => {
		for (const over of [{ ruleErrors: 1 }, { planError: 'bad', runTry: vi.fn(async () => {}) }]) {
			const ctx = ctxOf({ planning: true, ...over });
			setTimeout(() => (ctx.planning = false), 100);
			await createMoveRun(ctx).moveNow();
			expect(ctx.confirmMove).toBe(false);
			expect(ctx.actionError).toBe('');
		}
	});
});
