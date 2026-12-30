// Project placement rules and the sync against a fake GitHub client.
import test from 'node:test';
import assert from 'node:assert/strict';
import { place, plan, isRelease, syncProjects, prStatus } from './projects.mjs';
import { DESK_FIELD, ROADMAP_FIELD } from './decide.mjs';

const rel = { title: '1.3.26', state: 'OPEN' };

test('test_release_milestone_only_open_version_numbers', () => {
  assert.equal(isRelease(rel), true);
  assert.equal(isRelease({ title: 'Later', state: 'OPEN' }), false);
  assert.equal(isRelease({ title: '1.3.25', state: 'CLOSED' }), false);
  assert.equal(isRelease(null), false);
});

const MAIN = 'HolyArrs/HolyArrs';

// A triaged pull request: assigned, one area label, quiet.
const pr = (over = {}) => ({ isPR: true, title: 'Shows: fix a thing', headRef: 'fix/1-thing', isDraft: false, assignees: ['CoderLuii'], labels: ['📺 Shows', '🧪 Testing'], milestone: null, comments: [], reviews: [], ...over });
const at = (h) => `2026-12-0${h}T00:00:00Z`;

test('test_pr_on_roadmap_matches_dashboard', () => {
  assert.deepEqual(place(pr()), { dashboard: 'Planned', roadmap: 'Planned', fieldOnly: false });
  assert.deepEqual(place(pr({ milestone: { title: 'Later', state: 'OPEN' } })), { dashboard: 'Planned', roadmap: 'Planned', fieldOnly: false });
  // Desk words show publicly as New and Needs info.
  assert.deepEqual(place(pr({ comments: [{ author: 'someone', isBot: false, createdAt: at(1) }] })), { dashboard: 'Reply', roadmap: 'New', fieldOnly: false });
  assert.deepEqual(place(pr({ isDraft: true })), { dashboard: 'Waiting', roadmap: 'Needs info', fieldOnly: false });
  assert.deepEqual(place(pr({ milestone: rel })), { dashboard: 'Scheduled', roadmap: 'Scheduled', fieldOnly: false });
});

test('test_pr_our_release_and_merge_back_off_the_board', () => {
  assert.equal(prStatus(pr({ title: 'Release 1.3.33', headRef: 'release/1.3.33' })), null);
  assert.equal(prStatus(pr({ title: 'Merge back release 1.3.32', headRef: 'release/1.3.32' })), null);
  assert.equal(prStatus(pr({ title: 'Something', headRef: 'release/1.3.40' })), null);
  assert.equal(prStatus(pr({ title: 'Releases: read a season name' })), 'Planned');
  assert.deepEqual(place(pr({ title: 'Release 1.3.33', milestone: rel })), { dashboard: null, roadmap: null, fieldOnly: false });
});

test('test_pr_new_without_assignee_or_area', () => {
  assert.equal(prStatus(pr({ assignees: [] })), 'New');
  assert.equal(prStatus(pr({ labels: ['🧪 Testing', '⚠️ Breaking'] })), 'New');
  assert.equal(prStatus(pr({ labels: [] })), 'New');
  assert.equal(prStatus(pr({ labels: ['🧰 Maintenance'] })), 'Planned');
  // New wins over Reply.
  assert.equal(prStatus(pr({ assignees: [], comments: [{ author: 'someone', createdAt: at(2) }] })), 'New');
});

test('test_pr_reply_when_someone_else_spoke_last', () => {
  assert.equal(prStatus(pr({ comments: [{ author: 'CoderLuii', createdAt: at(1) }, { author: 'someone', createdAt: at(2) }] })), 'Reply');
  assert.equal(prStatus(pr({ comments: [{ author: 'someone', createdAt: at(1) }, { author: 'CoderLuii', createdAt: at(2) }] })), 'Planned');
  // Bot comments after theirs don't answer them; a review with text counts as talk.
  assert.equal(prStatus(pr({ comments: [{ author: 'someone', createdAt: at(1) }, { author: 'holyarrs-bot[bot]', isBot: true, createdAt: at(2) }] })), 'Reply');
  assert.equal(prStatus(pr({ comments: [{ author: 'someone', createdAt: at(1) }], reviews: [{ author: 'CoderLuii', state: 'COMMENTED', body: 'Looks fine', submittedAt: at(2) }] })), 'Planned');
  // Reply wins over draft and requested changes.
  assert.equal(prStatus(pr({ isDraft: true, comments: [{ author: 'someone', createdAt: at(3) }] })), 'Reply');
});

