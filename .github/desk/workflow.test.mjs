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
  assert.match(j, /needs: \[issue, pr\]/);
  assert.match(j, /!cancelled\(\)/);
  assert.doesNotMatch(j, /actions\/checkout/);
  assert.match(j, /ref: context\.sha/);
});

test('test_event_action_and_old_body_reach_the_scripts', () => {
  assert.match(job('issue'), /action: context\.payload\.action/);
  assert.match(job('pr'), /previousBody: context\.payload\.changes\?\.body\?\.from/);
});
