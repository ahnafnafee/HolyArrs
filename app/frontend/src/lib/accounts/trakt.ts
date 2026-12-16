// My account's Trakt card.

/** One person's Trakt sign-in as GET /api/v1/my/trakt answers it. */
export interface MyTrakt {
	allowed: boolean;
	client_id: boolean;
	signed_in: boolean;
	username?: string;
	waiting: boolean;
	problem?: string;
	on: boolean;
}

/** The code to type at Trakt. */
export interface TraktDevice {
	user_code: string;
	verification_url: string;
	interval: number;
}

/** The card shows only to people allowed to use Trakt, once the owner added a Trakt app. */
export function showTraktCard(t: MyTrakt | null): boolean {
	return !!t && t.allowed && t.client_id;
}

/** Where to type the code: Trakt's own address when it sends one, else trakt.tv/activate. */
export function activateURL(url: string): string {
	return /^https:\/\/([a-z0-9-]+\.)*trakt\.tv(\/|$)/i.test(url) ? url : 'https://trakt.tv/activate';
}

/** The address as people read it, without https://. */
export function activateLabel(url: string): string {
	return activateURL(url).replace(/^https:\/\//, '');
}
