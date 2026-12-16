// Scenario tests for decide(): one per row of the Desk bot plan's matrix.
// Run: node --test .github/desk/
import test from 'node:test';
import assert from 'node:assert/strict';
import { decide, DESK_OPTIONS, isThanksOnly } from './decide.mjs';

const NOW = new Date('2026-12-04T12:00:00Z');
const daysAgo = (d) => new Date(NOW.getTime() - d * 86400000).toISOString();

// A tidy open bug: assigned, typed, one stage label, last word was ours.
const base = (over = {}) => ({
  isPR: false,
  gone: false,
  state: 'OPEN',
  stateReason: null,
  closedAt: null,
  locked: false,
  type: 'Bug',
  assignees: ['CoderLuii'],
  labels: ['👍 Confirmed', '📺 Shows'],
  milestone: null,
  currentDesk: null,
  lastComment: { author: 'CoderLuii', isBot: false, createdAt: daysAgo(1), body: 'On it.', hasMedia: false },
  lastManualDeskAt: null,
  lastCommentReactedByUs: false,
  ...over,
});
const them = (body = 'Still broken for me.', at = daysAgo(1), extra = {}) =>
  ({ author: 'someone', isBot: false, createdAt: at, body, hasMedia: false, ...extra });
const closed = (reason, over = {}) => base({ state: 'CLOSED', stateReason: reason, closedAt: daysAgo(5), ...over });

const check = (issue, want) => {
  const got = decide(issue, NOW);
  assert.deepEqual({ desk: got.desk, add: got.add, remove: got.remove }, want);
};

test('DESK_OPTIONS match the brief', () => {
  assert.deepEqual(DESK_OPTIONS, {
    New: 'IFSSO_kgDOBU5jPQ', Reply: 'IFSSO_kgDOBU5jPg', Bugs: 'IFSSO_kgDOBU5jPw', Planned: 'IFSSO_kgDOBU5jQA',
    Voting: 'IFSSO_kgDOBU5jQQ', Scheduled: 'IFSSO_kgDOBU5jQg', Waiting: 'IFSSO_kgDOBU5jQw',
  });
});

test('test_row_1 PR is untouched', () => check(base({ isPR: true, lastComment: them() }), { desk: undefined, add: [], remove: [] }));
test('test_row_1 deleted issue is untouched', () => check(base({ gone: true }), { desk: undefined, add: [], remove: [] }));

test('test_row_2 no assignee is New', () => check(base({ assignees: [], labels: ['📺 Shows'] }), { desk: 'New', add: [], remove: [] }));
test('test_row_2 no type is New', () => check(base({ type: null }), { desk: 'New', add: [], remove: [] }));
test('test_row_2 no stage label is New', () => check(base({ labels: ['📺 Shows'] }), { desk: 'New', add: [], remove: [] }));
test('test_row_2 New beats Reply', () => check(base({ assignees: [], labels: ['📺 Shows'], lastComment: them() }), { desk: 'New', add: [], remove: [] }));

test('test_row_3 someone else spoke last', () => check(base({ lastComment: them() }), { desk: 'Reply', add: [], remove: [] }));
test('test_row_3 deleted account counts as someone else', () =>
  check(base({ lastComment: them('hello?', daysAgo(1), { author: null }) }), { desk: 'Reply', add: [], remove: [] }));
test('test_row_3 no comments at all', () => check(base({ lastComment: null }), { desk: 'Bugs', add: [], remove: [] }));

test('test_row_4 Needs info is Waiting', () => check(base({ labels: ['❓ Needs info'] }), { desk: 'Waiting', add: [], remove: [] }));
test('test_row_4 reporter answers Needs info: Reply, label kept', () =>
  check(base({ labels: ['❓ Needs info'], lastComment: them('Here are the logs from today') }), { desk: 'Reply', add: [], remove: [] }));

