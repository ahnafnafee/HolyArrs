// Coalesces bursts of reloads and backs off exponentially after consecutive failures.
export function createReloader(run: () => Promise<boolean>, baseMs = 2000, maxMs = 30000) {
	let running = false;
	let pending = false;
	let stopped = false;
	let fails = 0;
	let nextAt = 0;
	let timer: ReturnType<typeof setTimeout> | undefined;

	function schedule(waitMs: number) {
		if (timer !== undefined || stopped) return;
		timer = setTimeout(() => {
			timer = undefined;
			if (stopped || running || !pending) return;
			pending = false;
			void execute();
		}, waitMs);
	}

	async function execute() {
		if (running || stopped) return;
		running = true;
		let ok = false;
		try {
			ok = await run();
		} catch {
			ok = false;
		} finally {
			running = false;
		}
		if (stopped) return;
		if (ok) {
			fails = 0;
			nextAt = 0;
			if (pending) {
				pending = false;
				void execute();
			}
			return;
		}
		fails++;
		const delay = Math.min(maxMs, baseMs * 2 ** (fails - 1));
		nextAt = Date.now() + delay;
		if (pending) schedule(delay);
	}

	function trigger() {
		if (stopped) return;
		if (running || timer !== undefined) {
			pending = true;
			return;
		}
		const wait = nextAt - Date.now();
		if (fails > 0 && wait > 0) {
			pending = true;
			schedule(wait);
			return;
		}
		void execute();
	}

	function reset() {
		clearTimeout(timer);
		timer = undefined;
		fails = 0;
		nextAt = 0;
		pending = false;
	}

	function stop() {
		stopped = true;
		reset();
	}

	return { trigger, reset, stop };
}