test('test_pr_waiting_when_draft_or_changes_requested', () => {
  assert.equal(prStatus(pr({ isDraft: true })), 'Waiting');
  assert.equal(prStatus(pr({ isDraft: true, milestone: rel })), 'Scheduled');
  assert.equal(prStatus(pr({ reviews: [{ author: 'CoderLuii', state: 'CHANGES_REQUESTED', body: '', submittedAt: at(1) }] })), 'Waiting');
  // A later approval replaces it; someone else's review doesn't count.
  assert.equal(prStatus(pr({ reviews: [{ author: 'CoderLuii', state: 'CHANGES_REQUESTED', body: '', submittedAt: at(1) }, { author: 'CoderLuii', state: 'APPROVED', body: '', submittedAt: at(2) }] })), 'Planned');
  assert.equal(prStatus(pr({ reviews: [{ author: 'other', state: 'CHANGES_REQUESTED', body: '', submittedAt: at(1) }, { author: 'CoderLuii', state: 'APPROVED', body: '', submittedAt: at(2) }] })), 'Planned');
});

test('test_pr_scheduled_on_release_else_planned', () => {
  assert.equal(prStatus(pr({ milestone: rel })), 'Scheduled');
  assert.equal(prStatus(pr({ milestone: { title: 'Later', state: 'OPEN' } })), 'Planned');
  assert.equal(prStatus(pr()), 'Planned');
});

test('test_dashboard_drops_open_release_pr_card', () => {
  const open = [pr({ id: 'R', title: 'Release 1.3.33', label: 'r' })];
  const p = plan(open, [{ itemId: 'iR', contentId: 'R', open: true, status: 'New', label: 'r' }], 'dashboard');
  assert.deepEqual(p.archive.map((a) => a.itemId), ['iR']);
  assert.deepEqual(p.add, []);
});

test('test_main_repo_issue_mirrors_fields', () => {
  assert.deepEqual(place({ isPR: false, repo: MAIN, desk: 'Reply', roadmap: 'Bugs' }), { dashboard: 'Reply', roadmap: 'Bugs', fieldOnly: false });
  // Waiting on the reporter: public board shows Needs info, whatever the stage.
  assert.deepEqual(place({ isPR: false, repo: MAIN, desk: 'Waiting', roadmap: 'Scheduled', labels: ['❓ Needs info'] }), { dashboard: 'Waiting', roadmap: 'Needs info', fieldOnly: false });
  assert.deepEqual(place({ isPR: false, repo: MAIN, desk: 'Reply', roadmap: 'Bugs', labels: ['❓ Needs info'] }), { dashboard: 'Reply', roadmap: 'Needs info', fieldOnly: false });
  // Untriaged stays New; no label stays on its stage.
  assert.deepEqual(place({ isPR: false, repo: MAIN, desk: 'New', roadmap: null, labels: ['❓ Needs info'] }), { dashboard: 'New', roadmap: 'New', fieldOnly: false });
  assert.deepEqual(place({ isPR: false, repo: MAIN, desk: 'Scheduled', roadmap: 'Scheduled', labels: ['🔧 Fixing'] }), { dashboard: 'Scheduled', roadmap: 'Scheduled', fieldOnly: false });
  assert.deepEqual(place({ isPR: false, repo: MAIN, desk: null, roadmap: null }), { dashboard: 'New', roadmap: 'New', fieldOnly: false });
});

test('test_other_repo_issue_follows_fields_by_status', () => {
  assert.deepEqual(place({ isPR: false, repo: 'HolyArrs/HolyArrs-Plugins', desk: 'Reply', roadmap: null }), { dashboard: 'Reply', roadmap: 'New', fieldOnly: false }); // every open public issue shows on the Roadmap
  assert.deepEqual(place({ isPR: false, repo: 'HolyArrs/HolyArrs-Plugins', desk: null, roadmap: null }), { dashboard: 'New', roadmap: 'New', fieldOnly: false });
});

