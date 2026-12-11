// Pull-request housekeeping (plan rows P1-P10). decidePR is pure; syncPR reads
// the pull request through the API (never its code), writes only what differs,
// then lets run.mjs recompute the Desk of every issue it touched.
import { STAGES, TESTING, FIXING, BUILDING, DONE, CONFIRMED, OWNER_LOGIN, isBotLogin } from './decide.mjs';
import { syncIssue } from './run.mjs';

// Labels that say what part of HolyArrs an issue is about; everything else is not copied.
const NOT_AREA = new Set([...STAGES, '⚠️ Breaking', '⛔ Blocked', '🧩 Upstream', 'dependencies', 'javascript']);
const AHEAD = new Set([TESTING, BUILDING, DONE]); // P10: never move these back
const uniq = (a) => [...new Set(a)];
// Only people with a role on the repo may move linked issues (security: anyone can write "Closes #n").
const TRUSTED = new Set(['OWNER', 'MEMBER', 'COLLABORATOR']);

// P8: issue numbers a PR body closed with a keyword. Used only on the previous
// body from the edited event, to find links the edit dropped; the text is matched, never run.
export function closingRefs(body, owner, repo) {
  const here = `${owner}/${repo}`.toLowerCase();
  const re = /\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\b:?\s+(?:https:\/\/github\.com\/([\w.-]+\/[\w.-]+)\/issues\/|([\w.-]+\/[\w.-]+)?#)(\d+)/gi;
  const out = [];
  for (const m of String(body ?? '').matchAll(re)) {
    const where = (m[1] ?? m[2])?.toLowerCase();
    if (where && where !== here) continue;
    out.push(Number(m[3]));
  }
  return uniq(out);
}

/**
 * @param pr {action, state, merged, baseRef, headRef, author, authorIsBot, assignees, labels, milestone}
 * @param linked issues from closingIssuesReferences: [{number, open, isPR, labels, milestone, otherOpenPRs}]
 * @param dropped issues this PR no longer closes (edited only), same shape
 * @returns null when there is nothing to do, else {pr:{assign, add, remove, milestone}, issues:[{number, add, remove, desk}]}
 *   desk: 'Scheduled' after P1, null = recompute after P3.
 */
export function decidePR(pr, linked = [], dropped = []) {
  if (pr.headRef?.startsWith('release/') || pr.authorIsBot || isBotLogin(pr.author)) return null;
  const out = { pr: { assign: [], add: [], remove: [], milestone: undefined }, issues: [] };
  // P9 skips closed issues and PRs; outside authors never move linked issues.
  const valid = (list) => (TRUSTED.has(pr.authorAssociation) ? list : []).filter((i) => i.open !== false && !i.isPR);

  const start = () => { // P1, P2, P6, P8
    if (!pr.assignees.includes(OWNER_LOGIN)) out.pr.assign.push(OWNER_LOGIN);
    const links = linked.filter((i) => i.open !== false && !i.isPR);
    const want = uniq([TESTING, ...links.flatMap((i) => i.labels.filter((l) => !NOT_AREA.has(l)))]);
    out.pr.add = want.filter((l) => !pr.labels.includes(l));
    // Only trusted authors pick up a linked issue's milestone (it would show the PR as Scheduled in public).
    const ms = uniq(valid(links).map((i) => i.milestone ?? null));
    if (!pr.milestone && ms.length === 1 && ms[0]) out.pr.milestone = ms[0];
    for (const i of valid(linked)) {
      const stages = i.labels.filter((l) => STAGES.has(l));
      if (stages.some((l) => AHEAD.has(l))) continue; // P10
      const remove = stages.filter((l) => l !== FIXING);
      const add = stages.includes(FIXING) ? [] : [FIXING];
      if (add.length || remove.length) out.issues.push({ number: i.number, add, remove, desk: 'Scheduled' });
    }
  };
  const stop = (list) => { // P3
    for (const i of valid(list)) {
      if (!i.labels.includes(FIXING) || i.otherOpenPRs > 0) continue;
      out.issues.push({ number: i.number, add: i.labels.includes(CONFIRMED) ? [] : [CONFIRMED], remove: [FIXING], desk: null });
    }
  };

  if (['opened', 'reopened'].includes(pr.action)) start();
  else if (pr.action === 'edited') {
    if (pr.state !== 'OPEN') return null;
    start();
    stop(dropped); // P8
  } else if (pr.action === 'closed') {
    if (pr.merged) return out; // P4, P5: the release session or GitHub closes the issue
    if (pr.labels.includes(TESTING)) out.pr.remove.push(TESTING);
    stop(linked);
  } else return null; // P7: pushes and comments already bump the PR's updated time
  return out;
}

const PR_QUERY = `query($owner:String!,$repo:String!,$number:Int!){ repository(owner:$owner,name:$repo){ pullRequest(number:$number){
  number state merged baseRefName headRefName authorAssociation author { login __typename }
  assignees(first:10){ nodes { login } } labels(first:30){ nodes { name } } milestone { title }
  closingIssuesReferences(first:20){ nodes { number state repository { nameWithOwner } labels(first:30){ nodes { name } } milestone { title number }
    closedByPullRequestsReferences(first:10, includeClosedPrs:false){ nodes { number } } } } } } }`;

function toLinked(n, prNumber, here) {
  return {
    number: n.number,
    open: n.state === 'OPEN' && n.repository.nameWithOwner.toLowerCase() === here,
    isPR: false,
    labels: n.labels.nodes.map((l) => l.name),
    milestone: n.milestone?.title ?? null,
    milestoneNumber: n.milestone?.number ?? null,
    otherOpenPRs: n.closedByPullRequestsReferences.nodes.filter((p) => p.number !== prNumber).length,
  };
}

const ISSUE_QUERY = `query($owner:String!,$repo:String!,$number:Int!){ repository(owner:$owner,name:$repo){ issue(number:$number){
  number state repository { nameWithOwner } labels(first:30){ nodes { name } } milestone { title number }
  closedByPullRequestsReferences(first:10, includeClosedPrs:false){ nodes { number } } } } }`;

// previousBody: github.event.changes.body.from on an edited event (read from context.payload).
export async function syncPR(github, owner, repo, number, action, { dry = false, log = console.log, previousBody = null } = {}) {
  const here = `${owner}/${repo}`.toLowerCase();
  const p = (await github.graphql(PR_QUERY, { owner, repo, number })).repository.pullRequest;
  if (!p) { log(`PR #${number}: not found; left alone`); return; }
  const linked = p.closingIssuesReferences.nodes.map((n) => toLinked(n, number, here));
  let dropped = [];
  if (action === 'edited' && previousBody != null) {
    for (const n of closingRefs(previousBody, owner, repo).filter((n) => !linked.some((l) => l.number === n))) {
      const issue = (await github.graphql(ISSUE_QUERY, { owner, repo, number: n }).catch(() => null))?.repository?.issue;
      if (issue) dropped.push(toLinked(issue, number, here));
    }
  }
  const d = decidePR({
    action, state: p.state, merged: p.merged, baseRef: p.baseRefName, headRef: p.headRefName,
    authorAssociation: p.authorAssociation, author: p.author?.login ?? null, authorIsBot: p.author?.__typename === 'Bot',
    assignees: p.assignees.nodes.map((a) => a.login), labels: p.labels.nodes.map((l) => l.name), milestone: p.milestone?.title ?? null,
  }, linked, dropped);
  if (!d) { log(`PR #${number}: nothing to do (${action})`); return d; }

  const { assign, add, remove, milestone } = d.pr;
  const parts = [assign.length && `assign ${assign.join(', ')}`, add.length && `+${add.join(', +')}`, remove.length && `-${remove.join(', -')}`, milestone && `milestone ${milestone}`].filter(Boolean);
  if (parts.length) log(`PR #${number}: ${parts.join(' | ')}`);
  for (const i of d.issues) log(`#${i.number}: ${[i.add.length && `+${i.add.join(', +')}`, i.remove.length && `-${i.remove.join(', -')}`].filter(Boolean).join(' | ')} (Desk ${i.desk ?? 'recomputed'})`);
  if (dry) return d;

  const route = (r, extra) => github.request(r, { owner, repo, number, ...extra });
  if (assign.length) await route('POST /repos/{owner}/{repo}/issues/{number}/assignees', { assignees: assign });
  if (add.length) await route('POST /repos/{owner}/{repo}/issues/{number}/labels', { labels: add });
  for (const name of remove) await route('DELETE /repos/{owner}/{repo}/issues/{number}/labels/{name}', { name }).catch((e) => { if (e.status !== 404) throw e; });
  if (milestone) {
    const m = linked.find((i) => i.milestone === milestone)?.milestoneNumber;
    if (m) await route('PATCH /repos/{owner}/{repo}/issues/{number}', { milestone: m });
  }
  for (const i of d.issues) {
    const r = (extra) => ({ owner, repo, number: i.number, ...extra });
    if (i.add.length) await github.request('POST /repos/{owner}/{repo}/issues/{number}/labels', r({ labels: i.add }));
    for (const name of i.remove) await github.request('DELETE /repos/{owner}/{repo}/issues/{number}/labels/{name}', r({ name })).catch((e) => { if (e.status !== 404) throw e; });
    // The bot's own label edits start no run, so recompute the Desk here. Opening a
    // PR moves the card to Scheduled even after a hand move (force); a close recomputes normally.
    await syncIssue(github, owner, repo, i.number, { log, force: i.desk === 'Scheduled' });
  }
  return d;
}
