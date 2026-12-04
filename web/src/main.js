import { mount } from 'svelte';
import './app.css';
import { initTheme } from './lib/theme.js';
import { initPalette } from './lib/palette.svelte.js';
import App from './App.svelte';

initTheme();
initPalette();
mount(App, { target: document.getElementById('app') });
