/**
 * Is the web app inside the desktop app (docs/desktop.md)? Tauri marks every
 * page of its window with `window.isTauri`; a browser never has it.
 */
export function inDesktopApp() {
  return (window as { isTauri?: unknown }).isTauri === true
}
