// The pages a person may have the app open on (My account > Opens on).
export type OpensOn = 'home' | 'explore' | 'popular' | 'library';
const picks: readonly string[] = ['home', 'explore', 'popular', 'library'];
/** The saved page, or Home for anything else. */
export const asOpensOn = (v: unknown): OpensOn => (typeof v === 'string' && picks.includes(v) ? (v as OpensOn) : 'home');
