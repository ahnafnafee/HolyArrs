// Starts the real HolyArrs router for mediaservers/plugin-media-server.spec.ts, with a fake media
// server plugin (fakes/fake-media-server-plugin.mjs). Plugins cannot run on every system, so the
// app lives in a Go test program built from this repo (TestServePluginMediaServerForBrowser), which
// starts the fake the way the Plugin Engine starts a plugin. Its database is a fresh temp folder.
import { spawn, spawnSync } from 'node:child_process';
import { mkdirSync, rmSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const repo = resolve(here, '../../..');
const tmp = join(here, '..', '.tmp-plugin-ms');
const scratch = join(tmp, 'temp');
const exe = join(tmp, process.platform === 'win32' ? 'plugin-ms.test.exe' : 'plugin-ms.test');
const port = process.env.HOLYARRS_E2E_PORT ?? '18741';

rmSync(tmp, { recursive: true, force: true });
mkdirSync(scratch, { recursive: true });

const build = spawnSync('go', ['test', '-c', '-o', exe, './app/backend/cmd/holyarrs'], { cwd: repo, stdio: 'inherit', env: { ...process.env, CGO_ENABLED: '0' } });
if (build.status !== 0) process.exit(build.status ?? 1);
const child = spawn(exe, ['-test.run', '^TestServePluginMediaServerForBrowser$', '-test.timeout', '0'], {
	cwd: tmp,
	stdio: 'inherit',
	env: {
		...process.env,
		TMP: scratch,
		TEMP: scratch,
		TMPDIR: scratch,
		HOLYARRS_PLUGIN_MS_ADDR: `127.0.0.1:${port}`,
		HOLYARRS_PLUGIN_MS_FAKE: join(here, '..', 'fakes', 'fake-media-server-plugin.mjs'),
		HOLYARRS_FAKE_CONTROL_PORT: process.env.HOLYARRS_FAKE_CONTROL_PORT ?? '18742'
	}
});
const stop = () => child.kill();
process.on('SIGINT', stop);
process.on('SIGTERM', stop);
process.on('exit', stop);
child.on('exit', (code) => process.exit(code ?? 0));
