<!-- Shows settings pages inside another page: their titles become group headings. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { embedPages } from '#lib/ui/embedded.ts';

	let { children }: { children: Snippet } = $props();
	embedPages();
</script>

{@render children()}
