// The short prompt behind "Build with AI" for themes. It stays in English (AI assistants read it, not people).
// It only points at the hosted guide, so the rules can change without an app update.

/** The full guide the prompt points at; mirrored from the plugins repo's docs/for-ai-assistants-themes.md. */
export const AI_THEME_GUIDE_URL = 'https://holyarrs.com/ai/theme.md';

export const AI_THEME_PROMPT = `Read ${AI_THEME_GUIDE_URL} and make me a HolyArrs theme. Give it to me as a downloadable .holytheme file. My idea: <describe it here>`;
