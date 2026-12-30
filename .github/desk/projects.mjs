// Keeps the two org projects current for every open issue and pull request in
// the HolyArrs org: HolyArrs Dashboard (private, number 1) and HolyArrs Roadmap
// (public, number 2). Adds what is missing, moves Status where it differs (pull
// requests and other-repo issues only; see place) and
// archives items that closed or merged, on both boards (a closed issue still in Reply
// stays on the Dashboard as Reply, off the Roadmap). Writes only what differs. Used by
// desk.yml and locally for a dry check:
//   GH_TOKEN=$(gh auth token) node .github/desk/projects.mjs --dry
import { DESK_FIELD, ROADMAP_FIELD, NEEDS_INFO, CONFIRMED, FIXING, STAGES, isUs, isBotLogin } from './decide.mjs';

const REQUESTS = '🙋 Requests';

export const ORG = 'HolyArrs';
export const DASHBOARD = 1;
export const ROADMAP = 2;
export const PERMISSION_HINT = 'HolyArrs Bot needs org permission: Projects (write)';

// A release milestone is an open one named like 1.3.26. "Later" is not a release.
export const isRelease = (m) => !!m && m.state === 'OPEN' && /^\d+\.\d+\.\d+$/.test(m.title ?? '');

// Issues in this repo carry the Desk and Roadmap issue fields, and the boards
// group them by those fields. The bot never writes a board Status for them, so
// a move shows as one line on the issue, not two. They are on the Dashboard
// (its Issues view groups by Desk) and on the Roadmap only with a Roadmap value. Pull requests and issues in the other repos have no fields: they live
// on the Dashboard by Status as before.
export const MAIN_REPO = `${ORG}/HolyArrs`;

// Labels that say nothing about what part of HolyArrs a pull request touches.
const NOT_AREA = new Set([...STAGES, '⚠️ Breaking', '⛔ Blocked', '🧩 Upstream', 'dependencies', 'javascript']);
export const isOurReleasePR = (pr) => /^release \d+\.\d+\.\d+\b/i.test(pr.title ?? '')
  || /^merge[- ]?back\b.*\brelease\b/i.test(pr.title ?? '') || /^release\//.test(pr.headRef ?? '');

// Dashboard Status of one open pull request, first match wins. Pure.
// null = not on the board (our own release and merge-back PRs).
// pr: {title, headRef, isDraft, assignees, labels, milestone, comments:[{author, isBot, createdAt}], reviews:[{author, state, submittedAt}]}
export function prStatus(pr) {
  return isOurReleasePR(pr) ? null : status(pr);
}

// Also the Status of an issue in another repo, where the Desk bot sets no fields.
// The other repos have no area labels: the repo itself says what an item is about,
// so nothing there waits in New for a person to label it.
function status(pr) {
  const labels = pr.labels ?? [];
  const addon = !!pr.repo && pr.repo !== MAIN_REPO;
  if (!addon && (!pr.assignees?.length || !labels.some((l) => !NOT_AREA.has(l)))) return 'New';
  // Someone else spoke last (bot comments don't count either way).
  const talk = [...(pr.comments ?? []), ...(pr.reviews ?? []).filter((r) => r.body).map((r) => ({ author: r.author, createdAt: r.submittedAt }))]
    .filter((c) => !c.isBot && !isBotLogin(c.author)).sort((a, b) => (a.createdAt < b.createdAt ? -1 : 1));
  const last = talk.at(-1);
  if (last && !isUs(last)) return 'Reply';
  const ours = (pr.reviews ?? []).filter((r) => isUs(r) && ['APPROVED', 'CHANGES_REQUESTED'].includes(r.state))
    .sort((a, b) => (a.submittedAt < b.submittedAt ? -1 : 1)).at(-1);
  if (isRelease(pr.milestone)) return 'Scheduled';
  if (pr.isDraft || ours?.state === 'CHANGES_REQUESTED' || (addon && labels.includes(NEEDS_INFO))) return 'Waiting';
  return 'Planned';
}

// Where one open issue or pull request belongs. Pure.
// Returns { dashboard, roadmap, fieldOnly }; null = not on that project.
// fieldOnly: on the Roadmap, add the card but never set or move its Status.
// The Dashboard Status always mirrors Desk, so issues and PRs group together.
// The Roadmap holds the same cards as the Dashboard; only Reply and Waiting are
// desk words. Reply shows publicly as New, Waiting as Needs info.
export const publicStatus = (s) => (s === 'Reply' ? 'New' : s === 'Waiting' ? 'Needs info' : s);

// Status of an issue in an add-on repo: an answer owed or a release wins, then the
// stage label (Needs info -> Waiting, Confirmed/Fixing -> Bugs, Requests -> Voting), then
// the label or type its form set. New only when there is nothing to go on.
function addonStatus(it) {
  const s = status(it);
  if (s === 'Reply' || s === 'Scheduled') return s;
  const l = it.labels ?? [];
  if (l.includes(NEEDS_INFO)) return 'Waiting';
  if (l.includes(CONFIRMED) || l.includes(FIXING)) return 'Bugs';
  if (l.includes(REQUESTS)) return 'Voting';
  if (l.includes('site broken') || it.type === 'Bug') return 'Bugs';
  if (l.includes('site request') || it.type === 'Feature' || it.type === 'Idea') return 'Voting';
  return it.type ? 'Planned' : 'New';
}

