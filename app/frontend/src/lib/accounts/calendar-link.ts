import { to } from '#lib/core/paths.ts';

/** The address a calendar app subscribes to: the feed with the person's key, and follows=mine for only what they follow. */
export function feedAddress(origin: string, path: string, key: string, mine: boolean): string {
	return `${origin}${to(path)}?key=${encodeURIComponent(key)}${mine ? '&follows=mine' : ''}`;
}
