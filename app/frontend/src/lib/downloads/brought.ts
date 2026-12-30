// Downloaders an import brought from Sonarr, Radarr or Lidarr: they arrive paused,
// stay paused until the owner resumes them, and ask once for a key the old app hides.
import { api, message } from '#lib/core/api.ts';
import { formBody, formFrom } from './downloaders.ts';
import { reachWords } from '#lib/core/settings.ts';
import type { DownloaderView } from './downloaders.ts';

/** One the import brought: the old app, the client kind, and what the old app hid ("key", "password", "token"). */
export type BroughtInfo = { id: number; app: string; name?: string; kind?: string; needs?: string };

/** Where each client shows the key or password the old app hides (the client's own menu names). */
const where: Record<string, string> = {
	sabnzbd: 'SABnzbd > Config > General',
	nzbget: 'NZBGet > Settings > Security',
	qbittorrent: 'qBittorrent > Tools > Options > Web UI',
	transmission: 'Transmission > Preferences > Remote',
	deluge: 'Deluge > Preferences > Interface',
	aria2: 'aria2 > rpc-secret'
};
export function hiddenWhere(kind: string): string {
	return where[kind] ?? kind;
}

/** Tests a brought Downloader and says whether it is paused; it never resumes it. */
export async function checkBrought(id: number): Promise<{ ok: boolean; text: string; paused?: boolean }> {
	try {
		const t = await api.post<{ ok: boolean; text: string; health?: { state: string } }>(`/downloaders/${id}/test`);
		return { ok: t.ok, text: t.ok ? t.text : reachWords(t.text), paused: t.health?.state === 'paused' };
	} catch (err) {
		return { ok: false, text: reachWords(message(err)) };
	}
}

/** The Downloaders that are paused now; none when the list cannot be read. */
export async function pausedDownloaders(): Promise<{ id: number; name: string; url: string }[]> {
	try {
		const list = (await api.get<{ downloaders: DownloaderView[] }>('/downloaders')).downloaders ?? [];
		return list.filter((d) => d.health?.state === 'paused').map((d) => ({ id: d.id, name: d.name, url: d.url }));
	} catch {
		return [];
	}
}

/** The owner's Resume on a brought row; "" when it worked, else why not. */
export async function resumeBrought(id: number): Promise<string> {
	try {
		await api.post(`/downloaders/${id}/resume`);
		return '';
	} catch (err) {
		return message(err);
	}
}

/** Saves the key (or password) pasted on a brought row, keeping the rest of the Downloader, then checks it. */
export async function saveHiddenKey(id: number, secret: string): Promise<{ ok: boolean; text: string; paused?: boolean }> {
	try {
		const list = (await api.get<{ downloaders: DownloaderView[] }>('/downloaders')).downloaders ?? [];
		const d = list.find((x) => x.id === id);
		if (!d) return { ok: false, text: '' };
		await api.put(`/downloaders/${id}`, { ...formBody(formFrom(d)), secret: secret.trim() });
	} catch (err) {
		return { ok: false, text: message(err) };
	}
	return checkBrought(id);
}