test('test_roadmap_status_mirrors_roadmap_field', () => {
  const open = [
    { id: 'A', isPR: false, repo: MAIN, roadmap: 'Bugs', label: 'a' },
    { id: 'C', isPR: false, repo: MAIN, roadmap: null, label: 'c' },
    { id: 'D', isPR: false, repo: MAIN, roadmap: 'Voting', label: 'd' },
    { id: 'B', isPR: true, milestone: rel, label: 'b' },
  ];
  const current = [
    { itemId: 'iD', contentId: 'D', open: true, status: 'Planned' },
    { itemId: 'iB', contentId: 'B', open: true, status: 'In review' },
    { itemId: 'iX', contentId: 'X', open: false, status: 'Scheduled', label: 'x' },
    { itemId: 'iY', contentId: null, open: null, status: 'Planned' },
  ];
  const p = plan(open, current, 'roadmap');
  assert.deepEqual(p.add.map((x) => [x.contentId, x.status]), [['A', 'Bugs'], ['C', 'New']]); // C is untriaged: shown under New
  assert.deepEqual(p.move.map((x) => [x.itemId, x.status]), [['iD', 'Voting'], ['iB', 'New']]); // PR B is untriaged: New on both boards
  assert.deepEqual(p.archive.map((x) => x.itemId), ['iX']); // unreadable content is left alone
});

test('test_dashboard_status_mirrors_desk_for_every_issue', () => {
  const open = [
    { id: 'M', isPR: false, repo: MAIN, desk: 'Reply', label: 'm' },
    { id: 'N', isPR: false, repo: MAIN, desk: 'New', label: 'n' },
    { ...pr({ milestone: rel }), id: 'B', label: 'b' },
    { id: 'O', isPR: false, repo: 'HolyArrs/HolyArrs-Plugins', desk: 'Reply', label: 'o' },
  ];
  const current = [
    { itemId: 'iM', contentId: 'M', open: true, status: 'New' },
    { itemId: 'iB', contentId: 'B', open: true, status: 'New' },
  ];
  const p = plan(open, current, 'dashboard');
  assert.deepEqual(p.add.map((x) => [x.contentId, x.status]), [['N', 'New'], ['O', 'Reply']]);
  assert.deepEqual(p.move.map((x) => [x.itemId, x.status]), [['iM', 'Reply'], ['iB', 'Scheduled']]); // Status follows Desk
  assert.deepEqual(p.archive, []);
});

