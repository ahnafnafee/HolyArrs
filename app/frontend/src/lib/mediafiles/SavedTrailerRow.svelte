<!-- A title page's saved trailer: what is beside the title, and the button to download it. -->
<script lang="ts">
	import { api } from '#lib/core/api.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { plainMessage } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import SettingRow from '#lib/ui/SettingRow.svelte';
	import PillButton from '#lib/ui/PillButton.svelte';

	let { titleId }: { titleId: number } = $props();

	type Trailer = { state: '' | 'saving' | 'saved' | 'present' | 'none' | 'failed'; height?: number; can: boolean };
	let trailer = $state<Trailer | null>(null);
	let asking = $state(false);

	$effect(() => {
		const id = titleId;
		let timer: ReturnType<typeof setTimeout>;
		let gone = false;
		const load = async () => {
			let got: Trailer | null = null;
			try {
				got = await api.get<Trailer>(`/titles/${id}/trailer`);
			} catch {
				// No row is better than a broken one.
			}
			if (gone) return;
			trailer = got;
			if (got?.state === 'saving') timer = setTimeout(load, 3000);
		};
		void load();
		return () => {
			gone = true;
			clearTimeout(timer);
		};
	});

	const words = $derived.by(() => {
		switch (trailer?.state) {
			case 'saving':
				return t('mediafiles.trailer.saving');
			case 'saved':
				return trailer.height ? t('mediafiles.trailer.savedAt', { quality: `${trailer.height}p` }) : t('mediafiles.trailer.saved');
			case 'present':
				return t('mediafiles.trailer.present');
			case 'none':
				return t('mediafiles.trailer.none');
			case 'failed':
				return t('mediafiles.trailer.failed');
			default:
				return t('mediafiles.trailer.missing');
		}
	});

	async function download() {
		asking = true;
		const id = titleId;
		try {
			trailer = await api.post<Trailer>(`/titles/${id}/trailer`);
			watch(id);
		} catch (e) {
			toasts.push(t('mediafiles.trailer.couldNot'), 'fail', { body: plainMessage(e) });
		} finally {
			asking = false;
		}
	}

	// Follows the download until it ends or the page moves on.
	function watch(id: number) {
		setTimeout(async () => {
			if (id !== titleId || trailer?.state !== 'saving') return;
			try {
				trailer = await api.get<Trailer>(`/titles/${id}/trailer`);
			} catch {
				return;
			}
			watch(id);
		}, 3000);
	}
</script>

{#if trailer?.can}
	<SettingRow label={t('mediafiles.trailer.title')} tip={words} tipWrap testid="saved-trailer">
		{#if trailer.state !== 'present'}
			<PillButton small disabled={asking || trailer.state === 'saving'} onclick={download}>
				{trailer.state === 'saved' ? t('mediafiles.trailer.again') : t('mediafiles.trailer.download')}
			</PillButton>
		{/if}
	</SettingRow>
{/if}
