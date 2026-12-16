// Where each HolyArrs issue sits on the Desk board, and which stage label it
// should carry. Pure: no network, no clock except the `now` passed in.
// The rules follow the Desk bot plan's scenario matrix (row numbers below).

export const DESK_FIELD = 'IFSS_kgDOAwe6kA';
export const DESK_OPTIONS = {
  New: 'IFSSO_kgDOBU5jPQ',
  Reply: 'IFSSO_kgDOBU5jPg',
  Bugs: 'IFSSO_kgDOBU5jPw',
  Planned: 'IFSSO_kgDOBU5jQA',
  Voting: 'IFSSO_kgDOBU5jQQ',
  Scheduled: 'IFSSO_kgDOBU5jQg',
  Waiting: 'IFSSO_kgDOBU5jQw',
};

// Public Roadmap field: the stage only, without who answers next.
export const ROADMAP_FIELD = 'IFSS_kgDOAwfbSA';
export const ROADMAP_OPTIONS = {
  Scheduled: 'IFSSO_kgDOBU6cng',
  Bugs: 'IFSSO_kgDOBU6cnw',
  Planned: 'IFSSO_kgDOBU6coA',
  Voting: 'IFSSO_kgDOBU6coQ',
};

export const OWNER_LOGIN = 'CoderLuii';
export const DONE = '✅ Done';
export const CONFIRMED = '👍 Confirmed';
export const NEEDS_INFO = '❓ Needs info';
export const FIXING = '🔧 Fixing';
export const TESTING = '🧪 Testing';
export const BUILDING = '🔨 Building';
export const VOTING = '🗳 Voting';
export const PLANNED = '🗓 Planned';
// Most advanced first (row 15).
export const STAGE_ORDER = [DONE, TESTING, FIXING, BUILDING, CONFIRMED, NEEDS_INFO, PLANNED, VOTING];
export const STAGES = new Set(STAGE_ORDER);

const DAY = 86400000;

export const isBotLogin = (login) => typeof login === 'string' && login.endsWith('[bot]');
// "Us" = CoderLuii or any bot. A deleted account (null author) is someone else.
export const isUs = (c) => !!c && (c.isBot || c.author === OWNER_LOGIN || isBotLogin(c.author));

