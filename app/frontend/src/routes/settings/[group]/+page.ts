import { error } from '@sveltejs/kit';
import { groupAt } from '#lib/core/settings.ts';

// A section's own page: only the eight section names are addresses here.
export function load({ params }: { params: { group: string } }) {
	const group = groupAt(`/settings/${params.group}`);
	if (!group) error(404, 'Not found');
	return { id: group.id };
}
