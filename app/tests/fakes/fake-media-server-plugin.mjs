// A media server plugin for tests/mediaservers/plugin-media-server.spec.ts. It is started like a
// plugin (HOLYARRS_PLUGIN_TARGET, HOLYARRS_PLUGIN_TOKEN), long-polls the mediaserver hook and answers
// every op with fixed data. POST /stop on HOLYARRS_FAKE_CONTROL_PORT ends it, as a plugin that stopped.
import { createServer } from 'node:http';

const target = process.env.HOLYARRS_PLUGIN_TARGET;
const token = process.env.HOLYARRS_PLUGIN_TOKEN;
const controlPort = Number(process.env.HOLYARRS_FAKE_CONTROL_PORT ?? '0');
const hook = `${target}/api/v1/plugin-hooks/mediaserver`;
const auth = { Authorization: `Bearer ${token}` };

const people = [
	{ id: 'u-ana', name: 'Ana on Tofa' },
	{ id: 'u-bo', name: 'Bo on Tofa' }
];

const answers = {
	health: () => ({ name: 'Tofa', version: '2.1' }),
	libraries: () => [
		{ key: '1', title: 'Movies', kind: 'movie', paths: ['/media/movies'] },
		{ key: '2', title: 'Shows', kind: 'show', paths: ['/media/shows'] }
	],
	refresh: () => ({}),
	people: () => people,
	watch_history: () => ({
		plays: [
			{ account: 'u-ana', account_name: 'Ana on Tofa', kind: 'movie', ids: ['tmdb:900101'], plays: 2, last_played: '2026-12-01T20:00:00Z' },
			{ account: 'u-bo', account_name: 'Bo on Tofa', kind: 'episode', ids: ['tvdb:900201'], season: 1, episode: 1, plays: 1, last_played: '2026-12-02' },
			{ account: 'u-bo', account_name: 'Bo on Tofa', kind: 'episode', ids: ['tvdb:900201'], season: 1, episode: 2, plays: 1, last_played: '2026-12-03' }
		],
		next: ''
	}),
	item_link: (p) => ({ url: `https://tofa.example/item/${encodeURIComponent(p?.ids?.[0] ?? '')}` })
};

let running = true;

async function loop() {
	while (running) {
		let job;
		try {
			const r = await fetch(hook, { headers: auth });
			if (r.status === 204) continue;
			if (r.status !== 200) {
				await new Promise((res) => setTimeout(res, 500));
				continue;
			}
			job = await r.json();
		} catch {
			await new Promise((res) => setTimeout(res, 500));
			continue;
		}
		const f = answers[job.op];
		const body = f ? { job: job.id, data: f(job.payload) } : { job: job.id, error: `unknown op ${job.op}` };
		await fetch(hook, { method: 'POST', headers: { ...auth, 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).catch(() => {});
	}
}

if (controlPort) {
	createServer((req, res) => {
		if (req.method === 'POST' && req.url === '/stop') {
			res.end('stopping');
			running = false;
			setTimeout(() => process.exit(0), 50);
			return;
		}
		res.statusCode = 404;
		res.end();
	}).listen(controlPort, '127.0.0.1');
}
void loop();
