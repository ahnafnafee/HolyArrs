// Project placement rules and the sync against a fake GitHub client.
import test from 'node:test';
import assert from 'node:assert/strict';
import { place, plan, isRelease, syncProjects } from './projects.mjs';
import { DESK_FIELD, ROADMAP_FIELD } from './decide.mjs';

const rel = { title: '1.3.26', state: 'OPEN' };

test('test_release_milestone_only_open_version_numbers', () => {
  assert.equal(isRelease(rel), true);
  assert.equal(isRelease({ title: 'Later', state: 'OPEN' }), false);
  assert.equal(isRelease({ title: '1.3.25', state: 'CLOSED' }), false);
  assert.equal(isRelease(null), false);
});

const MAIN = 'HolyArrs/HolyArrs';

test('test_pr_shows_on_both_projects', () => {
  assert.deepEqual(place({ isPR: true, milestone: null }), { dashboard: 'New', roadmap: 'New', fieldOnly: false });
  assert.deepEqual(place({ isPR: true, milestone: { title: 'Later', state: 'OPEN' } }), { dashboard: 'New', roadmap: 'New', fieldOnly: false });
  assert.deepEqual(place({ isPR: true, milestone: rel }), { dashboard: 'Scheduled', roadmap: 'Scheduled', fieldOnly: false });
});

test('test_main_repo_issue_mirrors_fields', () => {
  assert.deepEqual(place({ isPR: false, repo: MAIN, desk: 'Reply', roadmap: 'Bugs' }), { dashboard: 'Reply', roadmap: 'Bugs', fieldOnly: false });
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
  assert.deepEqual(p.move.map((x) => [x.itemId, x.status]), [['iD', 'Voting'], ['iB', 'Scheduled']]); // PR B is in a release
  assert.deepEqual(p.archive.map((x) => x.itemId), ['iX']); // unreadable content is left alone
});

test('test_dashboard_status_mirrors_desk_for_every_issue', () => {
  const open = [
    { id: 'M', isPR: false, repo: MAIN, desk: 'Reply', label: 'm' },
    { id: 'N', isPR: false, repo: MAIN, desk: 'New', label: 'n' },
    { id: 'B', isPR: true, milestone: rel, label: 'b' },
    { id: 'O', isPR: false, repo: 'HolyArrs/HolyArrs-Templates', desk: 'Reply', label: 'o' },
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
  // Dashboard: the PR and the issue; the closed issue still in Reply keeps its card, Status Reply. Roadmap: only the open issue.
  assert.deepEqual(r, { Dashboard: { added: 2, moved: 1, archived: 0 }, Roadmap: { added: 2, moved: 0, archived: 1 } });
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && w[2] === '1-Reply'));
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && /Bugs/.test(w[2])));
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && w[2] === '1-New'));
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && w[1] === 'P2'));
  assert.ok(gh.writes.some((w) => w[0] === 'addProjectV2ItemById' && w[1] === 'P2' && w[2] === 'I1'));
  assert.ok(gh.writes.some((w) => w[0] === 'archiveProjectV2Item' && w[2] === '2-old'));
  assert.ok(!gh.writes.some((w) => w[0] === 'archiveProjectV2Item' && w[2] === '1-old'));
});

test('test_sync_dry_writes_nothing', async () => {
  const gh = fake();
  await syncProjects(gh, { dry: true, log: () => {} });
  assert.equal(gh.writes.length, 0);
});

test('test_sync_missing_permission_names_it', async () => {
  await assert.rejects(syncProjects(fake({ deny: true }), { log: () => {} }), /Projects \(write\)/);
});

test('test_closed_issue_in_reply_stays_on_dashboard_as_reply', () => {
  const closed = { id: 'C', label: 'HolyArrs#5', repo: 'HolyArrs/HolyArrs', isPR: false, desk: 'Reply', closedReply: true };
  assert.deepEqual(place(closed), { dashboard: 'Reply', roadmap: null, fieldOnly: false });
  const dash = plan([closed], [{ itemId: 'iC', contentId: 'C', open: false, status: null }, { itemId: 'iX', contentId: 'X', open: false, status: 'New' }], 'dashboard');
  assert.deepEqual(dash.move.map((m) => [m.itemId, m.status]), [['iC', 'Reply']]);
  assert.deepEqual(dash.archive.map((a) => a.itemId), ['iX']);
  const road = plan([closed], [{ itemId: 'rC', contentId: 'C', open: false, status: 'Bugs' }], 'roadmap');
  assert.deepEqual(road.archive.map((a) => a.itemId), ['rC']);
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
