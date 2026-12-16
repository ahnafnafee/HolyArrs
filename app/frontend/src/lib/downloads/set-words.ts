// Words for a ready-made set whose steps were edited: the words written for its name may no longer fit, so it is described by what it picks (#2209).
import { t as say } from '#lib/core/i18n/i18n.svelte.ts';
import type { PickRulesView } from '../core/types.ts';
import { ladderFor, stepLabel } from './pick-rules.ts';

/** The set's name, marked when its steps were edited. */
export function editedName(r: Pick<PickRulesView, 'name' | 'steps_edited'>): string {
	return r.steps_edited ? say('downloads.pr.set.edited', { name: r.name }) : r.name;
}

/** What an edited set picks and where it stops, or undefined for a set as shipped. Steps next to each other read as one range. */
export function editedLine(r: Pick<PickRulesView, 'kinds' | 'allowed' | 'stops_at' | 'steps_edited'>): string | undefined {
	const allowed = r.allowed ?? [];
	if (!r.steps_edited || !allowed.length) return undefined;
	if (allowed.length === 1) return say('downloads.pr.set.only', { step: stepLabel(allowed[0]) });
	const ladder = ladderFor(r.kinds);
	const runs: string[][] = [];
	for (const q of allowed) {
		const run = runs.at(-1);
		if (run && ladder.indexOf(q) === ladder.indexOf(run[run.length - 1]) + 1) run.push(q);
		else runs.push([q]);
	}
	const steps = runs.map((run) => (run.length === 1 ? stepLabel(run[0]) : say('downloads.pr.set.range', { from: stepLabel(run[0]), to: stepLabel(run[run.length - 1]) }))).join(' · ');
	return say('downloads.pr.set.line', { steps, step: stepLabel(r.stops_at ?? '') });
}
