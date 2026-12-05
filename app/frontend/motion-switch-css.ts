// The in-app Reduce motion switch (Settings, Appearance) sets <html data-motion="reduce">.
// Components write their calm rules once, for the device setting: @media (prefers-reduced-motion: ...).
// This build step makes every such block obey the switch too, so no component needs a second copy:
//   reduce        -> the block's rules are copied, scoped to html[data-motion='reduce'];
//   no-preference -> the block's rules only apply while the switch is off.
// :where() adds no specificity, so the switch behaves exactly like the device setting.

import type { AtRule, Container, PluginCreator, Root } from 'postcss';

const MOTION = /\(\s*prefers-reduced-motion:\s*(reduce|no-preference)\s*\)/i;
const ON = ":where([data-motion='reduce'])";
const OFF = ":where(:not([data-motion='reduce']))";

/** Scope one selector to the page root with the given state. */
export function scope(sel: string, state: string): string {
	const s = sel.trim();
	if (s.includes('data-motion')) return s;
	const root = /^(html|:root)(?![\w-])/i.exec(s);
	if (root) return root[0] + state + s.slice(root[0].length);
	if (s.startsWith('::')) return 'html' + state + s;
	return `:where(html${state}) ${s}`;
}

function scopeAll(block: Container, state: string) {
	block.walkRules((r) => {
		if (r.parent?.type === 'atrule' && /keyframes$/i.test((r.parent as AtRule).name)) return;
		r.selectors = r.selectors.map((s) => scope(s, state));
	});
}

export const motionSwitchCss: PluginCreator<void> = () => {
	return {
		postcssPlugin: 'holyarrs-motion-switch',
		Once(root: Root) {
			const media: AtRule[] = [];
			root.walkAtRules('media', (a) => {
				if (MOTION.test(a.params)) media.push(a);
			});
			for (const at of media) {
				const kind = MOTION.exec(at.params)![1].toLowerCase();
				if (kind === 'no-preference') {
					scopeAll(at, OFF);
					continue;
				}
				const rest = at.params.replace(MOTION, '').replace(/^\s*and\s+|\s+and\s*$/gi, '').replace(/\s+and\s+and\s+/gi, ' and ').trim();
				const copy = at.clone();
				// Keyframes inside the block are already defined by the original; drop them from the copy.
				copy.walkAtRules('keyframes', (k) => {
					k.remove();
				});
				scopeAll(copy, ON);
				if (rest) {
					copy.params = rest;
					at.after(copy);
				} else if (copy.nodes?.length) {
					at.after(copy.nodes);
				}
			}
		}
	};
};
motionSwitchCss.postcss = true;
