import type { Perm } from '../core/session.svelte.ts';

/** The switches that approve one kind of request without waiting: movies (and music), and shows. */
const KINDS: readonly Perm[] = ['auto_approve', 'auto_approve_shows'];

/**
 * Ticks or unticks one permission and keeps the ones that need each other together:
 * 4K requests approved without waiting needs Request 4K and movie or show requests
 * approved without waiting. Ticking it ticks Request 4K, and both kinds when neither
 * is ticked; unticking Request 4K or the last kind unticks it.
 */
export function tickPerm(list: readonly Perm[], p: Perm, on: boolean): Perm[] {
	let next = on ? [...new Set([...list, p])] : list.filter((x) => x !== p);
	if (!on && (p === 'ask_four_k' || (KINDS.includes(p) && !KINDS.some((k) => next.includes(k))))) next = next.filter((x) => x !== 'auto_approve_four_k');
	if (on && p === 'auto_approve_four_k') next = [...new Set([...next, ...permNeeds(next, p)])];
	return next;
}

/** The permissions p needs that the list lacks: 4K requests approved without waiting needs Request 4K and one of the two kind switches. Empty when p stands on its own. */
export function permNeeds(list: readonly Perm[], p: Perm): Perm[] {
	if (p !== 'auto_approve_four_k') return [];
	const needs: Perm[] = list.includes('ask_four_k') ? [] : ['ask_four_k'];
	return KINDS.some((k) => list.includes(k)) ? needs : [...needs, ...KINDS];
}
