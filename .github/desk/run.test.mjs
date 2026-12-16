// run.mjs against a fake GitHub client: writes only what differs, Desk before
// labels, a missing permission stops before any label write, dry writes nothing.
import test from 'node:test';
import assert from 'node:assert/strict';
import { syncIssue, PERMISSION_HINT } from './run.mjs';
import { DESK_FIELD } from './decide.mjs';

const NOW = new Date('2026-12-04T12:00:00Z');

function node(over = {}) {
  return {
    __typename: 'Issue', id: 'I_1', number: 7, state: 'CLOSED', stateReason: 'COMPLETED', closedAt: '2026-12-03T00:00:00Z', locked: false,
    repository: { nameWithOwner: 'HolyArrs/HolyArrs' },
    issueType: { name: 'Bug' }, assignees: { nodes: [{ login: 'CoderLuii' }] },
    labels: { nodes: [{ name: '🔧 Fixing' }] }, milestone: null,
    comments: { pageInfo: { hasPreviousPage: false, startCursor: null }, nodes: [] },
    issueFieldValues: { nodes: [{ name: 'Scheduled', field: { id: DESK_FIELD } }] },
    ...over,
  };
}

function fake(issueNode, { failField = null } = {}) {
  const calls = [];
  return {
    calls,
    async graphql(query, vars) {
      if (/^\s*mutation/.test(query)) {
        calls.push(['field', vars.fields]);
        if (failField) throw failField;
        return {};
      }
      if (/issueOrPullRequest/.test(query)) return { repository: { issueOrPullRequest: issueNode } };
      if (/reactionGroups/.test(query)) return { node: { reactionGroups: [] } };
      throw new Error('unexpected query');
    },
    async request(route, params) {
      if (route.startsWith('GET')) return { data: [], headers: {} };
      calls.push([route.split(' ')[0], params.labels ?? params.assignees ?? params.name]);
      return { data: {} };
    },
  };
}

const quiet = () => {};

test('writes Desk first, then labels', async () => {
  const gh = fake(node());
  const r = await syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW });
  assert.equal(r.changed, true);
  assert.deepEqual(gh.calls, [['field', [{ fieldId: DESK_FIELD, delete: true }]], ['POST', ['✅ Done']], ['DELETE', '🔧 Fixing']]);
});

test('second pass writes nothing', async () => {
  const gh = fake(node({ labels: { nodes: [{ name: '✅ Done' }] }, issueFieldValues: { nodes: [] } }));
  const r = await syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW });
  assert.equal(r.changed, false);
  assert.deepEqual(gh.calls, []);
});

test('missing permission stops before labels, with the permission named', async () => {
  const e = new Error('Resource not accessible by integration');
  e.errors = [{ type: 'FORBIDDEN' }];
  const gh = fake(node(), { failField: e });
  await assert.rejects(syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW }), new RegExp(PERMISSION_HINT.replace(/[()]/g, '\\$&')));
  assert.deepEqual(gh.calls.map((c) => c[0]), ['field']);
});

test('other GraphQL errors fail without a retry', async () => {
  const gh = fake(node(), { failField: new Error('Something went wrong') });
  await assert.rejects(syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW }), /Something went wrong/);
  assert.equal(gh.calls.length, 1);
});

test('dry run writes nothing', async () => {
  const gh = fake(node());
  const r = await syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { dry: true, log: quiet, now: NOW });
  assert.equal(r.changed, true);
  assert.deepEqual(gh.calls, []);
});

test('test_row_23 transferred issue ends green with a note', async () => {
  const lines = [];
  const gh = fake(node({ repository: { nameWithOwner: 'HolyArrs/Other' } }));
  const r = await syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: (s) => lines.push(s), now: NOW });
  assert.equal(r.gone, true);
  assert.deepEqual(gh.calls, []);
  assert.match(lines[0], /left alone/);
});

test('test_row_1 pull request number is left alone', async () => {
  const gh = fake({ __typename: 'PullRequest' });
  const r = await syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW });
  assert.equal(r.gone, true);
});

