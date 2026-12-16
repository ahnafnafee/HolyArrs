<script lang="ts">
	// A named group of rows inside a settings box (or side panel). Its label is the one in-box group label; the box's own title (SettingsCard) is the one section heading. Looks live in settings-content.css.
	import type { Snippet } from 'svelte';

	// tabindex -1: a page can move focus to a group (a link to it), never in the Tab order.
	let { label, id, testid, children }: { label: string; id?: string; testid?: string; children: Snippet } = $props();
</script>

<fieldset class="ui-group" {id} data-testid={testid} tabindex="-1">
	<legend class="ui-group-label">{label}</legend>
	{@render children()}
</fieldset>
