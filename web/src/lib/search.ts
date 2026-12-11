/** id of the header search field (the mobile nav and Home focus it). */
export const SEARCH_INPUT_ID = 'header-search'

/** Puts the keyboard in the header's search field and brings it into view. */
export function focusSearch() {
  const input = document.getElementById(SEARCH_INPUT_ID)
  input?.focus()
  input?.scrollIntoView({ block: 'nearest' })
}
