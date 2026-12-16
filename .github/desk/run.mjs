// Reads issues from GitHub, asks decide() where each belongs, and writes only
// what differs: the Desk and public Roadmap fields first, then stage labels. Used by desk.yml
// (with the github-script client) and locally for a dry check:
//   GH_TOKEN=$(gh auth token) node .github/desk/run.mjs --dry --all
//   GH_TOKEN=$(gh auth token) node .github/desk/run.mjs --dry --issue 123
// Issue and comment text is only compared, never executed.
import { pathToFileURL } from 'node:url';
import { decide, isBotLogin, DESK_FIELD, DESK_OPTIONS, ROADMAP_FIELD, ROADMAP_OPTIONS, OWNER_LOGIN } from './decide.mjs';

export const PERMISSION_HINT = 'HolyArrs Bot needs org permission: Issue fields (write)';
const DAY = 86400000;

const ISSUE_FIELDS = `
  id number state stateReason closedAt locked
  repository { nameWithOwner }
  issueType { name }
  assignees(first: 10) { nodes { login } }
  labels(first: 30) { nodes { name } }
  milestone { title }
  comments(last: 20) { pageInfo { hasPreviousPage startCursor } nodes { id createdAt body author { login __typename } } }
  issueFieldValues(first: 10) { nodes { ... on IssueFieldSingleSelectValue { name field { ... on IssueFieldSingleSelect { id } } } } }`;

const ONE = `query($owner:String!,$repo:String!,$number:Int!){ repository(owner:$owner,name:$repo){ issueOrPullRequest(number:$number){ __typename ... on Issue { ${ISSUE_FIELDS} } } } }`;
const MANY = `query($owner:String!,$repo:String!,$states:[IssueState!],$since:DateTime,$cursor:String){
  rateLimit { remaining }
  repository(owner:$owner,name:$repo){ issues(states:$states,first:40,after:$cursor,filterBy:{since:$since}){ pageInfo{hasNextPage endCursor} nodes { ${ISSUE_FIELDS} } } } }`;
const OLDER = `query($id:ID!,$before:String){ node(id:$id){ ... on Issue { comments(last:50,before:$before){ pageInfo{hasPreviousPage startCursor} nodes { id createdAt body author { login __typename } } } } } }`;
const REACTORS = `query($id:ID!){ node(id:$id){ ... on IssueComment { reactionGroups { content reactors(first:100){ nodes { ... on User { login } } } } } } }`;
const SET_FIELD = `mutation($issue:ID!,$fields:[IssueFieldCreateOrUpdateInput!]!){ setIssueFieldValue(input:{issueId:$issue,issueFields:$fields}){ issue { number } } }`;

