import { blankBody, moveStepBlock, rulesKey, toggleEqualAbove } from './pick-rules.ts';
import type { PickRulesBody } from './types.ts';
import { describe, expect, it } from 'vitest';

// The save bar shows when rulesKey changes: never without a real change, always with one.
const typed = (v: unknown) => v as number;

/** A set as the server sends it: everything off or empty is left out. */
function stored(): PickRulesBody {
	const b = blankBody('movie');
	b.traits = [{ trait: 'hevc', points: 10 }, { trait: 'web_dl', points: 5 }];
	b.must_have = ['hevc'];
	b.never = ['cam', 'telesync', 'sample'];
	b.language.wanted = ['en', 'fr'];
	b.equal_steps = [['1080p_web', '1080p_tv']];
	return b;
}
/** The same set with every part in use. */
function full(): PickRulesBody {
	const b = stored();
	Object.assign(b, { keep: ['remux', 'web_dl'], blocked_groups: ['AAA', 'BBB'], devices: ['apple_tv', 'web'], good_enough_points: 50, replace_under_min: true, tags: ['a', 'b'] });
	Object.assign(b.protocol, { prefer: 'torrent', first: true });
	Object.assign(b.language, { wait_days: 7, french_versions: ['VFF', 'VFQ'] });
	b.proper_policy.max_age_days = 14;
	return b;
}
const again = (list: string[]) => list.push(list.shift()!);

describe('rulesKey: the same set', () => {
	const same: [string, () => PickRulesBody, (b: PickRulesBody) => void][] = [
		['checkboxes the server left out are drawn as off', stored, (b) => ((b.replace_under_min = false), (b.protocol.first = false))],
		['lists the server left out are drawn as empty', stored, (b) => Object.assign(b, { keep: [], blocked_groups: [], devices: [], tags: [] })],
		['dub versions put on and off', stored, (b) => Object.assign(b.language, { french_versions: [], spanish_versions: [] })],
		['number boxes typed in and emptied', stored, (b) => ((b.good_enough_points = typed(null)), (b.language.wait_days = typed(null)), (b.proper_policy.max_age_days = typed(null)))],
		['a switch the page does not know yet, off', stored, (b) => Object.assign(b, { later: false, later_list: [] })],
		['a language off and on', stored, (b) => again(b.language.wanted)],
		['a trait removed and added', stored, (b) => b.traits.push(b.traits.shift()!)],
		['a Must have or Never trait removed and added', stored, (b) => again(b.never)],
		['Keep, groups, devices, versions and tags removed and added', full, (b) => [b.keep!, b.blocked_groups!, b.devices!, b.language.french_versions!, b.tags!].forEach(again)],
		['a step moved up and back down', stored, (b) => (moveStepBlock(b, '1080p_web', 1), moveStepBlock(b, '1080p_web', -1))],
		['equal steps split and joined', stored, (b) => (toggleEqualAbove(b, '1080p_tv'), toggleEqualAbove(b, '1080p_tv'))]
	];
	it.each(same)('%s', (_, from, edit) => {
		const b = from();
		edit(b);
		expect(rulesKey(b)).toBe(rulesKey(from()));
	});
});

describe('rulesKey: a real change', () => {
	const other: [string, () => PickRulesBody, (b: PickRulesBody) => void][] = [
		['small files switch on', stored, (b) => (b.replace_under_min = true)],
		['small files switch off', full, (b) => (b.replace_under_min = false)],
		['first switch off', full, (b) => (b.protocol.first = false)],
		['prefer', stored, (b) => (b.protocol.prefer = 'usenet')],
		['skip the wait', stored, (b) => (b.protocol.skip_wait_at_good_enough = true)],
		['wait for torrents', stored, (b) => (b.protocol.wait_minutes_torrent = 5)],
		['wait for Usenet', stored, (b) => (b.protocol.wait_minutes_usenet = 5)],
		['a step off', stored, (b) => (b.steps[5].allowed = !b.steps[5].allowed)],
		['a step moved', stored, (b) => moveStepBlock(b, '720p_web', 1)],
		['equal steps split', stored, (b) => toggleEqualAbove(b, '1080p_tv')],
		['good enough step', stored, (b) => (b.good_enough_at = '720p_web')],
		['good enough points of 0, not none', stored, (b) => (b.good_enough_points = 0)],
		['good enough points cleared', full, (b) => (b.good_enough_points = typed(null))],
		['points of a trait', stored, (b) => (b.traits[0].points = 11)],
		['points swapped between traits', stored, (b) => ((b.traits[0].points = 5), (b.traits[1].points = 10))],
		['a trait more', stored, (b) => b.traits.push({ trait: 'av1', points: 0 })],
		['a trait less', stored, (b) => b.traits.pop()],
		['a trait from Must have to Keep', stored, (b) => ((b.must_have = []), (b.keep = ['hevc']))],
		['Never', stored, (b) => b.never.pop()],
		['a blocked group', stored, (b) => (b.blocked_groups = ['AAA'])],
		['the last blocked groups gone', full, (b) => (b.blocked_groups = [])],
		['a device', full, (b) => b.devices!.pop()],
		['a language', stored, (b) => b.language.wanted.push('de')],
		['original language not fine', stored, (b) => (b.language.original_ok = false)],
		['a French version', full, (b) => b.language.french_versions!.pop()],
		['language wait', stored, (b) => (b.language.wait_days = 1)],
		['order', stored, (b) => (b.order = 'points_then_quality')],
		['points to upgrade', stored, (b) => (b.upgrade_min_points = 3)],
		['least points', stored, (b) => (b.min_points = -1)],
		['fixed copies', stored, (b) => (b.proper_policy.mode = 'ignore')],
		['fixed copies age', full, (b) => (b.proper_policy.max_age_days = 15)],
		['a tag', stored, (b) => (b.tags = ['a'])],
		['a size', stored, (b) => (b.size_limits['*'].max += 1)],
		['a step size', stored, (b) => (b.size_limits['1080p_web'] = { min: 0, max: 9, per_minute: true })]
	];
	it.each(other)('%s', (_, from, edit) => {
		const b = from();
		edit(b);
		expect(rulesKey(b)).not.toBe(rulesKey(from()));
	});

	it('leaves the form as it was', () => {
		const b = full();
		rulesKey(b);
		expect(b).toEqual(full());
	});
});