test('test_row_5 Fixing label', () => check(base({ labels: ['🔧 Fixing'] }), { desk: 'Scheduled', add: [], remove: [] }));
test('test_row_5 Testing label', () => check(base({ labels: ['🧪 Testing'] }), { desk: 'Scheduled', add: [], remove: [] }));
test('test_row_5 release milestone', () => check(base({ milestone: '1.3.25' }), { desk: 'Scheduled', add: [], remove: [] }));
test('test_row_5 Later milestone is not Fixing', () => check(base({ milestone: 'Later' }), { desk: 'Bugs', add: [], remove: [] }));

test('test_row_6 Voting', () => check(base({ type: 'Feature', labels: ['🗳 Voting'] }), { desk: 'Voting', add: [], remove: [] }));
test('test_row_7 open bug', () => check(base(), { desk: 'Bugs', add: [], remove: [] }));
test('test_row_8 other open issue', () => check(base({ type: 'Feature', labels: ['🗓 Planned'] }), { desk: 'Planned', add: [], remove: [] }));

test('test_row_9 closed completed: Done, Desk cleared', () =>
  check(closed('COMPLETED', { currentDesk: 'Bugs' }), { desk: null, add: ['✅ Done'], remove: ['👍 Confirmed'] }));
test('test_row_9 already Done: nothing to add', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'] }), { desk: null, add: [], remove: [] }));

test('test_row_10 not planned: stage removed', () =>
  check(closed('NOT_PLANNED'), { desk: null, add: [], remove: ['👍 Confirmed'] }));
test('test_row_10 duplicate: stage removed', () =>
  check(closed('DUPLICATE', { labels: ['🗳 Voting', '🎬 Movies'] }), { desk: null, add: [], remove: ['🗳 Voting'] }));

test('test_row_11 closed, someone else commented after closing', () =>
  check(closed('COMPLETED', { lastComment: them('Still happens on 1.3.24', daysAgo(2)) }), { desk: 'Reply', add: ['✅ Done'], remove: ['👍 Confirmed'] }));
test('test_row_11 not planned, someone else after closing', () =>
  check(closed('NOT_PLANNED', { lastComment: them('Why was this closed', daysAgo(2)) }), { desk: 'Reply', add: [], remove: ['👍 Confirmed'] }));

test('test_row_12 closed, comment older than 30 days', () =>
  check(closed('COMPLETED', { closedAt: daysAgo(40), labels: ['✅ Done'], lastComment: them('Still happens', daysAgo(35)) }),
    { desk: null, add: [], remove: [] }));

test('test_row_12 closed long ago keeps its labels', () =>
  check(closed('COMPLETED', { closedAt: daysAgo(45), labels: ['🔧 Fixing'], lastComment: null }), { desk: null, add: [], remove: [] }));

test('test_row_13 reopened: Done becomes Confirmed', () =>
  check(base({ stateReason: 'REOPENED', justReopened: true, labels: ['✅ Done'] }), { desk: 'Bugs', add: ['👍 Confirmed'], remove: ['✅ Done'] }));

test('test_row_14 comment edited: recomputed from the real last comment', () =>
  check(base({ lastComment: them('edited: actually it still fails') }), { desk: 'Reply', add: [], remove: [] }));

test('test_row_15 two stage labels keep the most advanced', () =>
  check(base({ labels: ['👍 Confirmed', '🔧 Fixing', '📺 Shows'] }), { desk: 'Scheduled', add: [], remove: ['👍 Confirmed'] }));
test('test_row_15 Testing beats Fixing', () =>
  check(base({ labels: ['🔧 Fixing', '🧪 Testing'] }), { desk: 'Scheduled', add: [], remove: ['🔧 Fixing'] }));
test('test_row_15 Planned beats Voting', () =>
  check(base({ type: 'Feature', labels: ['🗳 Voting', '🗓 Planned'] }), { desk: 'Planned', add: [], remove: ['🗳 Voting'] }));

test('test_row_16 locked issue is still updated', () =>
  check(base({ locked: true, lastComment: them() }), { desk: 'Reply', add: [], remove: [] }));

test('test_row_17 thanks-only is not Reply', () => check(base({ lastComment: them('thanks!') }), { desk: 'Bugs', add: [], remove: [] }));
test('test_row_17 thanks-only after closing is not Reply', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'], lastComment: them('Thank you 🙏', daysAgo(1)) }), { desk: null, add: [], remove: [] }));

test('test_row_18 manual Desk respected', () =>
  check(base({ currentDesk: 'Planned', lastComment: them('ok', daysAgo(3)), lastManualDeskAt: daysAgo(2) }),
    { desk: undefined, add: [], remove: [] }));
test('test_row_18 newer comment after a manual move recomputes', () =>
  check(base({ currentDesk: 'Planned', lastComment: them('still broken', daysAgo(1)), lastManualDeskAt: daysAgo(2) }),
    { desk: 'Reply', add: [], remove: [] }));

test('test_row_19 CoderLuii reacted: answered', () =>
  check(base({ lastComment: them('Here is the log you asked for'), lastCommentReactedByUs: true }), { desk: 'Bugs', add: [], remove: [] }));

test('test_row_20 open thanks stays in its real column, never closed', () => {
  const got = decide(base({ labels: ['🔧 Fixing'], lastComment: them('works now, thanks') }), NOW);
  assert.equal(got.desk, 'Scheduled');
  assert.deepEqual(got.add, []);
});

test('test_row_21 unknown Desk value is untouched and warned', () => {
  const got = decide(base({ currentDesk: 'Someday' }), NOW);
  assert.equal(got.desk, undefined);
  assert.match(got.warn, /Someday/);
});

test('test_row_22 open with Building is Fixing', () => check(base({ labels: ['🔨 Building'] }), { desk: 'Scheduled', add: [], remove: [] }));
test('test_row_22 open with Done is Fixing', () => check(base({ labels: ['✅ Done'] }), { desk: 'Scheduled', add: [], remove: [] }));

test('test_row_23 transferred away is untouched', () => check(base({ gone: true, lastComment: them() }), { desk: undefined, add: [], remove: [] }));

test('test_row_24 closed, other comment before closing: cleared', () =>
  check(closed('COMPLETED', { lastComment: them('still broken', daysAgo(6)) }), { desk: null, add: ['✅ Done'], remove: ['👍 Confirmed'] }));

// Review Focus
test('test_idempotent_second_pass', () => {
  const issue = closed('COMPLETED', { labels: ['👍 Confirmed', '🔧 Fixing'], currentDesk: 'Scheduled' });
  const first = decide(issue, NOW);
  const labels = issue.labels.filter((l) => !first.remove.includes(l)).concat(first.add);
  const second = decide({ ...issue, labels, currentDesk: first.desk }, NOW);
  assert.deepEqual({ add: second.add, remove: second.remove }, { add: [], remove: [] });
  assert.equal(second.desk, null);
  const open = base({ labels: ['👍 Confirmed', '🧪 Testing'] });
  const a = decide(open, NOW);
  const b = decide({ ...open, labels: open.labels.filter((l) => !a.remove.includes(l)).concat(a.add), currentDesk: a.desk }, NOW);
  assert.deepEqual([b.add, b.remove, b.desk], [[], [], 'Scheduled']);
});
test('test_bot_comment_ignored', () =>
  check(base({ lastComment: them('Please agree to the CLA', daysAgo(1), { author: 'holyarrs-bot[bot]', isBot: true }) }), { desk: 'Bugs', add: [], remove: [] }));
test('test_bot_comment_ignored by login only', () =>
  check(base({ lastComment: them('lock notice', daysAgo(1), { author: 'github-actions[bot]' }) }), { desk: 'Bugs', add: [], remove: [] }));
test('test_deleted_comment_falls_back', () =>
  // The newest comment was deleted, so the runner passes the one before it: ours.
  check(base({ lastComment: { author: 'CoderLuii', isBot: false, createdAt: daysAgo(3), body: 'Fixed in 1.3.25', hasMedia: false } }), { desk: 'Bugs', add: [], remove: [] }));
test('test_thanks_only_ignored', () => check(base({ lastComment: them('Thanks!') }), { desk: 'Bugs', add: [], remove: [] }));
test('test_thanks_with_problem_is_reply', () => check(base({ lastComment: them('Thanks, but it still crashes') }), { desk: 'Reply', add: [], remove: [] }));
test('test_thanks_same_thing_is_reply', () => check(base({ lastComment: them('Thanks. Tried 1.3.22, same thing.') }), { desk: 'Reply', add: [], remove: [] }));
test('test_thanks_with_screenshot_is_reply', () => check(base({ lastComment: them('thanks', daysAgo(1), { hasMedia: true }) }), { desk: 'Reply', add: [], remove: [] }));
test('test_long_thanks_is_reply', () =>
  check(base({ lastComment: them('Thanks so much for looking into this one, really appreciate it a lot') }), { desk: 'Reply', add: [], remove: [] }));
test('test_reporter_reaction_ignored', () =>
  // The runner only sets lastCommentReactedByUs for CoderLuii's reactions; a reporter's 👍 leaves it false.
  check(base({ lastComment: them('Here is the log'), lastCommentReactedByUs: false }), { desk: 'Reply', add: [], remove: [] }));
test('test_manual_desk_respected', () =>
  check(base({ currentDesk: 'Voting', lastComment: them('any update', daysAgo(2)), lastManualDeskAt: daysAgo(1) }), { desk: undefined, add: [], remove: [] }));
test('test_bot_field_event_not_manual', () =>
  // A bot write leaves lastManualDeskAt null, so the value is recomputed.
  check(base({ currentDesk: 'Voting', lastComment: them('any update', daysAgo(2)), lastManualDeskAt: null }), { desk: 'Reply', add: [], remove: [] }));
test('test_manual_then_close_clears', () =>
  check(closed('COMPLETED', { currentDesk: 'Planned', lastManualDeskAt: daysAgo(6) }), { desk: null, add: ['✅ Done'], remove: ['👍 Confirmed'] }));
test('test_works_now_is_thanks', () => {
  assert.equal(isThanksOnly('works now, thanks', false), true);
  assert.equal(isThanksOnly('no, thanks', false), true); // "no" alone is not a problem word
  assert.equal(isThanksOnly('thanks, no luck though', false), false);
  assert.equal(isThanksOnly('ty ❤️', false), true);
  assert.equal(isThanksOnly('thanks, see https://x.y/z', false), false);
  assert.equal(isThanksOnly('thanks `x`', false), false);
  assert.equal(isThanksOnly('it didn’t work, thanks', false), false);
  assert.equal(isThanksOnly('ok', false), false);
});

// Review fixes, round 1
test('test_row_21_before_row_12 unknown Desk on an old closed reply stays', () => {
  const got = decide(closed('COMPLETED', { closedAt: daysAgo(40), labels: ['✅ Done'], currentDesk: 'Someday', lastComment: them('Still happens', daysAgo(35)) }), NOW);
  assert.equal(got.desk, undefined);
  assert.match(got.warn, /Someday/);
});
test('test_row_13_only_on_reopen_event', () =>
  // stateReason REOPENED without the reopened event (e.g. the sweep): Done stays, row 22.
  check(base({ stateReason: 'REOPENED', labels: ['✅ Done'] }), { desk: 'Scheduled', add: [], remove: [] }));
test('test_force_ignores_manual_desk', () =>
  check(base({ labels: ['🔧 Fixing'], currentDesk: 'Planned', lastComment: { author: 'CoderLuii', isBot: false, createdAt: daysAgo(3), body: 'On it.', hasMedia: false }, lastManualDeskAt: daysAgo(2), force: true }),
    { desk: 'Scheduled', add: [], remove: [] }));
test('test_thanks_with_question_words_is_reply', () => {
  assert.equal(isThanksOnly('thanks! any eta for the arm image', false), false);
  for (const w of ['any', 'when', 'how', 'eta', 'also', 'could', 'can you', 'please']) assert.equal(isThanksOnly(`thanks ${w} x`, false), false, w);
  assert.equal(isThanksOnly('thanks, works now', false), true);
});

// Roadmap field (public): the stage without the "who answers next" layers.
const roadmap = (issue) => decide(issue, NOW).roadmap;
test('test_roadmap_options_match', async () => {
  const { ROADMAP_OPTIONS, ROADMAP_FIELD } = await import('./decide.mjs');
  assert.equal(ROADMAP_FIELD, 'IFSS_kgDOAwfbSA');
  assert.deepEqual(ROADMAP_OPTIONS, { Scheduled: 'IFSSO_kgDOBU6cng', Bugs: 'IFSSO_kgDOBU6cnw', Planned: 'IFSSO_kgDOBU6coA', Voting: 'IFSSO_kgDOBU6coQ' });
});
test('test_roadmap_reply_on_release_milestone_is_fixing', () => {
  const d = decide(base({ milestone: '1.3.30', lastComment: them() }), NOW);
  assert.equal(d.desk, 'Reply');
  assert.equal(d.roadmap, 'Scheduled');
});
test('test_roadmap_untriaged_has_no_public_stage', () => {
  const d = decide(base({ type: null }), NOW);
  assert.equal(d.desk, 'New');
  assert.equal(d.roadmap, null);
});
test('test_roadmap_needs_info_bug_is_bugs', () => {
  const d = decide(base({ labels: ['❓ Needs info'] }), NOW);
  assert.equal(d.desk, 'Waiting');
  assert.equal(d.roadmap, 'Bugs');
});
test('test_roadmap_voting_and_planned', () => {
  assert.equal(roadmap(base({ type: 'Feature', labels: ['🗳 Voting'] })), 'Voting');
  assert.equal(roadmap(base({ type: 'Feature', labels: ['🗓 Planned'] })), 'Planned');
  assert.equal(roadmap(base({ labels: ['🔨 Building'] })), 'Scheduled');
});
test('test_roadmap_closed_is_cleared', () => {
  assert.equal(roadmap(closed('COMPLETED', { currentRoadmap: 'Scheduled' })), null);
  assert.equal(roadmap(closed('NOT_PLANNED', { closedAt: daysAgo(40), lastComment: them('x', daysAgo(35)) })), null);
});
test('test_roadmap_not_frozen_by_hand_moved_desk', () => {
  const d = decide(base({ labels: ['🔧 Fixing'], currentDesk: 'Planned', currentRoadmap: 'Planned', lastComment: them('ok', daysAgo(3)), lastManualDeskAt: daysAgo(2) }), NOW);
  assert.equal(d.desk, undefined);
  assert.equal(d.roadmap, 'Scheduled');
});
test('test_roadmap_unknown_value_untouched', () => {
  const d = decide(base({ currentRoadmap: 'Someday' }), NOW);
  assert.equal(d.roadmap, undefined);
  assert.match(d.warn, /Roadmap/);
  assert.equal(d.desk, 'Bugs');
});
test('test_roadmap_pr_untouched', () => assert.equal(roadmap(base({ isPR: true })), undefined));
test('test_roadmap_reopened_done_becomes_confirmed_bug', () =>
  assert.equal(roadmap(base({ justReopened: true, labels: ['✅ Done'] })), 'Bugs'));

// Auto-assign: an open issue with nobody assigned gets CoderLuii.
test('test_assign_open_unassigned', () => {
  const d = decide(base({ assignees: [] }), NOW);
  assert.deepEqual(d.assign, ['CoderLuii']);
  assert.equal(d.desk, 'Bugs'); // decided as if already assigned
});
test('test_assign_not_when_assigned', () => assert.deepEqual(decide(base({ assignees: ['someone'] }), NOW).assign, []));
test('test_assign_not_on_closed', () => assert.deepEqual(decide(closed('COMPLETED', { assignees: [] }), NOW).assign, []));
test('test_assign_not_on_pr', () => assert.deepEqual(decide(base({ isPR: true, assignees: [] }), NOW).assign, []));
test('test_assign_still_new_without_type', () => {
  const d = decide(base({ assignees: [], type: null }), NOW);
  assert.deepEqual([d.assign, d.desk], [['CoderLuii'], 'New']);
});

test('test_row_18_closed hand Desk move after closing is kept', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'], currentDesk: 'Reply', lastComment: them('still broken', daysAgo(6)), lastManualDeskAt: daysAgo(1) }), { desk: undefined, add: [], remove: [] }));
test('test_row_18_closed hand move before closing does not hold', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'], currentDesk: 'Reply', lastComment: them('still broken', daysAgo(6)), lastManualDeskAt: daysAgo(9) }), { desk: null, add: [], remove: [] }));

const us = (body, at) => ({ author: 'CoderLuii', isBot: false, createdAt: at, body, hasMedia: false });
test('test_row_18_closed our reply after a hand Reply clears the Desk', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'], currentDesk: 'Reply', lastComment: us('Glad it is sorted.', daysAgo(1)), lastManualDeskAt: daysAgo(2) }), { desk: null, add: [], remove: [] }));
test('test_row_18_closed their comment after a hand Waiting goes to Reply', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'], currentDesk: 'Waiting', lastComment: them('still broken', daysAgo(1)), lastManualDeskAt: daysAgo(2) }), { desk: 'Reply', add: [], remove: [] }));
test('test_row_18_closed thanks after a hand Reply clears the Desk', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'], currentDesk: 'Reply', lastComment: them('Thanks!', daysAgo(1)), lastManualDeskAt: daysAgo(2) }), { desk: null, add: [], remove: [] }));
test('test_row_18_closed hand move after the last comment still holds', () =>
  check(closed('COMPLETED', { labels: ['✅ Done'], currentDesk: 'Waiting', lastComment: us('Shipped.', daysAgo(3)), lastManualDeskAt: daysAgo(2) }), { desk: undefined, add: [], remove: [] }));

test('test_roadmap_follows_hand_held_desk', () => {
  // Untriaged issue moved to Planned by hand: the held Desk counts, so it gets a public stage.
  const up = decide(base({ type: null, labels: ['🗳 Voting'], currentDesk: 'Planned', lastComment: them('hi', daysAgo(3)), lastManualDeskAt: daysAgo(1) }), NOW);
  assert.equal(up.desk, undefined);
  assert.notEqual(up.roadmap, null);
  // Triaged issue moved back to New by hand: no public stage.
  const down = decide(base({ currentDesk: 'New', lastComment: them('hi', daysAgo(3)), lastManualDeskAt: daysAgo(1) }), NOW);
  assert.equal(down.desk, undefined);
  assert.equal(down.roadmap, null);
});

// Desk "Bugs": a confirmed bug not in a release yet, before Voting.
test('test_bugs_confirmed_bug_without_release', () => {
  check(base(), { desk: 'Bugs', add: [], remove: [] });
  check(base({ milestone: 'Later' }), { desk: 'Bugs', add: [], remove: [] });
  check(base({ milestone: '1.3.40' }), { desk: 'Scheduled', add: [], remove: [] });
  check(base({ labels: ['❓ Needs info'] }), { desk: 'Waiting', add: [], remove: [] });
  check(base({ type: 'Feature' }), { desk: 'Planned', add: [], remove: [] });
  assert.equal(decide(base()).roadmap, 'Bugs');
});
