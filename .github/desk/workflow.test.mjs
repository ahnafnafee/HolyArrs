// Checks on .github/workflows/desk.yml itself: no event values inside scripts,
// the bot's own edits start nothing, and pull request code is never checked out.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const yml = readFileSync(new URL('../workflows/desk.yml', import.meta.url), 'utf8');

// Every `script: |` block, as text.
function scripts(text) {
  const lines = text.split(/\r?\n/);
  const out = [];
  for (let i = 0; i < lines.length; i++) {
    const m = /^(\s*)script:\s*\|/.exec(lines[i]);
    if (!m) continue;
    const block = [];
    for (let j = i + 1; j < lines.length && (lines[j].trim() === '' || lines[j].search(/\S/) > m[1].length); j++) block.push(lines[j]);
    out.push(block.join('\n'));
  }
  return out;
}

// The text of one job, from its key to the next top-level job.
function job(name) {
  const m = new RegExp(`^  ${name}:\\n([\\s\\S]*?)(?=^  \\w[\\w-]*:\\n|(?![\\s\\S]))`, 'm').exec(yml.replace(/\r\n/g, '\n'));
  assert.ok(m, `job ${name} exists`);
  return m[1];
}

test('test_no_event_values_in_scripts', () => {
  const s = scripts(yml);
  assert.ok(s.length >= 2);
  for (const block of s) assert.doesNotMatch(block, /\$\{\{/);
});

test('test_bot_sender_skipped', () => {
  const issue = job('issue');
  assert.match(issue, /github\.event\.sender\.login == 'holyarrs-bot\[bot\]'/);
  assert.doesNotMatch(yml, /sender\.type == 'Bot'/);
  assert.match(issue, /\["labeled","unlabeled","milestoned","demilestoned"\]/);
  assert.match(issue, /github\.event\.comment\.user\.type == 'Bot'/);
});

test('test_pr_comments_not_sent_to_decide', () => {
  assert.match(job('issue'), /!github\.event\.issue\.pull_request/);
});

test('test_hourly_sweep_and_per_issue_concurrency', () => {
  assert.match(yml, /cron: '17 \* \* \* \*'/);
  assert.match(yml, /cancel-in-progress: true/);
  assert.match(yml, /'sweep'/);
});

test('test_token_scoped_and_pinned', () => {
  assert.match(yml, /^permissions: \{\}$/m);
  assert.match(yml, /create-github-app-token@64ab729a6294000f5aa4a4bc0b73d1f32bc45510/);
  for (const m of yml.matchAll(/uses: ([^\s]+)/g)) assert.match(m[1], /@[0-9a-f]{40}$/, `${m[1]} is pinned`);
  assert.doesNotMatch(yml, /permission-contents|permission-administration|permission-organization-(?!projects)/);
  // Only the projects job may write org projects, and it writes nothing else.
  assert.doesNotMatch(job('issue') + job('pr'), /permission-organization/);
  assert.doesNotMatch(job('projects'), /permission-(issues|pull-requests): write/);
});

test('test_projects_job_runs_after_desk_and_never_runs_pr_code', () => {
  const j = job('projects');
  assert.match(j, /needs: \[issue, pr, others\]/);
  assert.match(j, /!cancelled\(\)/);
  assert.doesNotMatch(j, /actions\/checkout/);
  assert.match(j, /context\.sha/);
  // A review event's sha is the PR's merge commit: scripts come from the default branch.
  assert.match(j, /context\.eventName === 'pull_request_review' \? context\.payload\.repository\.default_branch : context\.sha/);
});

test('test_pr_events_refresh_the_dashboard', () => {
  assert.match(yml, /pull_request_review:\r?\n\s+types: \[submitted\]/);
  const j = job('projects');
  assert.match(j, /github\.event_name == 'issue_comment' && github\.event\.issue\.pull_request/);
  // Fork reviews carry no secrets; the sweep covers them.
  assert.match(j, /github\.event_name == 'pull_request_review' && github\.event\.pull_request\.head\.repo\.full_name == github\.repository/);
  assert.match(j, /github\.event\.sender\.login != 'holyarrs-bot\[bot\]'/);
  // Reviews never reach the issue job (no issue number would mean a full sweep there).
  assert.match(job('issue'), /github\.event_name != 'pull_request_review'/);
  // The pr job only runs for the actions decidePR handles.
  assert.match(job('pr'), /\["opened","reopened","closed","edited"\]/);
});

test('test_event_action_and_old_body_reach_the_scripts', () => {
  assert.match(job('issue'), /action: context\.payload\.action/);
  assert.match(job('pr'), /previousBody: context\.payload\.changes\?\.body\?\.from/);
});

test('manual runs take a force input and pass it on', () => {
  assert.match(yml, /\n      force:\n[\s\S]*?type: boolean\n\s+default: false/);
  assert.match(yml, /syncIssue\(github, owner, repo, number, \{[^}]*force \}/);
  assert.match(yml, /syncAll\(github, owner, repo, \{ log, force \}/);
});

test('the other-repos job never runs pull request code or on fork reviews', () => {
  const j = job('others');
  assert.doesNotMatch(j, /actions\/checkout|head\.sha|permission-organization/);
  assert.match(j, /ref: context\.sha/);
  assert.match(j, /github\.event_name != 'pull_request_review'/);
});
