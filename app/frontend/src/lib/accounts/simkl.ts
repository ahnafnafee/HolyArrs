// My account's Simkl card.

/** One person's Simkl sign-in as GET /api/v1/my/simkl answers it. */
export interface MySimkl {
	allowed: boolean;
	client_id: boolean;
	signed_in: boolean;
	waiting: boolean;
	problem?: string;
	on: boolean;
}

/** The code to type at Simkl. */
export interface SimklDevice {
	user_code: string;
	verification_url: string;
	interval: number;
}

/** The card shows only to people allowed to use Simkl, once the owner added a Simkl app. */
export function showSimklCard(s: MySimkl | null): boolean {
	return !!s && s.allowed && s.client_id;
}

/** Where to type the code: Simkl's own address when it sends one, else simkl.com/pin. */
export function activateURL(url: string): string {
	return /^https:\/\/([a-z0-9-]+\.)*simkl\.com(\/|$)/i.test(url) ? url : 'https://simkl.com/pin';
}

/** The address as people read it, without https://. */
export function activateLabel(url: string): string {
	return activateURL(url).replace(/^https:\/\//, '');
}
