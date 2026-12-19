<script lang="ts">
	// One row of quiet chips: as many whole chips as fit, then a "+N" chip that opens the full list in place.
	let { items, testid }: { items: string[]; testid?: string } = $props();

	let box: HTMLUListElement | undefined = $state();
	let widths: number[] = [];
	let plusW = 0;
	let fit = $state(Number.MAX_SAFE_INTEGER);
	let open = $state(false);
	const shown = $derived(Math.min(fit, items.length));
	const rest = $derived(items.length - shown);

	function measure() {
		if (!box) return;
		const lis = Array.from(box.querySelectorAll<HTMLElement>('li.chip'));
		widths = lis.map((l) => l.getBoundingClientRect().width);
		plusW = box.querySelector<HTMLElement>('li.more')?.getBoundingClientRect().width || 44;
		const room = box.clientWidth;
		const gap = 6;
		let n = 0;
		let used = 0;
		for (let i = 0; i < widths.length; i++) {
			const next = used + (i ? gap : 0) + widths[i];
			const tail = i < widths.length - 1 ? gap + plusW : 0;
			if (next + tail > room) break;
			used = next;
			n = i + 1;
		}
		fit = n === 0 ? 1 : n;
	}

	$effect(() => {
		items;
		if (!box) return;
		fit = Number.MAX_SAFE_INTEGER;
		const raf = requestAnimationFrame(measure);
		const ro = new ResizeObserver(() => measure());
		ro.observe(box);
		return () => { cancelAnimationFrame(raf); ro.disconnect(); };
	});
</script>

{#if items.length}
	<ul class="chips" class:open data-testid={testid} bind:this={box}>
		{#each items as c, i (c)}<li class="chip" class:off={!open && i >= shown}>{c}</li>{/each}
		{#if rest > 0 || open}<li class="more"><button type="button" aria-expanded={open} onclick={() => (open = !open)}>{open ? '−' : `+${rest}`}</button></li>{/if}
	</ul>
{/if}

<style>
	.chips { display: flex; flex-wrap: nowrap; gap: 6px; margin: 0; padding: 0; list-style: none; overflow: hidden; position: relative; }
	.chips.open { flex-wrap: wrap; }
	li { display: inline-flex; align-items: center; flex: none; min-height: 30px; padding: 0 12px; border: 1px solid var(--line); border-radius: var(--r-pill); color: var(--text-muted); font: 500 12px/1 var(--font-ui); white-space: nowrap; }
	li.off { visibility: hidden; position: absolute; pointer-events: none; }
	li.more { padding: 0; }
	li.more button { all: unset; box-sizing: border-box; cursor: pointer; padding: 0 12px; min-height: 28px; display: inline-flex; align-items: center; border-radius: var(--r-btn); }
	li.more button:hover { color: var(--text); }
	li.more button:focus-visible { outline: 2px solid var(--text); outline-offset: 1px; }
</style>
