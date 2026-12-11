<!-- Under an add box's folder choice: where Automatic puts the title, or the storage group that leaves the pick to the person. -->
<script lang="ts">
	import { placeNote, type PlaceView } from './storage-groups.ts';
	let { place, folderId }: { place: PlaceView | null; folderId: number } = $props();
	const note = $derived(placeNote(place, folderId));
</script>

{#if note}<span class="hint" data-testid="place-note">{note}</span>{/if}