export function place(item) {
  // A closed issue whose Desk is still Reply is waiting on our answer: it stays on
  // the Dashboard as Reply and never shows on the public Roadmap.
  if (item.closedReply) return { dashboard: 'Reply', roadmap: null, fieldOnly: false };
  if (item.isPR) {
    const status = prStatus(item);
    if (!status) return { dashboard: null, roadmap: null, fieldOnly: false };
    return { dashboard: status, roadmap: item.private ? null : publicStatus(status), fieldOnly: false };
  }
  // The public Roadmap holds the same cards as the Dashboard: every open issue and pull request.
  // Private repos (security-advisory forks and the like) never reach the public Roadmap.
  // Waiting on the reporter shows publicly as Needs info (board Status only; the
  // Roadmap issue field keeps the stage, since its options can't change without a reset).
  // Issues in the other repos get no Desk from the bot, so their Status comes from
  // the same rules as pull requests. A Desk or Roadmap value set by hand wins.
  const addon = !!item.repo && item.repo !== MAIN_REPO;
  const own = addon ? addonStatus(item) : 'New';
  let roadmap = item.private ? null : item.roadmap ?? (addon ? publicStatus(own) : 'New');
  if (roadmap && roadmap !== 'New' && item.labels?.includes(NEEDS_INFO)) roadmap = 'Needs info';
  return { dashboard: item.desk ?? own, roadmap, fieldOnly: false };
}

// What to do on one project, given the open items and the project's current items. Pure.
// current: [{ itemId, contentId, open, status }] (open null = content we can't read).
export function plan(openItems, current, which) {
  const byContent = new Map(current.map((c) => [c.contentId, c]));
  const add = [], move = [], archive = [];
  for (const it of openItems) {
    const where = place(it);
    const fieldOnly = false; // Status mirrors Desk/Roadmap on both projects
    const want = where[which];
    const have = byContent.get(it.id);
    if (!have) { if (want) add.push({ contentId: it.id, status: fieldOnly ? null : want, label: it.label }); continue; }
    if (fieldOnly) continue;
    // An issue with no Roadmap value keeps whatever the Roadmap shows.
    if (want && have.status !== want) move.push({ itemId: have.itemId, status: want, from: have.status, label: it.label });
  }
  // The public Roadmap is fail-closed: an open card that no longer belongs there (its repo went private,
  // or it was added by hand) comes off too. Draft cards (no content) are left alone.
  // On the Dashboard only our own release PRs come off this way.
  {
    const known = new Set(openItems.map((it) => it.id));
    for (const c of current) {
      if (c.open && known.has(c.contentId) && !place(openItems.find((it) => it.id === c.contentId))[which]) archive.push({ itemId: c.itemId, label: c.label });
    }
  }
  const keep = new Set(openItems.filter((it) => place(it)[which]).map((it) => it.id));
  for (const c of current) if (c.open === false && !keep.has(c.contentId)) archive.push({ itemId: c.itemId, label: c.label });
  return { add, move, archive };
}

const SEARCH = `query($q:String!,$cursor:String){ rateLimit{remaining} search(type:ISSUE,query:$q,first:50,after:$cursor){ pageInfo{hasNextPage endCursor} nodes{
  __typename
  ... on Issue { id number title issueType{name} repository{nameWithOwner isPrivate} milestone{title state} labels(first:30){ nodes{ name } }
    assignees(first:5){ nodes{ login } } comments(last:5){ nodes{ createdAt author{ login __typename } } }
    issueFieldValues(first:10){ nodes{ ... on IssueFieldSingleSelectValue { name field { ... on IssueFieldSingleSelect { id } } } } } }
  ... on PullRequest { id number title isDraft headRefName repository{nameWithOwner isPrivate} milestone{title state}
    assignees(first:5){ nodes{ login } } labels(first:30){ nodes{ name } }
    comments(last:20){ nodes{ createdAt author{ login __typename } } }
    reviews(last:20){ nodes{ state submittedAt body author{ login __typename } } } } } } }`;
const PROJECT = `query($org:String!,$n:Int!,$cursor:String){ organization(login:$org){ projectV2(number:$n){ id
  field(name:"Status"){ ... on ProjectV2SingleSelectField { id options{ id name } } }
  items(first:100,after:$cursor){ pageInfo{hasNextPage endCursor} nodes{ id
    fieldValueByName(name:"Status"){ ... on ProjectV2ItemFieldSingleSelectValue { name } }
    content{ __typename ... on Issue { id number state repository{nameWithOwner} } ... on PullRequest { id number state repository{nameWithOwner} } } } } } } }`;
