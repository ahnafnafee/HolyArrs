<!-- the Keep up to date switch. A movie's has two positions (Not kept · Fully kept). A show's has three:
Not kept · Partly kept · Fully kept. Moving a show's from
Partly kept to Fully or Not kept remembers the seasons and episodes that were partly kept, and the Partly kept position
brings them back. That memory lasts while the Library tab is open: leaving with it (another page, or the Overview tab)
asks first, and ticking seasons or episodes by hand replaces it. -->
<script lang="ts">
	import { beforeNavigate, goto } from '$app/navigation';
	import { t as tr } from '#lib/core/i18n/i18n.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { TitleView } from '#lib/core/types.ts';
	import { choose } from '#lib/ui/ask.svelte.ts';
	import { keepLook, keepWholeShow, restoreTicks, snapshotTicks, ticksKey, type KeepLook, type TickSnapshot } from './index.ts';

	let {
		t,
		busy = false,
		reload,
		guardTab,
		toggle
	}: {
		t: TitleView;
		busy?: boolean;
		// A movie's switch: turns keep on or off (the page reloads the title and shows any failure).
		toggle?: () => Promise<unknown>;
		// Loads the title again after a change.
		reload: () => Promise<unknown>;
		// Registers the question to ask before leaving the Library tab (null: none).
		guardTab: (fn: (() => Promise<boolean>) | null) => void;
	} = $props();

	const look = $derived(keepLook(t));
	// The partly kept selection to go back to, while the switch is on Fully or Not kept.
	let snap = $state<TickSnapshot | null>(null);
	let working = $state(false);
	// The ticks as this switch last left them: any other change (a tick by hand, another device) is the selection now.
	let mine = '';
	$effect(() => {
		const now = ticksKey(t);
		if (snap && !working && now !== mine) snap = null;
	});

	const show = $derived(t.kind === 'show');
	const steps = $derived<{ v: KeepLook; label: string }[]>([
		{ v: 'off', label: tr('mediafiles.keep.notKept') },
		...(show ? [{ v: 'part' as const, label: tr('mediafiles.keep.partlyKept') }] : []),
		{ v: 'on', label: tr('mediafiles.keep.fullyKept') }
	]);
	const at = $derived(steps.findIndex((s) => s.v === look));
	// Partly kept can be picked only to go back to a remembered selection; otherwise ticking below makes it.
	const open = (v: KeepLook) => v !== 'part' || !!snap || look === 'part';

	async function pick(to: KeepLook) {
		if (working || busy || to === look || !open(to)) return;
		if (!show) {
			await toggle?.();
			return;
		}
		working = true;
		try {
			if (to === 'part' && snap) {
				await restoreTicks(t, snap);
				snap = null;
			} else {
				if (look === 'part') snap = await snapshotTicks(t);
				await keepWholeShow(t, to === 'on');
			}
			await reload();
			mine = ticksKey(t);
		} catch (e) {
			toasts.push(tr('mediafiles.keep.notSaved'), 'fail', { body: e instanceof Error ? e.message : String(e) });
			await reload().catch(() => {});
		} finally {
			working = false;
		}
	}

	function key(e: KeyboardEvent) {
		const d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
		if (!d) return;
		e.preventDefault();
		for (let i = at + d; i >= 0 && i < steps.length; i += d) {
			if (!open(steps[i].v)) continue;
			void pick(steps[i].v);
			const el = (e.currentTarget as HTMLElement).parentElement?.querySelectorAll<HTMLElement>('[role="radio"]')[i];
			el?.focus();
			return;
		}
	}

	// Leaving with a remembered selection: Continue keeps the show as it is now (the selection is lost) and leaves;
	// Restore partly kept puts the selection back and stays; closing the question stays.
	async function leave(): Promise<boolean> {
		if (!snap) return true;
		const now = look === 'on' ? tr('mediafiles.keep.fullyKept') : tr('mediafiles.keep.notKept');
		const said = await choose(tr('mediafiles.keep.leaveAsk', { name: t.name, state: now }), { yes: tr('mediafiles.keep.leaveYes'), no: tr('mediafiles.keep.leaveRestore'), center: true });
		if (said === null) return false;
		// Restore partly kept: put the selection back and stay in the Library tab.
		if (said === false) {
			await pick('part');
			return false;
		}
		snap = null;
		return true;
	}
	$effect(() => {
		guardTab(leave);
		return () => guardTab(null);
	});
	beforeNavigate((nav) => {
		if (!snap) return;
		nav.cancel();
		// Closing the tab or reloading: the browser shows its own Leave or Stay question (no Restore there).
		if (nav.type === 'leave' || !nav.to) return;
		const to = nav.to.url;
		void leave().then((go) => {
			if (go) void goto(to);
		});
	});
</script>

<div class="ksw" class:off={look === 'off'} class:working role="radiogroup" aria-label={tr('discover.titleLibrary.keepUpToDate')} style:--n={steps.length} data-testid="keep-switch" data-kind={show ? 'show' : 'movie'} data-keep={look}>
	{#each steps as s (s.v)}
		<button type="button" role="radio" class="seg" aria-checked={look === s.v} aria-disabled={!open(s.v) || busy || working} aria-label={s.label} title={open(s.v) ? s.label : tr('mediafiles.keep.partHint')} tabindex={look === s.v ? 0 : -1} onclick={() => pick(s.v)} onkeydown={key} data-step={s.v}>
			<i class="dot" aria-hidden="true"></i>
		</button>
	{/each}
	<span class="knob" style:--at={at} aria-hidden="true"></span>
</div>

<style>
	/* Segments of 34px (two for a movie, three for a show); the knob (24px) sits centred in the chosen one. */
	.ksw { position: relative; flex: none; display: grid; grid-template-columns: repeat(var(--n), 34px); height: 30px; border-radius: calc(99px * var(--radius-scale, 1)); background: var(--ok); transition: background var(--dur) var(--ease-out); }
	.ksw.off { background: color-mix(in srgb, var(--text) 18%, transparent); }
	.ksw.working { opacity: 0.7; }
	.seg { position: relative; display: grid; place-items: center; padding: 0; border: 0; border-radius: calc(99px * var(--radius-scale, 1)); background: none; color: #fff; cursor: pointer; }
	.seg + .seg::before { content: ''; position: absolute; left: 0; top: 7px; bottom: 7px; width: 1px; background: rgb(255 255 255 / 32%); }
	.seg[aria-disabled='true'] { cursor: not-allowed; }
	.seg:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: -2px; }
	.dot { width: 5px; height: 5px; border-radius: 50%; background: rgb(255 255 255 / 60%); transition: opacity var(--dur-fast) var(--ease-out); }
	.seg[aria-checked='true'] .dot { opacity: 0; }
	.seg[data-step='part'][aria-disabled='true'] .dot { opacity: 0.3; }
	.knob { position: absolute; top: 3px; left: 0; width: 24px; height: 24px; border-radius: 50%; background: #fff; box-shadow: 0 1px 3px color-mix(in srgb, var(--shade, #000) 30%, transparent); pointer-events: none; transform: translateX(calc(var(--at) * 34px + 5px)); transition: transform var(--dur) var(--ease-out); }
</style>
