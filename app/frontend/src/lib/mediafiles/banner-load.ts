// Which banner a title has: asked once per title, four at a time, and dropped when nothing on screen wants it any more.

type Ask = (path: string, signal: AbortSignal) => Promise<{ banner?: string }>;
type Job = { path: string; wanted: Set<(banner: string) => void>; stop: AbortController | null };

export function bannerLoader(ask: Ask, atOnce = 4) {
	// Answers stay for as long as the page is open, so a view switched back to has them at once.
	const known = new Map<string, string>();
	const jobs = new Map<string, Job>();
	const queue: string[] = [];
	let running = 0;

	function next() {
		while (running < atOnce && queue.length) {
			const key = queue.shift()!;
			const job = jobs.get(key)!;
			job.stop = new AbortController();
			running++;
			// Failures give an empty banner so the fallback art shows instead, and are not kept: the next view asks again.
			void ask(job.path, job.stop.signal)
				.then((r) => ({ banner: r.banner ?? '', keep: true }))
				.catch(() => ({ banner: '', keep: false }))
				.then(({ banner, keep }) => {
					// A dropped job already gave its place back.
					if (jobs.get(key) !== job) return;
					running--;
					jobs.delete(key);
					if (keep) known.set(key, banner);
					job.wanted.forEach((got) => got(banner));
					next();
				});
		}
	}

	return {
		/** The banner if it was answered before ('' for none), else null. */
		peek: (kind: string, id: string): string | null => known.get(`${kind}:${id}`) ?? null,
		/** Asks for a title's banner. The returned function says this caller no longer wants it. */
		want(kind: string, id: string, got: (banner: string) => void): () => void {
			const key = `${kind}:${id}`;
			const have = known.get(key);
			if (have !== undefined) {
				got(have);
				return () => {};
			}
			let job = jobs.get(key);
			const added = !job;
			if (!job) {
				job = { path: `/extras/${kind}/${encodeURIComponent(id)}`, wanted: new Set(), stop: null };
				jobs.set(key, job);
				queue.push(key);
			}
			const mine = (banner: string) => got(banner);
			job.wanted.add(mine);
			if (added) next();
			const held = job;
			return () => {
				if (!held.wanted.delete(mine) || held.wanted.size || jobs.get(key) !== held) return;
				jobs.delete(key);
				if (held.stop) {
					held.stop.abort();
					running--;
					// A turn later, so a page being left drops its queue before the next one is sent.
					queueMicrotask(next);
				} else queue.splice(queue.indexOf(key), 1);
			};
		}
	};
}
