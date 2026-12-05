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

test('test_pr_without_release_is_new_and_in_review', () => {
  assert.deepEqual(place({ isPR: true, milestone: null }), { dashboard: 'New', roadmap: 'In review' });
  assert.deepEqual(place({ isPR: true, milestone: { title: 'Later', state: 'OPEN' } }), { dashboard: 'New', roadmap: 'In review' });
});

test('test_pr_in_release_is_fixing', () => {
  assert.deepEqual(place({ isPR: true, milestone: rel }), { dashboard: 'Fixing', roadmap: 'Fixing' });
});

test('test_issue_follows_desk_and_roadmap_fields', () => {
  assert.deepEqual(place({ isPR: false, desk: 'Reply', roadmap: 'Bugs' }), { dashboard: 'Reply', roadmap: 'Bugs' });
  assert.deepEqual(place({ isPR: false, desk: null, roadmap: null }), { dashboard: 'New', roadmap: null });
});

test('test_plan_adds_moves_archives_and_leaves_right_ones', () => {
  const open = [
    { id: 'A', isPR: false, desk: 'Bugs', roadmap: 'Bugs', label: 'a' },
    { id: 'B', isPR: true, milestone: rel, label: 'b' },
    { id: 'C', isPR: false, desk: 'New', roadmap: null, label: 'c' },
    { id: 'D', isPR: false, desk: 'Voting', roadmap: 'Voting', label: 'd' },
  ];
  const current = [
    { itemId: 'iB', contentId: 'B', open: true, status: 'In review' },
    { itemId: 'iD', contentId: 'D', open: true, status: 'Voting' },
    { itemId: 'iX', contentId: 'X', open: false, status: 'Fixing', label: 'x' },
    { itemId: 'iY', contentId: null, open: null, status: 'Planned' },
  ];
  const p = plan(open, current, 'roadmap');
  assert.deepEqual(p.add.map((a) => [a.contentId, a.status]), [['A', 'Bugs']]); // C has no Roadmap value: not added
  assert.deepEqual(p.move.map((m) => [m.itemId, m.status]), [['iB', 'Fixing']]);
  assert.deepEqual(p.archive.map((a) => a.itemId), ['iX']); // unreadable content is left alone
});

test('test_issue_without_roadmap_keeps_its_roadmap_card', () => {
  const p = plan([{ id: 'C', isPR: false, desk: 'New', roadmap: null }], [{ itemId: 'iC', contentId: 'C', open: true, status: 'Planned' }], 'roadmap');
  assert.deepEqual([p.add.length, p.move.length, p.archive.length], [0, 0, 0]);
});

function fake({ deny = false } = {}) {
  const writes = [];
  const project = (n) => ({
    id: `P${n}`,
    field: { id: `F${n}`, options: ['New', 'Reply', 'Waiting', 'Fixing', 'Bugs', 'Planned', 'Voting', 'In review'].map((name) => ({ id: `${n}-${name}`, name })) },
    items: { pageInfo: { hasNextPage: false }, nodes: [
      { id: `${n}-old`, fieldValueByName: { name: 'Fixing' }, content: { __typename: 'Issue', id: 'OLD', number: 9, state: 'CLOSED', repository: { nameWithOwner: 'HolyArrs/HolyArrs' } } },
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
      if (/search\(/.test(q)) return { rateLimit: { remaining: 5000 }, search: { pageInfo: { hasNextPage: false }, nodes: [
        { __typename: 'Issue', id: 'I1', number: 1, repository: { nameWithOwner: 'HolyArrs/HolyArrs' }, milestone: null,
          issueFieldValues: { nodes: [{ name: 'Reply', field: { id: DESK_FIELD } }, { name: 'Bugs', field: { id: ROADMAP_FIELD } }] } },
        { __typename: 'PullRequest', id: 'PR1', number: 18, repository: { nameWithOwner: 'HolyArrs/HolyArrs-Plugins' }, milestone: null },
      ] } };
      if (/projectV2\(number/.test(q)) return { organization: { projectV2: project(v.n) } };
      throw new Error('unexpected query');
    },
  };
}

test('test_sync_writes_both_projects', async () => {
  const gh = fake();
  const r = await syncProjects(gh, { log: () => {} });
  assert.deepEqual(r, { Dashboard: { added: 2, moved: 0, archived: 1 }, Roadmap: { added: 2, moved: 0, archived: 1 } });
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && w[2] === '1-Reply'));
  assert.ok(gh.writes.some((w) => w[0] === 'updateProjectV2ItemFieldValue' && w[2] === '2-In review'));
  assert.ok(gh.writes.some((w) => w[0] === 'archiveProjectV2Item' && w[2] === '1-old'));
});

test('test_sync_dry_writes_nothing', async () => {
  const gh = fake();
  await syncProjects(gh, { dry: true, log: () => {} });
  assert.equal(gh.writes.length, 0);
});

test('test_sync_missing_permission_names_it', async () => {
  await assert.rejects(syncProjects(fake({ deny: true }), { log: () => {} }), /Projects \(write\)/);
});
