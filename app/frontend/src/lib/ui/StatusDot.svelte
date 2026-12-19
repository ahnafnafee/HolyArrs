<script lang="ts">
	// The one status dot of a Library title: have (green), downloading (blue, pulsing), failed (red), missing (grey).
	let { tone }: { tone: string } = $props();
</script>

<span class="dot {tone}" aria-hidden="true"></span>

<style>
	.dot { flex: none; width: 10px; height: 10px; border-radius: 50%; background: var(--text-faint); }
	.have { background: var(--ok); }
	.part { background: var(--wait); }
	.downloading { background: var(--info); animation: pulse 1.4s ease-in-out infinite; }
	.failed { background: var(--fail); }
	@keyframes pulse { 50% { opacity: .35; } }
	@media (prefers-reduced-motion: reduce) { .downloading { animation: none; } }
</style>
