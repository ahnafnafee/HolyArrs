// The user's own title for a movie or show: what an edit sends.
import type { TitleView } from '#lib/core/types.ts';

/** The custom_name to send: "" (the source's name) when empty or the same as the source's name. */
export function ownName(value: string, title: Pick<TitleView, 'name' | 'provider_name'>): string {
	const v = value.trim();
	return v === (title.provider_name || '') ? '' : v;
}
