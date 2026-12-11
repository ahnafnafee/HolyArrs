import { createServer } from 'node:http';
import { Writable } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import { API, File } from 'megajs';

const linkPattern = /^https:\/\/mega\.nz\/file\/[A-Za-z0-9_-]{8}#[A-Za-z0-9_-]{43}$/;
const allowedHost = /(?:^|\.)(?:mega\.nz|mega\.co\.nz|mega\.io)$/;
const supportedVideo = /\.(?:mkv|mp4|avi|m4v|webm|mov|ts|m2ts|mpg|mpeg|wmv)$/i;
const maxSize = 16 * 1024 ** 3;

createServer(async (req, res) => {
	if (req.method !== 'POST' || req.url !== '/') {
		res.writeHead(404).end();
		return;
	}
	if (!(Number(req.headers['content-length']) > 0 && Number(req.headers['content-length']) <= 256)) {
		res.writeHead(400).end();
		return;
	}

	const stop = new AbortController();
	res.on('close', () => stop.abort());
	try {
		let link = '';
		for await (const chunk of req) link += chunk.toString('utf8');
		if (!linkPattern.test(link)) {
			res.writeHead(400).end();
			return;
		}
		const api = new API(false, {
			fetch(url, options) {
				const target = new URL(url);
				if (target.protocol !== 'https:' || target.username || target.password || target.port || !allowedHost.test(target.hostname)) {
					throw new Error('Unexpected MEGA download host');
				}
				return fetch(target, { ...options, signal: stop.signal, redirect: 'error' });
			},
		});
		const file = File.fromURL(link, { api });
		await file.loadAttributes();
		if (typeof file.name !== 'string' || /[\/\\\u0000-\u001f<>:"|?*]/.test(file.name) || file.name.length > 240 || !supportedVideo.test(file.name)) {
			res.writeHead(415).end();
			return;
		}
		if (!Number.isSafeInteger(file.size) || file.size <= 0 || file.size > maxSize) {
			res.writeHead(413).end();
			return;
		}
		res.setHeader('Content-Type', 'application/octet-stream');
		res.setHeader('X-Media-Filename', encodeURIComponent(file.name));
		res.setHeader('X-Media-Size', String(file.size));
		await pipeline(file.download({ forceHttps: true }), new Writable({
			write(chunk, encoding, callback) {
				res.write(chunk, callback);
			},
		}), { signal: stop.signal });
		res.end();
	} catch (error) {
		if (res.headersSent) res.destroy();
		else if (!res.destroyed) res.writeHead(/EOVERQUOTA|bandwidth limit/i.test(String(error?.message)) ? 429 : 502).end();
	}
}).listen(8787, '0.0.0.0');
