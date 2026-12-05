// Keeps the two org projects current for every open issue and pull request in
// the HolyArrs org: HolyArrs Dashboard (private, number 1) and HolyArrs Roadmap
// (public, number 2). Adds what is missing, moves Status where it differs and
// archives items that closed or merged. Writes only what differs. Used by
// desk.yml and locally for a dry check:
//   GH_TOKEN=$(gh auth token) node .github/desk/projects.mjs --dry
import { DESK_FIELD, ROADMAP_FIELD } from './decide.mjs';

export const ORG = 'HolyArrs';
export const DASHBOARD = 1;
export const ROADMAP = 2;
export const PERMISSION_HINT = 'HolyArrs Bot needs org permission: Projects (write)';

// A release milestone is an open one named like 1.3.26. "Later" is not a release.
export const isRelease = (m) => !!m && m.state === 'OPEN' && /^\d+\.\d+\.\d+$/.test(m.title ?? '');

// Where one open issue or pull request belongs. Pure.
// Returns { dashboard, roadmap }; null roadmap = not on the public Roadmap.
export function place(item) {
  if (item.isPR) {
    const release = isRelease(item.milestone);
    return { dashboard: release ? 'Fixing' : 'New', roadmap: release ? 'Fixing' : 'In review' };
  }
  return { dashboard: item.desk ?? 'New', roadmap: item.roadmap ?? null };
}

// What to do on one project, given the open items and the project's current items. Pure.
// current: [{ itemId, contentId, open, status }] (open null = content we can't read).
export function plan(openItems, current, which) {
  const byContent = new Map(current.map((c) => [c.contentId, c]));
  const add = [], move = [], archive = [];
  for (const it of openItems) {
    const want = place(it)[which];
    const have = byContent.get(it.id);
    if (!have) { if (want) add.push({ contentId: it.id, status: want, label: it.label }); continue; }
    // An issue with no Roadmap value keeps whatever the Roadmap shows.
    if (want && have.status !== want) move.push({ itemId: have.itemId, status: want, from: have.status, label: it.label });
  }
  for (const c of current) if (c.open === false) archive.push({ itemId: c.itemId, label: c.label });
  return { add, move, archive };
}

const SEARCH = `query($q:String!,$cursor:String){ rateLimit{remaining} search(type:ISSUE,query:$q,first:50,after:$cursor){ pageInfo{hasNextPage endCursor} nodes{
  __typename
  ... on Issue { id number repository{nameWithOwner} milestone{title state}
    issueFieldValues(first:10){ nodes{ ... on IssueFieldSingleSelectValue { name field { ... on IssueFieldSingleSelect { id } } } } } }
  ... on PullRequest { id number repository{nameWithOwner} milestone{title state} } } } }`;
const PROJECT = `query($org:String!,$n:Int!,$cursor:String){ organization(login:$org){ projectV2(number:$n){ id
  field(name:"Status"){ ... on ProjectV2SingleSelectField { id options{ id name } } }
  items(first:100,after:$cursor){ pageInfo{hasNextPage endCursor} nodes{ id
    fieldValueByName(name:"Status"){ ... on ProjectV2ItemFieldSingleSelectValue { name } }
    content{ __typename ... on Issue { id number state repository{nameWithOwner} } ... on PullRequest { id number state repository{nameWithOwner} } } } } } } }`;
const ADD = `mutation($p:ID!,$c:ID!){ addProjectV2ItemById(input:{projectId:$p,contentId:$c}){ item{ id } } }`;
const SET = `mutation($p:ID!,$i:ID!,$f:ID!,$o:String!){ updateProjectV2ItemFieldValue(input:{projectId:$p,itemId:$i,fieldId:$f,value:{singleSelectOptionId:$o}}){ projectV2Item{ id } } }`;
const ARCHIVE = `mutation($p:ID!,$i:ID!){ archiveProjectV2Item(input:{projectId:$p,itemId:$i}){ item{ id } } }`;

const labelOf = (n) => `${n.repository?.nameWithOwner?.split('/')[1] ?? '?'}#${n.number}`;