function fake({ deny = false } = {}) {
  const writes = [];
  const project = (n) => ({
    id: `P${n}`,
    field: { id: `F${n}`, options: ['New', 'Reply', 'Waiting', 'Scheduled', 'Bugs', 'Planned', 'Voting', 'In review', 'Scheduled'].map((name) => ({ id: `${n}-${name}`, name })) },
    items: { pageInfo: { hasNextPage: false }, nodes: [
      { id: `${n}-old`, fieldValueByName: { name: 'Scheduled' }, content: { __typename: 'Issue', id: 'OLD', number: 9, state: 'CLOSED', repository: { nameWithOwner: 'HolyArrs/HolyArrs' } } },
    ] },
  });
  return {
    writes,
    async graphql(q, v) {
      if (/^\s*mutation/.test(q)) {
        if (deny) { const e = new Error('Resource not accessible by integration'); throw e; }
        writes.push([q.match(/(\w+)\(input/)[1], v.p, v.o ?? v.c ?? v.i]);
        return { addProjectV2ItemById: { item: { id: 'new' } } };
      }
      if (/search\(/.test(q) && /is:closed/.test(v.q)) return { rateLimit: { remaining: 5000 }, search: { pageInfo: { hasNextPage: false }, nodes: [
        { __typename: 'Issue', id: 'OLD', number: 9, repository: { nameWithOwner: 'HolyArrs/HolyArrs', isPrivate: false }, milestone: null,
          issueFieldValues: { nodes: [{ name: 'Reply', field: { id: DESK_FIELD } }] } },
        { __typename: 'Issue', id: 'DONE', number: 8, repository: { nameWithOwner: 'HolyArrs/HolyArrs', isPrivate: false }, milestone: null, issueFieldValues: { nodes: [] } },
      ] } };
      if (/search\(/.test(q)) return { rateLimit: { remaining: 5000 }, search: { pageInfo: { hasNextPage: false }, nodes: [
        { __typename: 'Issue', id: 'I1', number: 1, repository: { nameWithOwner: 'HolyArrs/HolyArrs', isPrivate: false }, milestone: null,
          issueFieldValues: { nodes: [{ name: 'Reply', field: { id: DESK_FIELD } }, { name: 'Bugs', field: { id: ROADMAP_FIELD } }] } },
        { __typename: 'PullRequest', id: 'PR1', number: 18, repository: { nameWithOwner: 'HolyArrs/HolyArrs-Plugins', isPrivate: false }, milestone: null },
      ] } };
      if (/projectV2\(number/.test(q)) return { organization: { projectV2: project(v.n) } };
      throw new Error('unexpected query');
    },
  };
}

test('test_sync_writes_both_projects', async () => {
  const gh = fake();
  const r = await syncProjects(gh, { log: () => {} });
  // Both boards hold the PR and the open issue; the closed issue still in Reply stays on the
  // Dashboard (moved to Reply) and comes off the Roadmap.
  assert.deepEqual(r, { Dashboard: { added: 2, moved: 1, archived: 0 }, Roadmap: { added: 2, moved: 0, archived: 1 } });
  assert.ok(gh.writes.some((w) => w[0] === 'archiveProjectV2Item' && w[2] === '2-old'));
  assert.ok(!gh.writes.some((w) => w[0] === 'archiveProjectV2Item' && w[2] === '1-old'));
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && w[1] === 'P1' && w[2] === '1-Reply'));
  assert.ok(gh.writes.some((w) => w[0] === 'addProjectV2ItemById' && w[1] === 'P2' && w[2] === 'I1'));
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && w[2] === '2-Planned')); // the unlabelled Plugins PR sorts itself
});

test('test_sync_dry_writes_nothing', async () => {
  const gh = fake();
  await syncProjects(gh, { dry: true, log: () => {} });
  assert.equal(gh.writes.length, 0);
});

test('test_sync_missing_permission_names_it', async () => {
  await assert.rejects(syncProjects(fake({ deny: true }), { log: () => {} }), /Projects \(write\)/);
});

test('test_closed_issue_comes_off_both_boards_even_in_reply', () => {
  // Closed items are never in the open list, so a closed card (Desk Reply or not) is archived on both boards.
  for (const which of ['dashboard', 'roadmap']) {
    const p = plan([], [{ itemId: 'iC', contentId: 'C', open: false, status: 'New' }], which);
    assert.deepEqual(p.archive.map((a) => a.itemId), ['iC']);
    assert.deepEqual(p.move, []);
  }
});

test('test_private_repo_never_reaches_roadmap', () => {
  assert.equal(place({ isPR: false, repo: 'HolyArrs/secret', private: true, desk: 'New', roadmap: 'Planned' }).roadmap, null);
  assert.equal(place({ isPR: true, repo: 'HolyArrs/secret', private: true, milestone: rel }).roadmap, null);
  assert.equal(place({ isPR: false, repo: 'HolyArrs/secret', private: true, desk: 'Reply', roadmap: null }).dashboard, 'Reply');
});

test('test_roadmap_drops_open_card_that_no_longer_belongs', () => {
  const open = [{ id: 'P', isPR: false, repo: 'HolyArrs/secret', private: true, desk: 'Bugs', roadmap: 'Bugs', label: 'p' }];
  const current = [
    { itemId: 'iP', contentId: 'P', open: true, status: 'Bugs', label: 'p' },
    { itemId: 'iD', contentId: null, open: null, status: 'Planned' }, // draft card stays
  ];
  assert.deepEqual(plan(open, current, 'roadmap').archive.map((x) => x.itemId), ['iP']);
  assert.deepEqual(plan(open, current, 'dashboard').archive, []);
});

