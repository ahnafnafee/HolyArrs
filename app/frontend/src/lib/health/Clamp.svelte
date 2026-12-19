<script lang="ts">
	// One-line text that ends in an ellipsis when it does not fit; when cut, a click shows all of it and a second click folds it back.
	let { text, class: cls = '' }: { text: string; class?: string } = $props();
	let el = $state<HTMLElement>();
	let open = $state(false);
	let cut = $state(false);
	$effect(() => {
		text;
		if (!el) return;
		const node = el;
		const measure = () => {
			if (!open) cut = node.scrollWidth > node.clientWidth + 1;
		};
		measure();
		const ro = new ResizeObserver(measure);
		ro.observe(node);
		return () => ro.disconnect();
	});
	const live = $derived(cut || open);
	const flip = (e: Event) => {
		e.preventDefault();
		e.stopPropagation();
		open = !open;
	};
	const key = (e: KeyboardEvent) => {
		if (e.key === 'Enter' || e.key === ' ') flip(e);
	};
</script>

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_no_noninteractive_tabindex -->
<span
	bind:this={el}
	class="clamp {cls}"
	class:open
	class:live
	role={live ? 'button' : undefined}
	tabindex={live ? 0 : undefined}
	aria-expanded={live ? open : undefined}
	title={cut ? text : undefined}
	onclick={live ? flip : undefined}
	onkeydown={live ? key : undefined}>{text}</span>

<style>
	.clamp { display: block; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.clamp.live { cursor: pointer; }
	.clamp.live:focus-visible { outline: 2px solid color-mix(in srgb, var(--text) 35%, transparent); outline-offset: 2px; border-radius: 4px; }
	.clamp.open { white-space: normal; overflow: visible; overflow-wrap: anywhere; }
</style>
