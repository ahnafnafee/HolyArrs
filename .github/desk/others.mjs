// Assigns CoderLuii to open issues and pull requests in the org's other public
// repos (Plugins, Themes, Languages, Indexers, Templates and any new one).
// They have no Desk workflow of their own, so this repo's runs cover them.
// Labels stay a person's call; the boards sort these items without one. Used by
// desk.yml and locally for a dry check:
//   GH_TOKEN=$(gh auth token) node .github/desk/others.mjs --dry
import { OWNER_LOGIN, isBotLogin } from './decide.mjs';
import { ORG, MAIN_REPO } from './projects.mjs';

export const QUERY = `org:${ORG} -repo:${MAIN_REPO} is:open is:public archived:false no:assignee`;
const SEARCH = `query($q:String!,$cursor:String){ search(type:ISSUE,query:$q,first:50,after:$cursor){ pageInfo{hasNextPage endCursor} nodes{
  ... on Issue { number repository{name} author{login __typename} }
  ... on PullRequest { number repository{name} author{login __typename} } } } }`;

// Returns { assigned, blocked }: blocked = repos the bot may not write to.
export async function assignOthers(github, { dry = false, log = console.log } = {}) {
  const items = [];
  let cursor = null;
  for (;;) {
    const { nodes, pageInfo } = (await github.graphql(SEARCH, { q: QUERY, cursor })).search;
    items.push(...nodes.filter((n) => n?.number && n.author?.__typename !== 'Bot' && !isBotLogin(n.author?.login)));
    if (!pageInfo.hasNextPage) break;
    cursor = pageInfo.endCursor;
  }
  const blocked = new Set();
  let assigned = 0;
  for (const n of items) {
    const repo = n.repository.name;
    if (blocked.has(repo)) continue;
    if (!dry) {
      try {
        await github.request('POST /repos/{owner}/{repo}/issues/{number}/assignees', { owner: ORG, repo, number: n.number, assignees: [OWNER_LOGIN] });
      } catch (e) {
        if (![403, 404].includes(e.status)) throw e;
        blocked.add(repo); // one repo the bot isn't on never stops the others
        continue;
      }
    }
    log(`${repo}#${n.number}: assign ${OWNER_LOGIN}`);
    assigned++;
  }
  return { assigned, blocked: [...blocked] };
}

if (import.meta.url === new URL(`file://${process.argv[1]?.replace(/\\/g, '/').replace(/^\/?/, '/')}`).href) {
  const { localClient } = await import('./run.mjs');
  const token = process.env.GH_TOKEN || process.env.GITHUB_TOKEN;
  if (!token) { console.error('Set GH_TOKEN'); process.exit(1); }
  if (!process.argv.includes('--dry')) { console.error('Local runs are --dry only; the workflow does the writing.'); process.exit(1); }
  console.log(await assignOthers(localClient(token, { dry: true }), { dry: true }));
}