const isBotAuthor = (a) => !!a && (a.__typename === 'Bot' || isBotLogin(a.login));
const hasMedia = (body) => /!\[|<img|user-attachments|```|<video/i.test(body ?? '');

async function newestHumanComment(github, node) {
  let page = node.comments;
  for (let guard = 0; guard < 20; guard++) {
    const c = [...page.nodes].reverse().find((x) => !isBotAuthor(x.author));
    if (c) return c;
    if (!page.pageInfo.hasPreviousPage) return null;
    page = (await github.graphql(OLDER, { id: node.id, before: page.pageInfo.startCursor })).node.comments;
  }
  return null;
}

// Row 19: only CoderLuii's 👍 or ❤️ count.
async function reactedByUs(github, commentId) {
  const groups = (await github.graphql(REACTORS, { id: commentId })).node?.reactionGroups ?? [];
  return groups.some((g) => ['THUMBS_UP', 'HEART'].includes(g.content) && g.reactors.nodes.some((u) => u?.login === OWNER_LOGIN));
}

// Events that mean the issue changed; any of them after a hand Desk move lets the bot recompute.
const CHANGES = new Set(['labeled', 'unlabeled', 'milestoned', 'demilestoned', 'typed', 'untyped', 'issue_type_added', 'issue_type_changed', 'issue_type_removed', 'commented']);

// Row 18: the newest Desk move CoderLuii made by hand (not through an app), or null
// when a label, milestone, type or comment change came after it.
export async function lastManualDeskAt(github, owner, repo, number) {
  const url = `GET /repos/{owner}/{repo}/issues/{number}/timeline`;
  let res = await github.request(url, { owner, repo, number, per_page: 100 });
  const last = /<[^>]*[?&]page=(\d+)[^>]*>;\s*rel="last"/.exec(res.headers?.link ?? '');
  const events = [];
  if (last) {
    const n = Number(last[1]);
    res = await github.request(url, { owner, repo, number, per_page: 100, page: n });
    events.push(...res.data);
    // A short last page may hold only the newest few events: read the one before too.
    if (res.data.length < 20 && n > 1) events.push(...(await github.request(url, { owner, repo, number, per_page: 100, page: n - 1 })).data);
  } else events.push(...res.data);
  let at = null, changed = null;
  for (const e of events) {
    if (CHANGES.has(e.event) && e.created_at && (!changed || e.created_at > changed)) changed = e.created_at;
    // Roadmap moves never count. The timeline doesn't always say which field changed; when it
    // does and it's Roadmap, skip it. Roadmap writes by the bot carry performed_via_github_app anyway.
    const roadmapEvent = /IFSS_kgDOAwfbSA|"Roadmap"/.test(JSON.stringify(e.issue_field ?? e.field ?? e.issue_field_value ?? ''));
    if ((e.event === 'issue_field_added' || e.event === 'issue_field_changed') && !roadmapEvent && e.actor?.login === OWNER_LOGIN && !e.performed_via_github_app) {
      if (!at || e.created_at > at) at = e.created_at;
    }
  }
  return at && (!changed || at > changed) ? at : null;
}

function toIssue(node, comment, opts = {}) {
  const desk = node.issueFieldValues.nodes.find((v) => v?.field?.id === DESK_FIELD);
  const roadmap = node.issueFieldValues.nodes.find((v) => v?.field?.id === ROADMAP_FIELD);
  return {
    isPR: false,
    gone: false,
    state: node.state,
    stateReason: node.stateReason,
    closedAt: node.closedAt,
    locked: node.locked,
    type: node.issueType?.name ?? null,
    assignees: node.assignees.nodes.map((a) => a.login),
    labels: node.labels.nodes.map((l) => l.name),
    milestone: node.milestone?.title ?? null,
    currentDesk: desk?.name ?? null,
    currentRoadmap: roadmap?.name ?? null,
    lastComment: comment && { author: comment.author?.login ?? null, isBot: false, createdAt: comment.createdAt, body: comment.body, hasMedia: hasMedia(comment.body) },
    lastManualDeskAt: null,
    lastCommentReactedByUs: false,
    justReopened: opts.action === 'reopened',
    force: !!opts.force,
  };
}

const deskChanges = (issue, d) => d.desk !== undefined && (d.desk ?? null) !== (issue.currentDesk ?? null);
const roadmapChanges = (issue, d) => d.roadmap !== undefined && (d.roadmap ?? null) !== (issue.currentRoadmap ?? null);

// Decide for one fetched issue node, fetching reactions and the timeline only when they could matter.
async function decideNode(github, owner, repo, node, now, opts = {}) {
  const comment = await newestHumanComment(github, node);
  const issue = toIssue(node, comment, opts);
  let d = decide(issue, now);
  if (d.desk === 'Reply' && comment) {
    issue.lastCommentReactedByUs = await reactedByUs(github, comment.id);
    if (issue.lastCommentReactedByUs) d = decide(issue, now);
  }
  if (!issue.force && deskChanges(issue, d)) {
    issue.lastManualDeskAt = await lastManualDeskAt(github, owner, repo, node.number);
    if (issue.lastManualDeskAt) d = decide(issue, now);
  }
  return { issue, d };
}

async function apply(github, owner, repo, node, issue, d, dry, log) {
  const deskMove = deskChanges(issue, d);
  const roadmapMove = roadmapChanges(issue, d);
  if (!deskMove && !roadmapMove && !d.add.length && !d.remove.length && !d.assign?.length) return false;
  const parts = [];
  if (deskMove) parts.push(`${issue.currentDesk} -> ${d.desk}`);
  if (roadmapMove) parts.push(`Roadmap ${issue.currentRoadmap} -> ${d.roadmap}`);
  if (d.assign?.length) parts.push(`assign ${d.assign.join(', ')}`);
  if (d.add.length) parts.push(`+${d.add.join(', +')}`);
  if (d.remove.length) parts.push(`-${d.remove.join(', -')}`);
  log(`#${node.number}: ${parts.join(' | ')}`);
  if (dry) return true;
  // Fields first (Desk and Roadmap in one mutation), then labels: a cancelled run leaves a state the next run repairs.
  if (deskMove || roadmapMove) {
    const fields = [];
    if (deskMove) fields.push(d.desk === null ? { fieldId: DESK_FIELD, delete: true } : { fieldId: DESK_FIELD, singleSelectOptionId: DESK_OPTIONS[d.desk] });
    if (roadmapMove) fields.push(d.roadmap === null ? { fieldId: ROADMAP_FIELD, delete: true } : { fieldId: ROADMAP_FIELD, singleSelectOptionId: ROADMAP_OPTIONS[d.roadmap] });
    try {
      await github.graphql(SET_FIELD, { issue: node.id, fields });
    } catch (e) {
      const msg = String(e?.message ?? e);
      if (/FORBIDDEN|permission|not accessible by integration|Resource not accessible/i.test(msg) || e?.errors?.some?.((x) => x.type === 'FORBIDDEN')) {
        throw new Error(`${PERMISSION_HINT} (#${node.number}: ${msg})`);
      }
      throw e;
    }
  }
  if (d.assign?.length) await github.request('POST /repos/{owner}/{repo}/issues/{number}/assignees', { owner, repo, number: node.number, assignees: d.assign });
  if (d.add.length) await github.request('POST /repos/{owner}/{repo}/issues/{number}/labels', { owner, repo, number: node.number, labels: d.add });
  for (const name of d.remove) {
    await github.request('DELETE /repos/{owner}/{repo}/issues/{number}/labels/{name}', { owner, repo, number: node.number, name }).catch((e) => {
      if (e.status !== 404) throw e; // already gone
    });
  }
  return true;
}

