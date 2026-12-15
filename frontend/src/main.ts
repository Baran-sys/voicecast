import { mount } from 'svelte'
import App from './App.svelte'
import { initLocale } from './lib/i18n.svelte'

// The remembered interface language applies before the first render.
initLocale()

mount(App, { target: document.getElementById('app')! })
