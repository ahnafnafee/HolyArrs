// The app's own frame (sidebar, top bar and a demo Home), drawn small inside a Themes card or the theme editor. It lives with the
// pages, so the page layout registers it here at start and the theme parts draw whatever is registered.
import type { Component, Snippet } from 'svelte';

export type MiniShellProps = { id: number; k: string; small: boolean; topbar: Snippet };
export const miniShell = $state<{ part: Component<MiniShellProps> | null }>({ part: null });
