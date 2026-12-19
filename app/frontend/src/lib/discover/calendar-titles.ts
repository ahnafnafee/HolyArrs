// Loading more dates must not read the whole Library again: the last read is kept until
// news arrives, this tab changes something, or it is old.
export function keptRead<T>(read: () => Promise<T>, stamp: () => number, maxAge: number, now: () => number = Date.now): (news: boolean) => Promise<T> {
	let kept: { p: Promise<T>; stamp: number; at: number } | undefined;
	return (news) => {
		if (news || !kept || kept.stamp !== stamp() || now() - kept.at > maxAge) {
			const next = { p: read(), stamp: stamp(), at: now() };
			kept = next;
			next.p.catch(() => kept === next && (kept = undefined));
		}
		return kept.p;
	};
}