const ADD = `mutation($p:ID!,$c:ID!){ addProjectV2ItemById(input:{projectId:$p,contentId:$c}){ item{ id } } }`;
const SET = `mutation($p:ID!,$i:ID!,$f:ID!,$o:String!){ updateProjectV2ItemFieldValue(input:{projectId:$p,itemId:$i,fieldId:$f,value:{singleSelectOptionId:$o}}){ projectV2Item{ id } } }`;
const UNARCHIVE = `mutation($p:ID!,$i:ID!){ unarchiveProjectV2Item(input:{projectId:$p,itemId:$i}){ item{ id } } }`;
const ARCHIVE = `mutation($p:ID!,$i:ID!){ archiveProjectV2Item(input:{projectId:$p,itemId:$i}){ item{ id } } }`;

const labelOf = (n) => `${n.repository?.nameWithOwner?.split('/')[1] ?? '?'}#${n.number}`;

const who = (a) => ({ author: a?.login ?? null, isBot: a?.__typename === 'Bot' });
function prFields(n) {
  return {
    title: n.title, headRef: n.headRefName, isDraft: !!n.isDraft,
    assignees: n.assignees?.nodes.map((a) => a.login) ?? [], labels: n.labels?.nodes.map((l) => l.name) ?? [],
    comments: n.comments?.nodes.map((c) => ({ ...who(c.author), createdAt: c.createdAt })) ?? [],
    reviews: n.reviews?.nodes.map((r) => ({ ...who(r.author), state: r.state, submittedAt: r.submittedAt, body: r.body })) ?? [],
  };
}

// Closed issues in this repo still in Reply. Search can't filter on Desk, so it
// reads closed issues updated in the last 90 days (a pending answer means a
// recent comment) and keeps the Reply ones.
export async function listClosedReply(github, now = new Date()) {
  const since = new Date(now.getTime() - 90 * 86400e3).toISOString().slice(0, 10);
  const rows = await listOpen(github, `repo:${MAIN_REPO} is:issue is:closed updated:>=${since}`);
  return rows.filter((r) => r.desk === 'Reply').map((r) => ({ ...r, closedReply: true }));
}

export async function listOpen(github, q = `org:${ORG} is:open`) {
  const out = [];
  let cursor = null;
  for (;;) {
    const d = await github.graphql(SEARCH, { q, cursor });
    if (d.rateLimit && d.rateLimit.remaining < 300) throw new Error(`Rate limit low (${d.rateLimit.remaining} left); stopped early`);
    for (const n of d.search.nodes) {
      if (!n?.id) continue;
      const vals = n.issueFieldValues?.nodes ?? [];
      out.push({
        id: n.id, label: labelOf(n), repo: n.repository?.nameWithOwner ?? null, private: n.repository?.isPrivate !== false, isPR: n.__typename === 'PullRequest', type: n.issueType?.name ?? null, milestone: n.milestone ?? null,
        desk: vals.find((v) => v?.field?.id === DESK_FIELD)?.name ?? null,
        roadmap: vals.find((v) => v?.field?.id === ROADMAP_FIELD)?.name ?? null,
        labels: n.labels?.nodes.map((l) => l.name) ?? [],
        ...prFields(n),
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
  // Open items, plus closed issues still in Reply (Dashboard only); every other closed item comes off.
  const open = [...await listOpen(github), ...await listClosedReply(github)];
  const result = {};
  for (const [name, number, which] of [['Dashboard', DASHBOARD, 'dashboard'], ['Roadmap', ROADMAP, 'roadmap']]) {
    const proj = await readProject(github, number);
    const p = plan(open, proj.items, which);
    // A Status the project doesn't have (a hand-made Desk value, say) is skipped with a warning,
    // so one odd item never stops the rest of the sync.
    const missing = (x) => { if (!x.status || proj.options[x.status]) return false; log(`${name}: skip ${x.label}, no Status option "${x.status}"`); return true; };
    p.add = p.add.filter((a) => !missing(a));
    p.move = p.move.filter((m) => !missing(m));
    const option = (s) => proj.options[s];
    for (const a of p.add) {
      log(`${name}: add ${a.label}${a.status ? ` as ${a.status}` : ''}`);
      if (dry) continue;
      const itemId = (await write(github, ADD, { p: proj.id, c: a.contentId })).addProjectV2ItemById.item.id;
      // A card archived earlier comes back from ADD still archived; bring it back. No-op otherwise.
      await write(github, UNARCHIVE, { p: proj.id, i: itemId }).catch(() => {});
      if (a.status) await write(github, SET, { p: proj.id, i: itemId, f: proj.fieldId, o: option(a.status) });
    }
    for (const m of p.move) {
      log(`${name}: ${m.label} ${m.from} -> ${m.status}`);
      if (!dry) await write(github, SET, { p: proj.id, i: m.itemId, f: proj.fieldId, o: option(m.status) });
    }
    for (const a of p.archive) {
      log(`${name}: archive ${a.label}`);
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