// action: the issues event that started this run (row 13); force: a PR opened, so row 18 doesn't hold the card.
export async function syncIssue(github, owner, repo, number, { dry = false, log = console.log, now = new Date(), action = null, force = false } = {}) {
  let node;
  try {
    node = (await github.graphql(ONE, { owner, repo, number })).repository.issueOrPullRequest;
  } catch (e) {
    if ([404, 410].includes(e.status) || /Could not resolve|NOT_FOUND/i.test(String(e.message))) node = null;
    else throw e;
  }
  if (!node || node.__typename !== 'Issue' || node.repository.nameWithOwner.toLowerCase() !== `${owner}/${repo}`.toLowerCase()) {
    log(`#${number}: not an issue here any more (pull request, transferred or deleted); left alone`); // rows 1, 23
    return { changed: false, gone: true };
  }
  const { issue, d } = await decideNode(github, owner, repo, node, now, { action, force });
  if (d.warn) log(`#${number}: ${d.warn}`);
  const changed = await apply(github, owner, repo, node, issue, d, dry, log);
  return { changed, desk: d.desk === undefined ? issue.currentDesk : d.desk, warn: d.warn };
}

async function listIssues(github, owner, repo, states, since) {
  const out = [];
  let cursor = null;
  for (;;) {
    const data = await github.graphql(MANY, { owner, repo, states, since, cursor });
    if (data.rateLimit && data.rateLimit.remaining < 500) throw new Error(`Rate limit low (${data.rateLimit.remaining} left); stopped early`);
    const page = data.repository.issues;
    out.push(...page.nodes);
    if (!page.pageInfo.hasNextPage) return out;
    cursor = page.pageInfo.endCursor;
  }
}

