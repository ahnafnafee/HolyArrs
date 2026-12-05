import postcss from 'postcss';
import { describe, expect, it } from 'vitest';
import { motionSwitchCss, scope } from '../../../motion-switch-css.ts';

const run = (css: string) => postcss([motionSwitchCss()]).process(css, { from: undefined }).css;

describe('the Reduce motion switch in component CSS', () => {
	it('copies a reduce block so the switch applies it too, at the same specificity', () => {
		const out = run('@media (prefers-reduced-motion: reduce) { .card.s-1:hover { translate: none; } }');
		expect(out).toContain('@media (prefers-reduced-motion: reduce)');
		expect(out).toContain(":where(html:where([data-motion='reduce'])) .card.s-1:hover { translate: none; }");
	});

	it('keeps the other conditions of a combined block', () => {
		const out = run('@media (prefers-reduced-motion: reduce) and (max-width: 600px) { .a { scale: 1; } }');
		expect(out).toMatch(/@media \(max-width: 600px\) \{\s*:where\(html:where\(\[data-motion='reduce'\]\)\) \.a/);
	});

	it('turns off a no-preference block while the switch is on', () => {
		const out = run('@media (hover: hover) and (prefers-reduced-motion: no-preference) { .tile:hover { scale: 1.04; } }');
		expect(out).toContain(":where(html:where(:not([data-motion='reduce']))) .tile:hover");
		expect(out.match(/@media/g)).toHaveLength(1);
	});

	it('scopes root, html and page pseudo-elements on the page itself', () => {
		expect(scope(':root', ':where(x)')).toBe(':root:where(x)');
		expect(scope('html .b', ':where(x)')).toBe('html:where(x) .b');
		expect(scope('::view-transition-old(*)', ':where(x)')).toBe('html:where(x)::view-transition-old(*)');
	});

	it('leaves keyframes and unrelated media alone',() => {
		const css = '@media (prefers-reduced-motion: reduce) { .r { animation: p 1s; } @keyframes p { 50% { opacity: .3; } } } @media (max-width: 9px) { .x { color: red; } }';
		const out = run(css);
		expect(out.match(/@keyframes/g)).toHaveLength(1);
		expect(out).toContain('50% { opacity: .3; }');
		expect(out).toContain('@media (max-width: 9px) { .x { color: red; } }');
	});
});
