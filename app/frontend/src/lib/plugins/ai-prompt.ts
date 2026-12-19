// The short prompt behind "Build with AI" on the Add sheet. It stays in English (AI assistants read it, not people).
// It only points at the hosted guide, so the rules can change without an app update.
export const PLUGINS_REPO = 'https://github.com/HolyArrs/HolyArrs-Plugins';

/** The full guide the prompt points at; mirrored from the plugins repo's docs/for-ai-assistants.md, which is the only place it is written. */
export const AI_GUIDE_URL = 'https://holyarrs.com/ai/plugin.md';

export const AI_PROMPT = `Read ${AI_GUIDE_URL} and help me make a HolyArrs plugin. My idea: <describe it here>`;

/** The developer links on the Add sheet. */
export const DEV_STEPS = {
	guide: `${PLUGINS_REPO}/blob/main/docs/making-plugins.md`,
	template: `${PLUGINS_REPO}/tree/main/docs/template`
};

/** Indexers: site cards live in the HolyArrs-Indexers repo; its AI guide, how-to, template and request form. */
export const INDEXERS_REPO = 'https://github.com/HolyArrs/HolyArrs-Indexers';
export const INDEXER_AI_GUIDE_URL = 'https://raw.githubusercontent.com/HolyArrs/HolyArrs-Indexers/main/docs/for-ai-assistants.md';
export const INDEXER_AI_PROMPT = `Read ${INDEXER_AI_GUIDE_URL} and help me write a HolyArrs site card, then send it in as a pull request to ${INDEXERS_REPO}. The site: <its address here>`;
export const INDEXER_STEPS = {
	guide: `${INDEXERS_REPO}/blob/main/docs/making-indexers.md`,
	template: `${INDEXERS_REPO}/tree/main/docs/template`,
	ask: `${INDEXERS_REPO}/issues/new?template=request-a-site.yml`
};

/** Languages: translations live in the HolyArrs-Languages repo; its how-to, word list, language folders and issues. */
export const LANGUAGES_REPO = 'https://github.com/HolyArrs/HolyArrs-Languages';
export const LANGUAGE_AI_PROMPT = `Read https://raw.githubusercontent.com/HolyArrs/HolyArrs-Languages/main/CONTRIBUTING.md and https://raw.githubusercontent.com/HolyArrs/HolyArrs-Languages/main/glossary.md, then help me add or improve the HolyArrs translation for <language here> in ${LANGUAGES_REPO} and send it in as a pull request. What to change: <a new language, or the lines to fix>`;
export const LANGUAGE_STEPS = {
	guide: `${LANGUAGES_REPO}/blob/main/CONTRIBUTING.md`,
	template: `${LANGUAGES_REPO}/tree/main/languages`,
	glossary: `${LANGUAGES_REPO}/blob/main/glossary.md`,
	ask: `${LANGUAGES_REPO}/issues/new?template=language.yml`
};
