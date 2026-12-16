<!-- The app's frame with a demo Home, for the small theme previews (lib/accounts/ThemeMini.svelte). Registered in the page layout. -->
<script lang="ts">
	import type { MiniShellProps } from '#lib/ui/mini-shell.svelte.ts';
	import AppShell from './AppShell.svelte';
	import Sidebar from './Sidebar.svelte';
	import { buildNav } from './nav.ts';
	import DemoHome from '../(home)/DemoHome.svelte';

	let { id, k, small, topbar }: MiniShellProps = $props();
	const sections = buildNav({ allowed: () => true, off: () => false, kinds: ['movie', 'show', 'artist'], waitingAsks: 3, decisions: 0, unread: 0 });
</script>

<AppShell collapsed={false} {topbar}>
	{#snippet sidebar()}
		<Sidebar id="mini-side-{id}" {sections} collapsed={false} currentHref="/" link={(h) => h} brandHref="/" markSrc="/brand/mark-color.svg" ontoggle={() => {}} />
	{/snippet}
	<main class="page"><DemoHome {k} {small} /></main>
</AppShell>

<style>
	.page { padding: var(--s-6) var(--gutter) var(--s-16); }
</style>
