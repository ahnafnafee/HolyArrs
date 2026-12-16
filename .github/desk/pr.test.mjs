// Scenario tests for decidePR(): rows P1-P10 of the Desk bot plan.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { decidePR } from './pr.mjs';

const pr = (over = {}) => ({
  action: 'opened', state: 'OPEN', merged: false, baseRef: 'release/1.3.25', headRef: 'fix/thing', author: 'someone', authorIsBot: false,
  assignees: [], labels: [], milestone: null, authorAssociation: 'MEMBER', ...over,
});
const link = (over = {}) => ({ number: 10, open: true, isPR: false, labels: ['👍 Confirmed', '📺 Shows'], milestone: '1.3.25', otherOpenPRs: 0, ...over });

test('test_pr_row_P1 opened with a linked issue', () => {
  assert.deepEqual(decidePR(pr(), [link()]), {
    pr: { assign: ['CoderLuii'], add: ['🧪 Testing', '📺 Shows'], remove: [], milestone: '1.3.25' },
    issues: [{ number: 10, add: ['🔧 Fixing'], remove: ['👍 Confirmed'], desk: 'Scheduled' }],
  });
});

test('test_pr_row_P1 Luis\'s own PR is treated the same', () => {
  const d = decidePR(pr({ author: 'CoderLuii' }), [link()]);
  assert.deepEqual(d.pr.assign, ['CoderLuii']);
  assert.ok(d.pr.add.includes('🧪 Testing'));
});

test('test_pr_row_P2 opened with no Closes', () => {
  assert.deepEqual(decidePR(pr(), []), { pr: { assign: ['CoderLuii'], add: ['🧪 Testing'], remove: [], milestone: undefined }, issues: [] });
});

test('test_pr_row_P3 closed unmerged', () => {
  assert.deepEqual(decidePR(pr({ action: 'closed', state: 'CLOSED', labels: ['🧪 Testing'] }), [link({ labels: ['🔧 Fixing'] })]), {
    pr: { assign: [], add: [], remove: ['🧪 Testing'], milestone: undefined },
    issues: [{ number: 10, add: ['👍 Confirmed'], remove: ['🔧 Fixing'], desk: null }],
  });
});

test('test_pr_closed_other_pr_still_open', () => {
  const d = decidePR(pr({ action: 'closed', state: 'CLOSED', labels: ['🧪 Testing'] }), [link({ labels: ['🔧 Fixing'], otherOpenPRs: 1 })]);
  assert.deepEqual(d.issues, []);
});

test('test_pr_row_P4 merged into a release branch', () => {
  assert.deepEqual(decidePR(pr({ action: 'closed', state: 'MERGED', merged: true, labels: ['🧪 Testing'] }), [link({ labels: ['🔧 Fixing'] })]),
    { pr: { assign: [], add: [], remove: [], milestone: undefined }, issues: [] });
});

test('test_pr_row_P5 merged into main', () => {
  assert.deepEqual(decidePR(pr({ action: 'closed', state: 'MERGED', merged: true, baseRef: 'main' }), [link({ labels: ['🔧 Fixing'] })]),
    { pr: { assign: [], add: [], remove: [], milestone: undefined }, issues: [] });
});

test('test_pr_row_P6 reopened', () => {
  const d = decidePR(pr({ action: 'reopened', assignees: ['CoderLuii'], milestone: '1.3.25', labels: ['📺 Shows'] }), [link()]);
  assert.deepEqual(d, {
    pr: { assign: [], add: ['🧪 Testing'], remove: [], milestone: undefined },
    issues: [{ number: 10, add: ['🔧 Fixing'], remove: ['👍 Confirmed'], desk: 'Scheduled' }],
  });
});

test('test_pr_row_P7 synchronize writes nothing', () => {
  assert.equal(decidePR(pr({ action: 'synchronize' }), [link()]), null);
});

test('test_pr_row_P8 edited: new links as P1, dropped links as P3', () => {
  const d = decidePR(pr({ action: 'edited', assignees: ['CoderLuii'], labels: ['🧪 Testing', '📺 Shows'], milestone: '1.3.25' }),
    [link({ number: 11 })], [link({ number: 12, labels: ['🔧 Fixing'] })]);
  assert.deepEqual(d.issues, [
    { number: 11, add: ['🔧 Fixing'], remove: ['👍 Confirmed'], desk: 'Scheduled' },
    { number: 12, add: ['👍 Confirmed'], remove: ['🔧 Fixing'], desk: null },
  ]);
  assert.deepEqual(d.pr, { assign: [], add: [], remove: [], milestone: undefined });
});

test('test_pr_row_P9 closed issue or PR link skipped', () => {
  const d = decidePR(pr(), [link({ open: false }), link({ number: 11, isPR: true })]);
  assert.deepEqual(d.issues, []);
  assert.equal(d.pr.milestone, undefined);
  assert.deepEqual(d.pr.add, ['🧪 Testing']);
});

test('test_pr_row_P10 / test_pr_never_moves_issue_backwards', () => {
  for (const stage of ['🧪 Testing', '🔨 Building', '✅ Done']) {
    const d = decidePR(pr(), [link({ labels: [stage] })]);
    assert.deepEqual(d.issues, [], stage);
    assert.deepEqual(d.pr.add, ['🧪 Testing']);
  }
  const closed = decidePR(pr({ action: 'closed', state: 'CLOSED' }), [link({ labels: ['🧪 Testing'] })]);
  assert.deepEqual(closed.issues, []);
});