test('test_public_issue_with_no_roadmap_value_shows_new', () => {
  assert.equal(place({ isPR: false, repo: MAIN, desk: 'Planned', roadmap: null }).roadmap, 'New');
  assert.equal(place({ isPR: false, repo: MAIN, desk: 'Waiting', roadmap: null }).roadmap, 'New');
});

test('test_unknown_status_skips_item_not_whole_sync', async () => {
  const { syncProjects } = await import('./projects.mjs');
  const opts = [{ id: 'oN', name: 'New' }, { id: 'oR', name: 'Reply' }];
  const github = { graphql: async (q, v) => {
    if (q.includes('search(')) return { rateLimit: { remaining: 5000 }, search: { pageInfo: { hasNextPage: false }, nodes: v.q.includes('is:closed') ? [] : [
      { __typename: 'Issue', id: 'I1', number: 1, repository: { nameWithOwner: MAIN, isPrivate: false }, issueFieldValues: { nodes: [{ name: 'Later', field: { id: DESK_FIELD } }] } },
      { __typename: 'Issue', id: 'I2', number: 2, repository: { nameWithOwner: MAIN, isPrivate: false }, issueFieldValues: { nodes: [] } },
    ] } };
    if (q.includes('projectV2(number')) return { organization: { projectV2: { id: 'P', field: { id: 'F', options: opts }, items: { pageInfo: { hasNextPage: false }, nodes: [] } } } };
    throw new Error('dry run must not write');
  } };
  const logs = [];
  const r = await syncProjects(github, { dry: true, log: (s) => logs.push(s) });
  assert.equal(r.Dashboard.added, 1); // I2 added; I1 skipped
  assert.ok(logs.some((l) => /skip .*#1, no Status option "Later"/.test(l)));
});

test('test_every_org_repo_is_on_the_boards', () => {
  for (const repo of ['HolyArrs/HolyArrs-Templates', 'HolyArrs/.github', 'HolyArrs/HolyArrs-Themes']) {
    assert.equal(place({ isPR: false, repo, desk: 'New' }).dashboard, 'New');
    assert.equal(place({ isPR: true, repo, title: 'x', assignees: [], labels: [] }).dashboard, 'Planned');
  }
});

test('an issue in another repo takes its Status from its stage label, and a hand-set Desk wins', () => {
  const it = (over = {}) => ({ isPR: false, repo: 'HolyArrs/HolyArrs-Indexers', title: 'Site broken', desk: null, roadmap: null, assignees: ['CoderLuii'], labels: ['site broken'], milestone: null, comments: [], ...over });
  const where = (over) => { const p = place(it(over)); return [p.dashboard, p.roadmap]; };
  assert.deepEqual(where(), ['Bugs', 'Bugs']);
  assert.deepEqual(where({ labels: [] }), ['New', 'New']);
  assert.deepEqual(where({ assignees: [] }), ['Bugs', 'Bugs']);
  assert.deepEqual(where({ labels: ['❓ Needs info'] }), ['Waiting', 'Needs info']);
  assert.deepEqual(where({ labels: ['👍 Confirmed'] }), ['Bugs', 'Bugs']);
  assert.deepEqual(where({ labels: ['🔧 Fixing'] }), ['Bugs', 'Bugs']);
  assert.deepEqual(where({ labels: ['🙋 Requests'] }), ['Voting', 'Voting']);
  assert.deepEqual(where({ labels: ['🙋 Requests'], comments: [{ author: 'someone', isBot: false, createdAt: at(1) }] }), ['Reply', 'New']);
  assert.deepEqual(where({ milestone: rel }), ['Scheduled', 'Scheduled']);
  assert.deepEqual(where({ desk: 'Voting', roadmap: 'Voting' }), ['Voting', 'Voting']);
  // The main repo still follows its fields only.
  assert.deepEqual(where({ repo: MAIN }), ['New', 'New']);
});

test('a pull request in an add-on repo sorts itself, with no label or assignee needed', () => {
  const where = (over = {}) => { const p = place(pr({ repo: 'HolyArrs/HolyArrs-Plugins', labels: [], assignees: [], ...over })); return [p.dashboard, p.roadmap]; };
  const theirs = { author: 'someone', isBot: false, createdAt: at(1) };
  assert.deepEqual(where(), ['Planned', 'Planned']);
  for (const l of ['👍 Confirmed', '🔧 Fixing', '⛔ Blocked', '🙋 Requests']) assert.deepEqual(where({ labels: [l] }), ['Planned', 'Planned']);
  assert.deepEqual(where({ isDraft: true }), ['Waiting', 'Needs info']);
  assert.deepEqual(where({ labels: ['❓ Needs info'] }), ['Waiting', 'Needs info']);
  assert.deepEqual(where({ reviews: [{ author: 'CoderLuii', state: 'CHANGES_REQUESTED', body: '', submittedAt: at(1) }] }), ['Waiting', 'Needs info']);
  assert.deepEqual(where({ comments: [theirs] }), ['Reply', 'New']);
  assert.deepEqual(where({ comments: [theirs, { author: 'CoderLuii', createdAt: at(2) }] }), ['Planned', 'Planned']);
  // The app repo still needs an assignee and an area label.
  assert.deepEqual(where({ repo: MAIN }), ['New', 'New']);
  assert.deepEqual(where({ repo: MAIN, assignees: ['CoderLuii'], labels: ['👍 Confirmed'] }), ['New', 'New']);
});

test('an issue in an add-on repo sorts itself by the label or type its form sets', () => {
  const where = (over = {}) => { const p = place({ isPR: false, repo: 'HolyArrs/HolyArrs-Plugins', title: 'x', desk: null, roadmap: null, assignees: [], labels: [], type: null, milestone: null, comments: [], ...over }); return [p.dashboard, p.roadmap]; };
  assert.deepEqual(where({ type: 'Bug' }), ['Bugs', 'Bugs']);
  assert.deepEqual(where({ labels: ['site broken'] }), ['Bugs', 'Bugs']);
  assert.deepEqual(where({ type: 'Feature' }), ['Voting', 'Voting']);
  assert.deepEqual(where({ type: 'Idea' }), ['Voting', 'Voting']);
  assert.deepEqual(where({ labels: ['site request'] }), ['Voting', 'Voting']);
  assert.deepEqual(where({ type: 'Task' }), ['Planned', 'Planned']);
  assert.deepEqual(where({ type: 'Docs' }), ['Planned', 'Planned']);
  // A stage label a person set wins over the type.
  assert.deepEqual(where({ type: 'Bug', labels: ['❓ Needs info'] }), ['Waiting', 'Needs info']);
  assert.deepEqual(where({ type: 'Bug', labels: ['🙋 Requests'] }), ['Voting', 'Voting']);
  assert.deepEqual(where({ type: 'Bug', comments: [{ author: 'someone', isBot: false, createdAt: at(1) }] }), ['Reply', 'New']);
  // Nothing to go on.
  assert.deepEqual(where(), ['New', 'New']);
});

test('test_closed_issue_in_reply_stays_on_dashboard_off_roadmap', () => {
  const closed = { id: 'C', label: 'HolyArrs#5', repo: MAIN, isPR: false, desk: 'Reply', closedReply: true };
  assert.deepEqual(place(closed), { dashboard: 'Reply', roadmap: null, fieldOnly: false });
  const dash = plan([closed], [{ itemId: 'iC', contentId: 'C', open: false, status: null }, { itemId: 'iX', contentId: 'X', open: false, status: 'New' }], 'dashboard');
  assert.deepEqual(dash.move.map((m) => [m.itemId, m.status]), [['iC', 'Reply']]);
  assert.deepEqual(dash.archive.map((a) => a.itemId), ['iX']);
  const road = plan([closed], [{ itemId: 'rC', contentId: 'C', open: false, status: 'New' }], 'roadmap');
  assert.deepEqual(road.archive.map((a) => a.itemId), ['rC']);
  assert.deepEqual(plan([closed], [], 'roadmap').add, []);
});
