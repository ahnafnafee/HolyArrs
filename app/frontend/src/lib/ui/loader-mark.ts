// One source for the loading screen's logo: the box, and where and how big the mark sits in it.
// Used by the real loading screen (PageLoader) and the theme editor's loading preview, so a size or turn change looks the same in both.
export const LOADER_BOX = 64;
/** The mark's share of the box, and its offset from the box's top-left corner. */
export const LOADER_MARK = 0.72;
export const LOADER_INSET = (1 - LOADER_MARK) / 2;
export const loaderMarkPx = LOADER_BOX * LOADER_MARK;
/** Inline style for the box and for the mark's slot inside it. */
export const loaderBoxStyle = `position:relative;width:${LOADER_BOX}px;height:${LOADER_BOX}px;flex:none`;
export const loaderMarkStyle = `position:absolute;left:${LOADER_INSET * 100}%;top:${LOADER_INSET * 100}%;width:${LOADER_MARK * 100}%;height:${LOADER_MARK * 100}%`;
