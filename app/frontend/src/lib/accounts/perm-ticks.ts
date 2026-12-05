import type { Perm } from '../core/session.svelte.ts';

/**
 * Ticks or unticks one permission and keeps the ones that need each other together:
 * 4K requests approved without waiting needs both Request 4K and Requests approved
 * without waiting, so ticking it ticks those, and unticking either unticks it.
 */
export function tickPerm(list: readonly Perm[], p: Perm, on: boolean): Perm[] {
	let next = on ? [...new Set([...list, p])] : list.filter((x) => x !== p);
	if (!on && (p === 'auto_approve' || p === 'ask_four_k')) next = next.filter((x) => x !== 'auto_approve_four_k');
	if (on && p === 'auto_approve_four_k') next = [...new Set([...next, 'auto_approve', 'ask_four_k'] as Perm[])];
	return next;
}