export async function listOpen(github) {
  const out = [];
  let cursor = null;
  for (;;) {
    const d = await github.graphql(SEARCH, { q: `org:${ORG} is:open`, cursor });
    if (d.rateLimit && d.rateLimit.remaining < 300) throw new Error(`Rate limit low (${d.rateLimit.remaining} left); stopped early`);
    for (const n of d.search.nodes) {
      if (!n?.id) continue;
      const vals = n.issueFieldValues?.nodes ?? [];
      out.push({
        id: n.id, label: labelOf(n), isPR: n.__typename === 'PullRequest', milestone: n.milestone ?? null,
        desk: vals.find((v) => v?.field?.id === DESK_FIELD)?.name ?? null,
        roadmap: vals.find((v) => v?.field?.id === ROADMAP_FIELD)?.name ?? null,
      });
    }
    if (!d.search.pageInfo.hasNextPage) return out;
    cursor = d.search.pageInfo.endCursor;
  }
}

export async function readProject(github, number) {
  const items = [];
  let cursor = null, project = null;
  for (;;) {
    const p = (await github.graphql(PROJECT, { org: ORG, n: number, cursor })).organization.projectV2;
    project ??= { id: p.id, fieldId: p.field.id, options: Object.fromEntries(p.field.options.map((o) => [o.name, o.id])) };
    for (const n of p.items.nodes) {
      const c = n.content;
      const known = c && (c.__typename === 'Issue' || c.__typename === 'PullRequest') && c.state;
      items.push({ itemId: n.id, contentId: c?.id ?? null, open: known ? c.state === 'OPEN' : null, status: n.fieldValueByName?.name ?? null, label: known ? labelOf(c) : n.id });
    }
    if (!p.items.pageInfo.hasNextPage) return { ...project, items };
    cursor = p.items.pageInfo.endCursor;
  }
}

async function write(github, query, vars) {
  try {
    return await github.graphql(query, vars);
  } catch (e) {
    const msg = String(e?.message ?? e);
    if (/FORBIDDEN|permission|not accessible by integration|Resource not accessible/i.test(msg)) throw new Error(`${PERMISSION_HINT} (${msg})`);
    throw e;
  }
}

export async function syncProjects(github, { dry = false, log = console.log } = {}) {
  const open = await listOpen(github);
  const result = {};
  for (const [name, number, which] of [['Dashboard', DASHBOARD, 'dashboard'], ['Roadmap', ROADMAP, 'roadmap']]) {
    const proj = await readProject(github, number);
    const p = plan(open, proj.items, which);
    const option = (s) => {
      const id = proj.options[s];
      if (!id) throw new Error(`${name} has no Status option "${s}"`);
      return id;
    };
    for (const a of p.add) {
      log(`${name}: add ${a.label} as ${a.status}`);
      if (dry) continue;
      const itemId = (await write(github, ADD, { p: proj.id, c: a.contentId })).addProjectV2ItemById.item.id;
      await write(github, SET, { p: proj.id, i: itemId, f: proj.fieldId, o: option(a.status) });
    }
    for (const m of p.move) {
      log(`${name}: ${m.label} ${m.from} -> ${m.status}`);
      if (!dry) await write(github, SET, { p: proj.id, i: m.itemId, f: proj.fieldId, o: option(m.status) });
    }
    for (const a of p.archive) {
      log(`${name}: archive ${a.label} (closed)`);
      if (!dry) await write(github, ARCHIVE, { p: proj.id, i: a.itemId });
    }
    result[name] = { added: p.add.length, moved: p.move.length, archived: p.archive.length };
    log(`${name}: added ${p.add.length}, moved ${p.move.length}, archived ${p.archive.length}`);
  }
  return result;
}

if (import.meta.url === new URL(`file://${process.argv[1]?.replace(/\\/g, '/').replace(/^\/?/, '/')}`).href) {
  const { localClient } = await import('./run.mjs');
  const token = process.env.GH_TOKEN || process.env.GITHUB_TOKEN;
  if (!token) { console.error('Set GH_TOKEN'); process.exit(1); }
  if (!process.argv.includes('--dry')) { console.error('Local runs are --dry only; the workflow does the writing.'); process.exit(1); }
  await syncProjects(localClient(token, { dry: true }), { dry: true });
}
