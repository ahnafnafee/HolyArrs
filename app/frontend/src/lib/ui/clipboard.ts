// Copies text, also on plain http over a home-network address, where the browser has no clipboard API.
// Tries the clipboard API, then a hidden text box copied the old way; false only when both fail.
export async function copyText(text: string): Promise<boolean> {
	try {
		if (navigator.clipboard?.writeText) {
			await navigator.clipboard.writeText(text);
			return true;
		}
	} catch {
		// Falls through to the old way.
	}
	if (typeof document === 'undefined') return false;
	const box = document.createElement('textarea');
	box.value = text;
	box.setAttribute('readonly', '');
	box.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;pointer-events:none';
	// Inside an open dialog, or the modal makes the box unreachable for selection.
	const host = document.activeElement?.closest('dialog') ?? document.body;
	const back = document.activeElement as HTMLElement | null;
	host.appendChild(box);
	try {
		box.select();
		box.setSelectionRange(0, text.length);
		return typeof document.execCommand === 'function' && document.execCommand('copy');
	} catch {
		return false;
	} finally {
		box.remove();
		back?.focus?.({ preventScroll: true });
	}
}
