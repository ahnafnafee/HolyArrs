import { describe, expect, it } from 'vitest';
import { connectionLabel, funnelProblem, publicAIAddress, remoteStateLabel, signOutNotice } from './view.ts';

describe('remote access wording', () => {
	it('names every Tailscale state in plain words', () => {
		expect(remoteStateLabel('not_connected')).toBe('Not connected yet');
		expect(remoteStateLabel('waiting_for_sign_in')).toBe('Waiting for sign-in');
		expect(remoteStateLabel('waiting_for_admin_approval')).toBe('Waiting for your tailnet admin to approve this device');
		expect(remoteStateLabel('connected')).toBe('Connected');
		expect(remoteStateLabel('login_expiring')).toBe('Connected · login expires within 14 days');
		expect(remoteStateLabel('login_expired')).toBe('Login expired. Sign in again.');
		expect(remoteStateLabel('device_deleted')).toBe('Removed in Tailscale. Sign in again.');
		expect(remoteStateLabel('something_new')).toBe('Not connected yet');
	});
	it('reads a stopped plugin as disconnected or starting', () => {
		expect(remoteStateLabel('connected', { running: false, enabled: false })).toBe('Disconnected (still signed in)');
		expect(remoteStateLabel('connected', { running: false, enabled: true })).toBe('Starting…');
		expect(remoteStateLabel('connected', { running: true, enabled: true })).toBe('Connected');
		expect(remoteStateLabel('connected', { running: false, enabled: false, disabled_reason: 'signed out by the owner' })).toBe('Not connected yet');
	});
	it('says direct or relayed', () => {
		expect(connectionLabel('direct')).toBe('Direct');
		expect(connectionLabel('relayed')).toBe('Relayed');
		expect(connectionLabel(undefined)).toBe('');
	});
	it('tells the owner to remove the device when Tailscale could not', () => {
		expect(signOutNotice({ removed_remotely: false })).toBe("Signed out here. Remove the device in Tailscale's admin page too.");
		expect(signOutNotice({ removed_remotely: true })).toBe('');
		expect(signOutNotice(undefined)).toBe('');
	});
});

describe('Tailscale Funnel (#1604)', () => {
	it('gives the public AI address only for a ts.net name', () => {
		expect(publicAIAddress({ tsnet_name: 'holyarrs.tail1234.ts.net' })).toBe('https://holyarrs.tail1234.ts.net/mcp');
		for (const n of ['', 'holyarrs', 'evil.example.com', 'x.ts.net/../y', 'a b.ts.net', 'javascript:x.ts.net']) expect(publicAIAddress({ tsnet_name: n })).toBe('');
		expect(publicAIAddress(null)).toBe('');
	});
	it('says why Tailscale refused, and nothing when on or off', () => {
		expect(funnelProblem({ funnel: 'not_allowed' })).toContain('"funnel"');
		expect(funnelProblem({ funnel: 'https_off' })).toContain('HTTPS');
		expect(funnelProblem({ funnel: 'failed', funnel_error: 'control said no' })).toContain('control said no');
		expect(funnelProblem({ funnel: 'on' })).toBe('');
		expect(funnelProblem({ funnel: 'off' })).toBe('');
		expect(funnelProblem({})).toBe('');
	});
});
