// Auto-assign in the org's other repos, against a fake GitHub client.
import test from 'node:test';
import assert from 'node:assert/strict';
import { assignOthers, QUERY } from './others.mjs';

const item = (repo, number, login = 'someone', type = 'User') => ({ number, repository: { name: repo }, author: login && { login, __typename: type } });
function fake(pages, failing = {}) {
  const posts = [];
  return {
    posts,
    graphql: async (_, v) => { const i = Number(v.cursor ?? 0); return { search: { nodes: pages[i], pageInfo: { hasNextPage: i + 1 < pages.length, endCursor: String(i + 1) } } }; },
    request: async (route, p) => {
      if (failing[p.repo]) { const e = new Error('no'); e.status = failing[p.repo]; throw e; }
      posts.push([route.split(' ')[0], p.repo, p.number, ...p.assignees]);
    },
  };
}
const quiet = { log: () => {} };

test('every page is assigned; bots are left alone; a deleted author still counts', async () => {
  const gh = fake([[item('HolyArrs-Indexers', 52), item('HolyArrs-Themes', 3, 'dependabot', 'Bot')], [item('HolyArrs-Languages', 9, null)]]);
  assert.deepEqual(await assignOthers(gh, quiet), { assigned: 2, blocked: [] });
  assert.deepEqual(gh.posts, [['POST', 'HolyArrs-Indexers', 52, 'CoderLuii'], ['POST', 'HolyArrs-Languages', 9, 'CoderLuii']]);
});

test('a repo the bot is not on is named and the rest still run', async () => {
  const gh = fake([[item('HolyArrs-Themes', 1), item('HolyArrs-Themes', 2), item('HolyArrs-Indexers', 5)]], { 'HolyArrs-Themes': 403 });
  assert.deepEqual(await assignOthers(gh, quiet), { assigned: 1, blocked: ['HolyArrs-Themes'] });
});

test('other errors are not hidden', async () => {
  await assert.rejects(assignOthers(fake([[item('HolyArrs-Themes', 1)]], { 'HolyArrs-Themes': 500 }), quiet));
});

test('dry writes nothing', async () => {
  const gh = fake([[item('HolyArrs-Indexers', 52)]]);
  assert.equal((await assignOthers(gh, { ...quiet, dry: true })).assigned, 1);
  assert.deepEqual(gh.posts, []);
});

test('only open, public, unassigned items outside the main repo are asked for', () => {
  for (const part of ['org:HolyArrs', '-repo:HolyArrs/HolyArrs', 'is:open', 'is:public', 'no:assignee']) assert.ok(QUERY.split(' ').includes(part), part);
});
