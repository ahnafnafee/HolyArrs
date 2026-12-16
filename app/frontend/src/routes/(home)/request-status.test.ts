import { describe, expect, it } from 'vitest';
import { requestStatus } from './request-status.ts';

type A = Parameters<typeof requestStatus>[0];
const ask = (o: Partial<A>): A => ({ state: 'approved', title_id: 5, ...o }) as A;

describe('requestStatus', () => {
	it('waiting for approval is yellow', () => {
		expect(requestStatus(ask({ state: 'asked', title_id: undefined }))).toEqual({ tone: 'yellow', reason: 'Waiting for approval' });
	});
	it('turned down is red', () => {
		expect(requestStatus(ask({ state: 'turned_down' }))).toEqual({ tone: 'red', reason: 'Turned down' });
	});
	it('downloading and importing are green', () => {
		expect(requestStatus(ask({ step: { kind: 'downloading' } })).tone).toBe('green');
		expect(requestStatus(ask({ step: { kind: 'importing' } })).tone).toBe('green');
	});
	it('looking for a release and not out yet are yellow', () => {
		expect(requestStatus(ask({ step: { kind: 'searching' } }))).toEqual({ tone: 'yellow', reason: 'Looking for a release' });
		expect(requestStatus(ask({ step: { kind: 'waiting' } })).reason).toBe('Looking for a release');
		expect(requestStatus(ask({ step: { kind: 'not_out' } }))).toEqual({ tone: 'yellow', reason: 'Not out yet' });
	});
	it('a problem, a title that could not be added, or an admin decision is red', () => {
		expect(requestStatus(ask({ problem: 'It was deleted from the Library after it was approved.' })).tone).toBe('red');
		expect(requestStatus(ask({ title_id: undefined })).tone).toBe('red');
		expect(requestStatus(ask({ step: { kind: 'waiting_on_admin' } })).tone).toBe('red');
	});
	it('a download that failed is red, and not out yet names its date', () => {
		expect(requestStatus(ask({ step: { kind: 'waiting', failed: true } }))).toEqual({ tone: 'red', reason: 'Download failed, trying again' });
		const out = requestStatus(ask({ step: { kind: 'not_out', out_at: '2027-03-05T00:00:00Z' } }));
		expect(out.tone).toBe('yellow');
		expect(out.reason).toMatch(/^Not out until .*2027/);
	});
	it('a title still being added is not a failure', () => {
		expect(requestStatus(ask({ title_id: undefined, adding: true }))).toEqual({ tone: 'yellow', reason: 'Adding it now' });
	});
});
