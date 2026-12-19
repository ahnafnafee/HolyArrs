<script lang="ts">
	import type { HTMLButtonAttributes } from 'svelte/elements';
	// A small round icon button on a Library row (look for it, choose a release, link a folder, delete).
	import Icon, { type IconName } from './Icon.svelte';
	type Props = Omit<HTMLButtonAttributes, 'children'> & { icon: IconName; label: string };
	let { icon, label, title, type = 'button', ...rest }: Props = $props();
</script>

<button class="ico" {type} aria-label={label} title={title ?? label} {...rest}><Icon name={icon} size={15} /></button>

<style>
	.ico { display: grid; place-items: center; width: 32px; height: 32px; border: 0; border-radius: calc(99px * var(--radius-scale, 1)); background: none; color: var(--text-muted); cursor: pointer; }
	.ico:hover:not(:disabled) { background: color-mix(in srgb, var(--text) 9%, transparent); color: var(--text); }
	.ico:disabled { opacity: .3; cursor: default; }
	.ico:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (pointer: coarse) { .ico { width: 44px; height: 44px; } }
</style>
