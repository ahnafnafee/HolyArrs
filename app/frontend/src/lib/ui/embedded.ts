// A settings page shown inside another page: its title becomes a group heading there, and it leaves the browser tab title alone.
import { getContext, setContext } from 'svelte';

const KEY = Symbol('embedded-page');

export function embedPages(): void {
	setContext(KEY, true);
}

export function embedded(): boolean {
	return getContext<boolean>(KEY) === true;
}