test('test_pr_already_fixing writes nothing on the issue', () => {
  assert.deepEqual(decidePR(pr(), [link({ labels: ['🔧 Fixing'] })]).issues, []);
});

test('test_pr_release_head_skipped', () => {
  assert.equal(decidePR(pr({ headRef: 'release/1.3.25', baseRef: 'main' }), [link()]), null);
});

test('test_pr_bot_author_skipped', () => {
  assert.equal(decidePR(pr({ author: 'dependabot[bot]', authorIsBot: true }), [link()]), null);
});

test('test_pr_two_issues_two_milestones_no_milestone', () => {
  const d = decidePR(pr(), [link(), link({ number: 11, milestone: '1.3.26', labels: ['👍 Confirmed', '🎬 Movies'] })]);
  assert.equal(d.pr.milestone, undefined);
  assert.deepEqual(d.pr.add, ['🧪 Testing', '📺 Shows', '🎬 Movies']);
});

test('test_pr_keeps_its_own_milestone', () => {
  assert.equal(decidePR(pr({ milestone: 'Later' }), [link()]).pr.milestone, undefined);
});

test('test_pr_fork_no_checkout', () => {
  const yml = readFileSync(new URL('../workflows/desk.yml', import.meta.url), 'utf8').replace(/\r\n/g, '\n');
  assert.doesNotMatch(yml, /actions\/checkout/);
  const job = /^  pr:\n([\s\S]*)/m.exec(yml);
  assert.ok(job, 'pr job exists');
  assert.match(job[1], /github\.event_name == 'pull_request_target'/);
  assert.match(yml, /pull_request_target:\n\s+types: \[opened, reopened, closed, synchronize, edited, labeled, unlabeled, assigned, unassigned, milestoned, demilestoned, ready_for_review, converted_to_draft\]/);
});

test('test_pr_outsider_does_not_touch_issues', () => {
  for (const assoc of ['CONTRIBUTOR', 'FIRST_TIME_CONTRIBUTOR', 'NONE']) {
    const d = decidePR(pr({ authorAssociation: assoc }), [link()]);
    assert.deepEqual(d.issues, [], assoc);
    assert.deepEqual(d.pr, { assign: ['CoderLuii'], add: ['🧪 Testing', '📺 Shows'], remove: [], milestone: undefined }); // outside PRs never pick up a release milestone
    const c = decidePR(pr({ authorAssociation: assoc, action: 'closed', state: 'CLOSED', labels: ['🧪 Testing'] }), [link({ labels: ['🔧 Fixing'] })]);
    assert.deepEqual(c.issues, []);
    assert.deepEqual(c.pr.remove, ['🧪 Testing']);
  }
  for (const assoc of ['OWNER', 'MEMBER', 'COLLABORATOR']) assert.equal(decidePR(pr({ authorAssociation: assoc }), [link()]).issues.length, 1, assoc);
});

test('test_pr_closing_refs_from_old_body', async () => {
  const { closingRefs } = await import('./pr.mjs');
  assert.deepEqual(closingRefs('Fixes #12, closes #13 and resolved: #14. See #15. Closes HolyArrs/HolyArrs#16, fixes https://github.com/HolyArrs/HolyArrs/issues/17, closes other/repo#18', 'HolyArrs', 'HolyArrs'),
    [12, 13, 14, 16, 17]);
  assert.deepEqual(closingRefs(null, 'HolyArrs', 'HolyArrs'), []);
});

test('test_pr_dropped_only_from_previous_body', async () => {
  const { syncPR } = await import('./pr.mjs');
  const issueNode = (number, labels) => ({ number, state: 'OPEN', repository: { nameWithOwner: 'HolyArrs/HolyArrs' }, labels: { nodes: labels.map((name) => ({ name })) }, milestone: null, closedByPullRequestsReferences: { nodes: [] } });
  const queries = [];
  const gh = {
    async graphql(q, v) {
      queries.push(q);
      if (/pullRequest\(/.test(q)) return { repository: { pullRequest: { number: 5, state: 'OPEN', merged: false, baseRefName: 'release/1.3.25', headRefName: 'fix/x', authorAssociation: 'MEMBER',
        author: { login: 'CoderLuii', __typename: 'User' }, assignees: { nodes: [{ login: 'CoderLuii' }] }, labels: { nodes: [{ name: '🧪 Testing' }] }, milestone: null,
        closingIssuesReferences: { nodes: [issueNode(11, ['🔧 Fixing'])] } } } };
      if (/issue\(number/.test(q)) return { repository: { issue: issueNode(v.number, ['🔧 Fixing']) } };
      throw new Error('unexpected ' + q.slice(0, 40));
    },
  };
  const d = await syncPR(gh, 'HolyArrs', 'HolyArrs', 5, 'edited', { dry: true, log: () => {}, previousBody: 'Fixes #11 and fixes #12. Mentions #13.' });
  assert.deepEqual(d.issues, [{ number: 12, add: ['👍 Confirmed'], remove: ['🔧 Fixing'], desk: null }]);
  assert.ok(!queries.some((q) => /search\(/.test(q)), 'no cross-reference search');
});
