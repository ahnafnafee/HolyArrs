import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';

// Logs moved out of Settings into the Status page's Logs tab; old links and bookmarks still land there, keeping a ?q= search.
export function load({ url }: { url: URL }) {
	const q = url.searchParams.get('q');
	redirect(307, resolve('/health') + '?tab=logs' + (q ? `&q=${encodeURIComponent(q)}` : ''));
}