test('sweep leaves closed issues\' labels alone', async () => {
  const { syncAll } = await import('./run.mjs');
  const n = node();
  const calls = [];
  const gh = {
    async graphql(query, vars) {
      if (/^\s*mutation/.test(query)) { calls.push('field'); return {}; }
      const open = vars.states[0] === 'OPEN';
      return { rateLimit: { remaining: 4000 }, repository: { issues: { pageInfo: { hasNextPage: false }, nodes: open ? [] : [n] } } };
    },
    async request(route) { if (!route.startsWith('GET')) calls.push(route); return { data: [], headers: {} }; },
  };
  const r = await syncAll(gh, 'HolyArrs', 'HolyArrs', { log: quiet, now: NOW });
  assert.deepEqual(calls, ['field']);
  assert.equal(r.closedLabels, 1);
});

test('sweep stops red when the rate limit runs low', async () => {
  const { syncAll } = await import('./run.mjs');
  const gh = { async graphql() { return { rateLimit: { remaining: 100 }, repository: { issues: { pageInfo: { hasNextPage: false }, nodes: [] } } }; } };
  await assert.rejects(syncAll(gh, 'HolyArrs', 'HolyArrs', { log: quiet, now: NOW }), /Rate limit low/);
});

test('manual-move check reads the page before a short last page', async () => {
  const { lastManualDeskAt } = await import('./run.mjs');
  const pages = [];
  const gh = {
    async request(route, p) {
      pages.push(p.page ?? 1);
      if (!p.page) return { data: [], headers: { link: '<https://api.github.com/x?page=3>; rel="last"' } };
      if (p.page === 3) return { data: [{ event: 'commented', created_at: '2026-12-01T00:00:00Z' }], headers: {} };
      return { data: [{ event: 'issue_field_changed', actor: { login: 'CoderLuii' }, performed_via_github_app: null, created_at: '2026-12-02T00:00:00Z' }], headers: {} };
    },
  };
  assert.equal(await lastManualDeskAt(gh, 'HolyArrs', 'HolyArrs', 7), '2026-12-02T00:00:00Z');
  assert.deepEqual(pages, [1, 3, 2]);
});

test('reopened event swaps Done for Confirmed, the sweep does not', async () => {
  const n = node({ state: 'OPEN', stateReason: 'REOPENED', closedAt: null, labels: { nodes: [{ name: '✅ Done' }] }, issueFieldValues: { nodes: [] } });
  const a = fake(n);
  await syncIssue(a, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW, action: 'reopened' });
  assert.ok(a.calls.some((c) => c[0] === 'POST' && c[1].includes('👍 Confirmed')));
  const b = fake(n);
  await syncIssue(b, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW, action: 'labeled' });
  assert.ok(!b.calls.some((c) => c[0] === 'POST'));
});

test('Desk and Roadmap go in one mutation, only when they differ', async () => {
  const { ROADMAP_FIELD } = await import('./decide.mjs');
  const n = node({ state: 'OPEN', stateReason: null, closedAt: null, milestone: { title: '1.3.30' },
    issueFieldValues: { nodes: [{ name: 'Bugs', field: { id: DESK_FIELD } }, { name: 'Bugs', field: { id: ROADMAP_FIELD } }] } });
  const gh = fake(n);
  await syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW });
  assert.deepEqual(gh.calls, [['field', [{ fieldId: DESK_FIELD, singleSelectOptionId: 'IFSSO_kgDOBU5jQg' }, { fieldId: ROADMAP_FIELD, singleSelectOptionId: 'IFSSO_kgDOBU6cng' }]]]);
  const n2 = node({ state: 'OPEN', stateReason: null, closedAt: null, milestone: { title: '1.3.30' },
    issueFieldValues: { nodes: [{ name: 'Scheduled', field: { id: DESK_FIELD } }, { name: 'Scheduled', field: { id: ROADMAP_FIELD } }] } });
  const gh2 = fake(n2);
  assert.equal((await syncIssue(gh2, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW })).changed, false);
  assert.deepEqual(gh2.calls, []);
});

test('closed issue clears Roadmap', async () => {
  const { ROADMAP_FIELD } = await import('./decide.mjs');
  const gh = fake(node({ labels: { nodes: [{ name: '✅ Done' }] }, issueFieldValues: { nodes: [{ name: 'Scheduled', field: { id: ROADMAP_FIELD } }] } }));
  await syncIssue(gh, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW });
  assert.deepEqual(gh.calls, [['field', [{ fieldId: ROADMAP_FIELD, delete: true }]]]);
});

