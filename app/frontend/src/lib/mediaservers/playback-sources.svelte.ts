import { api } from '#lib/core/api.ts';
import { plainMessage } from '#lib/core/settings.ts';
import type { MediaServerView } from './types.ts';

export const playbackSources = $state<{ servers: Pick<MediaServerView, 'id' | 'name'>[]; loaded: boolean; error: string }>({
	servers: [],
	loaded: false,
	error: ''
});

let request = 0;

export function monitorsPlayback(kind: string): boolean {
	return kind === 'plex' || kind === 'jellyfin' || kind === 'emby';
}

export function setPlaybackSources(servers: MediaServerView[]) {
	request++;
	playbackSources.servers = servers.filter((m) => monitorsPlayback(m.kind) && m.monitor_playback)
		.map(({ id, name }) => ({ id, name }));
	playbackSources.loaded = true;
	playbackSources.error = '';
}

export function forgetPlaybackSources() {
	setPlaybackSources([]);
	playbackSources.loaded = false;
}

export async function refreshPlaybackSources() {
	const id = ++request;
	try {
		// The server sends only the connections with playback on, as id, name and kind.
		const { media_servers } = await api.get<{ media_servers: Pick<MediaServerView, 'id' | 'name' | 'kind'>[] }>('/media-servers/playback-sources');
		if (id === request) {
			playbackSources.servers = media_servers.map(({ id, name }) => ({ id, name }));
			playbackSources.loaded = true;
			playbackSources.error = '';
		}
	} catch (err) {
		if (id === request) {
			playbackSources.error = plainMessage(err);
			playbackSources.loaded = true;
		}
	}
}
