/**
 * Copies text to the clipboard. The Clipboard API exists only on https (and
 * localhost); a server on a plain http address, a tailnet one say, gets the
 * older way: select the element that shows the text and copy the selection.
 * Returns whether it worked.
 */
export async function copyText(text: string, shown: HTMLElement | null): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    // Falls through to the selection below.
  }
  const sel = window.getSelection()
  if (!shown || !sel) return false
  sel.selectAllChildren(shown)
  // execCommand is deprecated but still the only way without https.
  return document.execCommand('copy')
}