test('a Roadmap field event never counts as a hand move of Desk', async () => {
  const { lastManualDeskAt } = await import('./run.mjs');
  const ev = (extra) => ({ event: 'issue_field_changed', actor: { login: 'CoderLuii' }, performed_via_github_app: null, created_at: '2026-12-02T00:00:00Z', ...extra });
  const gh = (data) => ({ async request() { return { data, headers: {} }; } });
  assert.equal(await lastManualDeskAt(gh([ev({ issue_field: { id: 'IFSS_kgDOAwfbSA', name: 'Roadmap' } })]), 'HolyArrs', 'HolyArrs', 7), null);
  assert.equal(await lastManualDeskAt(gh([ev({ performed_via_github_app: { slug: 'holyarrs-bot' } })]), 'HolyArrs', 'HolyArrs', 7), null);
  assert.equal(await lastManualDeskAt(gh([ev({})]), 'HolyArrs', 'HolyArrs', 7), '2026-12-02T00:00:00Z');
});

test('assigns CoderLuii only when nobody is assigned', async () => {
  const open = (assignees) => node({ state: 'OPEN', stateReason: null, closedAt: null, labels: { nodes: [{ name: '👍 Confirmed' }] },
    assignees: { nodes: assignees.map((login) => ({ login })) }, issueFieldValues: { nodes: [] } });
  const a = fake(open([]));
  await syncIssue(a, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW, action: 'opened' });
  assert.ok(a.calls.some((c) => c[0] === 'POST' && JSON.stringify(c[1]) === '["CoderLuii"]'));
  const b = fake(open(['CoderLuii']));
  await syncIssue(b, 'HolyArrs', 'HolyArrs', 7, { log: quiet, now: NOW });
  assert.ok(!b.calls.some((c) => JSON.stringify(c[1]) === '["CoderLuii"]'));
});

test('a label, milestone, type or comment change after a hand move lets the bot recompute', async () => {
  const { lastManualDeskAt } = await import('./run.mjs');
  const hand = { event: 'issue_field_changed', actor: { login: 'CoderLuii' }, performed_via_github_app: null, created_at: '2026-12-02T00:00:00Z' };
  const gh = (data) => ({ async request() { return { data, headers: {} }; } });
  for (const event of ['labeled', 'unlabeled', 'milestoned', 'demilestoned', 'issue_type_changed', 'commented']) {
    assert.equal(await lastManualDeskAt(gh([hand, { event, created_at: '2026-12-03T00:00:00Z' }]), 'HolyArrs', 'HolyArrs', 7), null, event);
  }
  // Changes before the hand move keep it.
  assert.equal(await lastManualDeskAt(gh([{ event: 'labeled', created_at: '2026-12-01T00:00:00Z' }, hand]), 'HolyArrs', 'HolyArrs', 7), '2026-12-02T00:00:00Z');
});

test('force on the sweep ignores hand moves', async () => {
  const { syncAll } = await import('./run.mjs');
  const n = node({ number: 7, state: 'OPEN', stateReason: null, closedAt: null, milestone: { title: '1.3.33' }, labels: { nodes: [{ name: '🔧 Fixing' }] },
    issueFieldValues: { nodes: [{ name: 'Planned', field: { id: DESK_FIELD } }] } });
  const base = fake(n);
  const timeline = [{ event: 'issue_field_changed', actor: { login: 'CoderLuii' }, performed_via_github_app: null, created_at: '2099-01-01T00:00:00Z' }];
  const mk = () => ({ ...base, calls: [], async graphql(q, v) { if (/issues\(/.test(q)) return { rateLimit: { remaining: 5000 }, repository: { issues: { pageInfo: { hasNextPage: false }, nodes: v.states[0] === 'OPEN' ? [n] : [] } } }; return base.graphql.call(this, q, v); },
    async request(route, p) { if (route.includes('timeline')) return { data: timeline, headers: {} }; return base.request.call(this, route, p); } });
  const held = mk();
  assert.deepEqual((await syncAll(held, 'HolyArrs', 'HolyArrs', { log: quiet, now: NOW })).counts, { Planned: 1 });
  const forced = mk();
  assert.deepEqual((await syncAll(forced, 'HolyArrs', 'HolyArrs', { log: quiet, now: NOW, force: true })).counts, { Scheduled: 1 });
});
