import { createServer } from 'node:http';
import { qbitPort } from './ports.mjs';
import { body, send } from './http.mjs';

/** Starts the fake qBittorrent. */
export function startQbittorrentFake() {
	// Fake qBittorrent: every torrent it is given downloads at 40% for
	// ever (GET /set?progress= moves them on); GET /state shows what was
	// added and deleted.
	/** @type {Map<string, Record<string, unknown>>} */
	const torrents = new Map();
	/** @type {string[]} */
	const deleted = [];
	/** @type {string[]} */
	const added = [];
	/** @type {Record<string, string>[]} */
	const shareLimits = [];
	let mainRid = 0;
	// Stand-in mode (GET /set?standin=1, off with standin=0) answers like
	// Decypharr or zurg: no sync/maindata (404), torrents/info rows carry
	// content_path (save_path/<first file's name without its extension>; with
	// standin=ext the folder keeps the extension, as Decypharr names a
	// one-file download), and torrents/files gives bare file names.
	let standin = '0';
	/** @param {Record<string, any>} t */
	const contentPath = (t) => {
		const first = t.files?.[0]?.name.split('/').pop() ?? String(t.name);
		return `${t.save_path}/${standin === 'ext' ? first : first.replace(/\.[^.]+$/, '')}`;
	};
	const qbit = createServer(async (req, res) => {
		const url = new URL(req.url ?? '/', 'http://x');
		const form = new URLSearchParams(req.method === 'POST' ? await body(req) : url.search);
		switch (url.pathname) {
			case '/state':
				return send(res, 200, { added, deleted, shareLimits });
			case '/set': {
				if (form.has('standin')) standin = form.get('standin') ?? '0';
				// Test control: outside=N adds N finished torrents of another app (category linux).
				for (let i = 0; i < Number(form.get('outside') ?? 0); i++) {
					const hash = (0xa547000 + i).toString(16).padStart(40, '0');
					torrents.set(hash, { hash, name: `Old.Outside.Job.${i + 1}`, category: 'linux', progress: 1, dlspeed: 0, eta: 0, state: 'stalledUP', save_path: '/downloads/linux', size: 1000000 });
				}
				// Test control: move every torrent on (progress, speed, eta),
				// or only the one named by hash; state, save_path and files
				// (names joined by |) finish it with files to import (filesize: their listed size).
				for (const t of torrents.values()) {
					if (form.get('hash') && form.get('hash') !== t.hash) continue;
					for (const k of ['progress', 'dlspeed', 'eta']) if (form.get(k)) t[k] = Number(form.get(k));
					for (const k of ['state', 'save_path']) if (form.get(k)) t[k] = form.get(k);
					if (form.get('files')) t.files = (form.get('files') ?? '').split('|').map((name) => ({ name, size: Number(form.get('filesize') ?? 1000), progress: 1 }));
					// A given file size is the torrent's size too, as in a real client (a stand-in reads it for a one-file download).
					if (form.get('files') && form.get('filesize')) t.size = t.files.reduce((n, f) => n + f.size, 0);
				}
				return send(res, 200, { ok: true });
			}
			// What an import reads: the sign-in, the settings and the categories.
			case '/api/v2/auth/login':
				return send(res, 200, 'Ok.', 'text/plain');
			case '/api/v2/app/preferences':
				return send(res, 200, { web_ui_username: 'admin', save_path: '/downloads' });
			case '/api/v2/torrents/categories':
				return send(res, 200, { tv: { name: 'tv', savePath: '' }, movies: { name: 'movies', savePath: '' } });
			case '/api/v2/app/version':
				return send(res, 200, 'v5.2.4', 'text/plain');
			case '/api/v2/app/webapiVersion':
				return send(res, 200, '2.11.4', 'text/plain');
			case '/api/v2/torrents/setShareLimits':
				shareLimits.push(Object.fromEntries(form));
				return send(res, 200, '', 'text/plain');
			case '/api/v2/torrents/createCategory':
				return send(res, 200, '', 'text/plain');
			case '/api/v2/torrents/add': {
				const link = form.get('urls') ?? '';
				const hash = (link.match(/\/dl\/([0-9a-f]+)\.torrent/) ?? [])[1];
				if (!hash) return send(res, 200, 'Fails.', 'text/plain');
				added.push(hash);
				torrents.set(hash, { hash, name: `torrent-${hash.slice(-6)}`, category: form.get('category') ?? '', progress: 0.4, dlspeed: 1048576, eta: 600,
					state: 'downloading', save_path: form.get('savepath') ?? '/downloads', size: 4000000000 });
				return send(res, 200, 'Ok.', 'text/plain');
			}
			case '/api/v2/torrents/info': {
				const hashes = form.get('hashes');
				const cat = form.get('category');
				return send(res, 200, [...torrents.values()].filter((t) => (!hashes || hashes.includes(String(t.hash))) && (!cat || t.category === cat)).map(({ files, ...t }) => (standin !== '0' ? { ...t, content_path: contentPath({ ...t, files }) } : t)));
			}
			case '/api/v2/sync/maindata': {
				if (standin !== '0') break;
				// HolyArrs follows qBittorrent through sync/maindata: always a full answer here.
				mainRid++;
				const list = Object.fromEntries([...torrents.values()].map(({ files, ...t }) => [t.hash, t]));
				return send(res, 200, { rid: mainRid, full_update: true, torrents: list, categories: {}, server_state: { dl_info_speed: 0, up_info_speed: 0, connection_status: 'connected', free_space_on_disk: 1_000_000_000_000 } });
			}
			case '/api/v2/torrents/properties': {
				const t = torrents.get(form.get('hash') ?? '');
				if (!t) return send(res, 404, 'Not Found', 'text/plain');
				const size = Number(t.size);
				return send(res, 200, { total_size: size, total_downloaded: Math.round(size * Number(t.progress)), total_uploaded: 0, dl_speed: t.dlspeed, up_speed: 0, eta: t.eta, share_ratio: 0, seeds: 3, seeds_total: 10, peers: 1, peers_total: 4, addition_date: 1, completion_date: -1, save_path: t.save_path, is_private: false });
			}
			case '/api/v2/torrents/files': {
				const t = torrents.get(form.get('hash') ?? '');
				/** @type {{ name: string }[]} */
				const files = t?.files ?? [];
				return send(res, 200, standin !== '0' ? files.map((f) => ({ ...f, name: f.name.split('/').pop() })) : files);
			}
			case '/api/v2/torrents/delete':
				for (const h of (form.get('hashes') ?? '').split('|')) {
					torrents.delete(h);
					deleted.push(h);
				}
				return send(res, 200, '', 'text/plain');
		}
		send(res, 404, 'Not Found', 'text/plain');
	});
	qbit.listen(qbitPort, '127.0.0.1');
	return qbit;
}