// Open issues, plus issues touched in the last 31 days (a day of slack for row 12).
// force: a manual run that resets every card, ignoring hand moves (row 18).
export async function syncAll(github, owner, repo, { dry = false, log = console.log, now = new Date(), force = false } = {}) {
  const since = new Date(now.getTime() - 31 * DAY).toISOString();
  const nodes = [...(await listIssues(github, owner, repo, ['OPEN'], null)), ...(await listIssues(github, owner, repo, ['CLOSED'], since))];
  let changed = 0, unknown = 0, closedLabels = 0;
  const counts = {}, roadmapCounts = {};
  for (const node of nodes) {
    const { issue, d } = await decideNode(github, owner, repo, node, now, { force });
    // Closed issues get their stage label when they close (the issue event).
    // The sweep leaves their labels alone, so switching the bot on never
    // relabels the existing closed history in bulk.
    if (issue.state === 'CLOSED' && (d.add.length || d.remove.length)) { closedLabels++; d.add = []; d.remove = []; }
    const final = d.desk === undefined ? issue.currentDesk : d.desk;
    if (final) counts[final] = (counts[final] ?? 0) + 1;
    const rm = d.roadmap === undefined ? issue.currentRoadmap : d.roadmap;
    if (rm) roadmapCounts[rm] = (roadmapCounts[rm] ?? 0) + 1;
    if (d.warn) { unknown++; log(`#${node.number}: ${d.warn}`); }
    if (await apply(github, owner, repo, node, issue, d, dry, log)) changed++;
  }
  const summary = `checked ${nodes.length}, changed ${changed}, unknown ${unknown}, closed with old stage labels ${closedLabels}` + (changed > 5 ? ' (more than 5 changes: events were missed)' : '');
  log(summary);
  log('Desk: ' + Object.keys(counts).sort().map((k) => `${k}: ${counts[k]}`).join(', '));
  log('Roadmap: ' + Object.keys(roadmapCounts).sort().map((k) => `${k}: ${roadmapCounts[k]}`).join(', '));
  return { checked: nodes.length, changed, unknown, closedLabels, counts, roadmapCounts, summary };
}

// A small client for local runs. In dry mode it refuses anything but reads.
export function localClient(token, { dry = true } = {}) {
  const headers = { authorization: `bearer ${token}`, accept: 'application/vnd.github+json', 'user-agent': 'holyarrs-desk-dry-check', 'x-github-api-version': '2022-11-28' };
  return {
    async graphql(query, variables) {
      if (dry && /^\s*mutation/.test(query)) throw new Error('dry run: mutation blocked');
      const r = await fetch('https://api.github.com/graphql', { method: 'POST', headers, body: JSON.stringify({ query, variables }) });
      const j = await r.json();
      if (j.errors?.length) { const e = new Error(j.errors.map((x) => x.message).join('; ')); e.errors = j.errors; throw e; }
      return j.data;
    },
    async request(route, params = {}) {
      const [method, path] = route.split(' ');
      if (dry && method !== 'GET') throw new Error(`dry run: ${method} blocked`);
      const rest = { ...params };
      const url = new URL('https://api.github.com' + path.replace(/\{(\w+)\}/g, (_, k) => { const v = rest[k]; delete rest[k]; return encodeURIComponent(v); }));
      for (const [k, v] of Object.entries(rest)) url.searchParams.set(k, v);
      const r = await fetch(url, { method, headers });
      if (!r.ok) { const e = new Error(`${r.status} ${await r.text()}`); e.status = r.status; throw e; }
      return { data: await r.json(), headers: { link: r.headers.get('link') } };
    },
  };
}

if (import.meta.url === new URL(`file://${process.argv[1]?.replace(/\\/g, '/').replace(/^\/?/, '/')}`).href) {
  const args = process.argv.slice(2);
  const dry = args.includes('--dry');
  const token = process.env.GH_TOKEN || process.env.GITHUB_TOKEN;
  if (!token) { console.error('Set GH_TOKEN'); process.exit(1); }
  if (!dry) { console.error('Local runs are --dry only; the workflow does the writing.'); process.exit(1); }
  const gh = localClient(token, { dry: true });
  const i = args.indexOf('--issue');
  if (i >= 0) await syncIssue(gh, 'HolyArrs', 'HolyArrs', Number(args[i + 1]), { dry });
  else if (args.includes('--all')) await syncAll(gh, 'HolyArrs', 'HolyArrs', { dry });
  else { console.error('Use --all or --issue N'); process.exit(1); }
}