// Row 17: a short comment that only says thanks. Anything doubtful is not.
const THANKS = /(\bthanks?\b|\bthank you\b|\bthx\b|\bty\b|\bworks now\b|\bworking\b|\bfixed\b|\bawesome\b|\bperfect\b|🙏|❤️|❤)/iu;
const PROBLEM = /(\?|\bstill\b|\bsame\b|\bbut\b|\bnot\b|\bno luck\b|\bbroken\b|\bcrash\w*|\berror\w*|\bfail\w*|\bhappen\w*|\bagain\b|\bdidn'?t\b|\bdoesn'?t\b|\bisn'?t\b|\bwon'?t\b|\bcan'?t\b|\bnothing\b|\bwrong\b|\bbugs?\b|\bissues?\b|\bany\b|\bwhen\b|\bhow\b|\beta\b|\balso\b|\bcould\b|\bcan you\b|\bplease\b)/iu;
const EXTRA = /(https?:\/\/|www\.|`|!\[|<img|\n.*\n)/iu;

export function isThanksOnly(body, hasMedia) {
  if (hasMedia) return false;
  const text = String(body ?? '').trim().replace(/[‘’]/g, "'");
  if (!text || text.length > 60) return false;
  if (EXTRA.test(text) || PROBLEM.test(text)) return false;
  return THANKS.test(text);
}

// Rows 3, 11, 17, 19: did someone other than us speak last, unanswered?
function someoneElseWaiting(issue) {
  const c = issue.lastComment;
  if (!c || isUs(c)) return false;
  if (issue.lastCommentReactedByUs) return false; // row 19
  if (isThanksOnly(c.body, c.hasMedia)) return false; // row 17
  return true;
}

// Rows 13 and 15: the stage labels an open issue should end with.
function openStageLabels(issue) {
  let stages = issue.labels.filter((l) => STAGES.has(l));
  if (issue.justReopened && stages.includes(DONE)) { // only on the issues.reopened event
    stages = stages.filter((l) => l !== DONE);
    if (!stages.length) stages = [CONFIRMED];
  }
  if (stages.length > 1) stages = [STAGE_ORDER.find((s) => stages.includes(s))];
  return stages;
}

function openDesk(issue, labels) {
  const has = (l) => labels.includes(l);
  if (!issue.assignees?.length || !issue.type || !labels.some((l) => STAGES.has(l))) return 'New'; // row 2
  if (someoneElseWaiting(issue)) return 'Reply'; // row 3
  if (has(NEEDS_INFO)) return 'Waiting'; // row 4
  return stageColumn(issue, labels);
}

// Rows 5-8 only: also the public Roadmap value of an open issue.
function stageColumn(issue, labels) {
  const has = (l) => labels.includes(l);
  const ms = issue.milestone;
  if (has(FIXING) || has(TESTING) || has(BUILDING) || has(DONE) || (ms && ms !== 'Later')) return 'Scheduled'; // rows 5, 22 (was Fixing; a release holds features too)
  // Confirmed bug, not in a release yet (Desk option "Bugs"); before Voting.
  if (issue.type === 'Bug' && has(CONFIRMED)) return 'Bugs';
  if (has(VOTING)) return 'Voting'; // row 6
  if (issue.type === 'Bug') return 'Bugs'; // row 7
  return 'Planned'; // row 8
}

/**
 * @returns {{desk: string|null|undefined, add: string[], remove: string[], warn?: string}}
 *   desk: undefined = leave the field alone, null = clear it.
 */
export function decide(issue, now = new Date()) {
  const out = { desk: undefined, roadmap: undefined, add: [], remove: [], assign: [] };
  if (issue.isPR || issue.gone) return out; // rows 1, 23
  // Row 21 first: a Desk value we don't know is never overwritten, whatever else applies.
  const unknown = issue.currentDesk && !(issue.currentDesk in DESK_OPTIONS);

  const have = issue.labels.filter((l) => STAGES.has(l));
  let want;
  if (issue.state === 'CLOSED') {
    const c = issue.lastComment;
    const afterClose = !!c && !!issue.closedAt && c.createdAt > issue.closedAt;
    const fresh = afterClose && now.getTime() - Date.parse(c.createdAt) <= 30 * DAY;
    want = issue.stateReason === 'COMPLETED' ? [DONE] : []; // rows 9, 10, 24
    if (afterClose && !fresh) want = have; // row 12: cleared, labels untouched
    // Row 12 also covers labels: issues closed more than 30 days ago keep theirs,
    // so the sweep never relabels old history in bulk.
    if (now.getTime() - Date.parse(issue.closedAt) > 30 * DAY) want = have;
    out.desk = fresh && someoneElseWaiting(issue) ? 'Reply' : null; // rows 11, 12
    // Row 18 for closed issues: CoderLuii set the Desk by hand after closing; keep it
    // until the next comment (ours or theirs), same as open issues.
    if (!issue.force && issue.lastManualDeskAt && issue.closedAt && issue.lastManualDeskAt > issue.closedAt
      && (!c || issue.lastManualDeskAt > c.createdAt)) out.desk = undefined;
    out.roadmap = null;
  } else {
    want = openStageLabels(issue);
    // Auto-assign: nobody on it yet means CoderLuii; decide as if that's done.
    if (!issue.assignees?.length) {
      out.assign = [OWNER_LOGIN];
      issue = { ...issue, assignees: [OWNER_LOGIN] };
    }
    const labels = issue.labels.filter((l) => !STAGES.has(l)).concat(want);
    out.desk = openDesk(issue, labels);
    // Row 18: CoderLuii moved the card after the last comment; keep it.
    const last = issue.lastComment?.createdAt;
    // A linked PR opening (force) still moves it.
    if (!issue.force && issue.lastManualDeskAt && (!last || issue.lastManualDeskAt > last)) out.desk = undefined;
    // Not triaged yet: no public stage; the Roadmap shows it under New.
    // Judged on the Desk value that stays, so a hand move to or from New counts.
    out.roadmap = (out.desk ?? issue.currentDesk) === 'New' ? null : stageColumn(issue, labels);
  }
  out.add = want.filter((l) => !have.includes(l));
  out.remove = have.filter((l) => !want.includes(l));

  // Row 21: a Desk value we don't know is never overwritten.
  if (unknown) {
    out.desk = undefined;
    out.warn = `unknown Desk value "${issue.currentDesk}"`;
  }
  if (issue.currentRoadmap && !(issue.currentRoadmap in ROADMAP_OPTIONS)) {
    out.roadmap = undefined;
    out.warn = [out.warn, `unknown Roadmap value "${issue.currentRoadmap}"`].filter(Boolean).join('; ');
  }
  return out;
}
