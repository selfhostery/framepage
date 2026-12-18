// The address screen: the address is checked and saved by the app itself
// (Rust, src-tauri/src/commands.rs), which then opens the server in this window.
import { language, texts } from './i18n.js'
import { invoke } from './vendor/tauri-api/core.js'

const lang = language(navigator.languages?.length ? navigator.languages : [navigator.language])
const t = (key) => texts[lang][key] ?? texts.en[key]
document.documentElement.lang = lang
for (const el of document.querySelectorAll('[data-t]')) el.textContent = t(el.dataset.t)

const form = document.querySelector('form')
const input = document.getElementById('address')
const note = document.getElementById('note')
const error = document.getElementById('error')
const submit = form.querySelector('button[type=submit]')
const cancel = document.getElementById('cancel')

const showWarning = () => {
  note.hidden = !/^\s*http:\/\//i.test(input.value)
}

const showError = (code) => {
  error.textContent = code ? t(`error.${code}`) : ''
  if (code) input.setAttribute('aria-invalid', 'true')
  else input.removeAttribute('aria-invalid')
}

input.addEventListener('input', () => {
  showWarning()
  showError(null)
})

form.addEventListener('submit', async (event) => {
  event.preventDefault()
  if (submit.disabled) return
  if (!input.value.trim()) {
    showError('empty')
    input.focus()
    return
  }
  showError(null)
  submit.disabled = true
  submit.textContent = t('checking')
  try {
    // On success the window leaves this page for the server.
    await invoke('connect', { address: input.value })
  } catch (code) {
    showError(typeof code === 'string' && texts.en[`error.${code}`] ? code : 'unreachable')
    submit.disabled = false
    submit.textContent = t('connect')
    input.focus()
  }
})

cancel.addEventListener('click', () => invoke('back_to_server'))
// Escape is Cancel, when there is a server to go back to.
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape' && !cancel.hidden) {
    event.preventDefault()
    invoke('back_to_server')
  }
})

const state = await invoke('screen_state')
if (state.current) {
  // Changing the server: the current one is filled in, and Cancel goes back to it.
  input.value = state.current
  cancel.hidden = false
  document.querySelector('.later').hidden = true
  showWarning()
}
input.focus()
input.select()
