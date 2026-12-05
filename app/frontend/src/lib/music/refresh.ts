import { api } from '#lib/core/api.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { followJob, type JobView } from '#lib/mediafiles/index.ts';

export async function refreshArtist(titleId: number) {
	const { job_ids } = await api.post<{ job_ids: number[] }>(`/titles/${titleId}/refresh`);
	for (const id of job_ids) {
		const job = await followJob((id) => api.get<JobView>(`/jobs/${id}`), id, () => {});
		if (job.State !== 'done') throw new Error(job.Error?.message || t('library.page.refreshFailed'));
	}
}
