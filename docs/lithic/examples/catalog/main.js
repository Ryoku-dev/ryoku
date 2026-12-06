import {computed, createApp, nextTick, ref} from 'vue/dist/vue.esm-bundler.js';
import '../../library/web/lithic.css';
import './site.css';
import {applyRoles, mix, rolesFromPalette} from '../../library/web/palette.js';
import {entries, nativeSource, platforms} from './specimens.js';
import {sampleWallpaper} from './wallpaper.js';

const groups = ['Surfaces', 'Controls'];
const readEntry = () => entries.find(item => '#' + item.id === location.hash) ?? entries[0];
const webHead = `<!-- Serve the Lithic web library at /library/web/. -->
<link rel="stylesheet" href="/library/web/lithic.css">
<link rel="stylesheet" href="/library/web/spatial-controls.css">
<script type="module">
import Lithic from '/library/web/lithic.js';
Lithic.init();
</script>`;
const guide = {
  QML: 'From examples/qml: LITHIC_PAGE=PAGE qml6 -I ../../library/qml Gallery.qml',
  Gio: 'From examples/gio: go run . --page PAGE',
  Terminal: 'From examples/term: go run . --page PAGE --width 120 --mode dark',
};
createApp({
  setup() {
    const entry = ref(readEntry()), platform = ref('Web'), mode = ref('dark'), reduce = ref(false);
    const search = ref(''), frame = ref(null), seed = ref(null), colourStatus = ref(''), copyStatus = ref('');
    let paletteRequest = 0;
    const currentUrl = computed(() => './specimen.html?' + new URLSearchParams({id: entry.value.id, mode: mode.value, motion: reduce.value ? 'reduce' : 'system'}));
    const source = computed(() => platform.value === 'Web' ? '<!doctype html>\n<html lang="en">\n<head>\n<meta charset="utf-8">\n<meta name="viewport" content="width=device-width, initial-scale=1">\n<title>' + entry.value.name + '</title>\n' + webHead + '\n</head>\n<body>\n' + entry.value.html.trim() + '\n</body>\n</html>' : nativeSource(platform.value, entry.value));
    const command = computed(() => guide[platform.value]?.replace('PAGE', entry.value.family));
    const visible = computed(() => entries.filter(item => (item.name + ' ' + item.group).toLowerCase().includes(search.value.trim().toLowerCase())));
    const eligible = computed(() => entry.value.native === false ? ['Web'] : platforms);
    function pick(item) { entry.value = item; if (!eligible.value.includes(platform.value)) platform.value = 'Web'; copyStatus.value = ''; }
    addEventListener('hashchange', () => pick(readEntry()));
    function palette() {
      if (!seed.value) return null;
      const color = seed.value;
      const signature = rolesFromPalette({}, {mode: mode.value});
      return {source: 'wallpaper', roles: {
        surface: mix(signature.ground, color, .18), onSurface: color, primary: color, secondaryContainer: color,
      }};
    }
    function syncPreview() {
      frame.value?.contentWindow?.postMessage({type:'lithic:catalog-palette', palette: palette()}, location.origin);
    }
    function repaint() {
      applyRoles(rolesFromPalette(palette() ?? {}, {mode: seed.value ? 'follow' : mode.value, tint: 'medium'}));
      syncPreview();
    }
    function toggleMode() { mode.value = mode.value === 'dark' ? 'light' : 'dark'; repaint(); }
    async function wallpaper(event) {
      const file = event.target.files[0];
      event.target.value = '';
      if (!file) return;
      const request = ++paletteRequest;
      colourStatus.value = 'Sampling image';
      try {
        const extracted = await sampleWallpaper(file);
        if (request !== paletteRequest) return;
        seed.value = extracted;
        colourStatus.value = extracted ? 'Wallpaper seed ' + extracted : 'No dominant hue. Using Ryoku colours.';
        repaint();
      } catch (error) {
        if (request === paletteRequest) colourStatus.value = error instanceof DOMException ? 'Could not read that image.' : error.message;
      }
    }
    function resetPalette() { paletteRequest++; seed.value = null; colourStatus.value = ''; repaint(); }
    async function copy() {
      try { await navigator.clipboard.writeText(source.value); copyStatus.value = 'Copied'; }
      catch { copyStatus.value = 'Clipboard unavailable. Select the source to copy it.'; }
    }
    function selectPlatform(value) { platform.value = value; copyStatus.value = ''; }
    repaint();
    nextTick(syncPreview);
    return {entry, platform, mode, reduce, search, frame, seed, colourStatus, copyStatus, currentUrl, source, command, visible, eligible,
      groups, pick, toggleMode, wallpaper, resetPalette, copy, selectPlatform, syncPreview};
  },
  template: `
  <header class="mast"><a class="brand" href="#placard" aria-label="Lithic by Ryoku"><svg width="27" height="27" viewBox="0 0 28 28" aria-hidden="true"><path d="M8 1H20L27 8V20L20 27H8L1 20V8Z" fill="none" stroke="currentColor"/><path d="M9 8V20H20M13 8V16H20" fill="none" stroke="currentColor" stroke-width="2"/></svg><span>Ryoku / Lithic</span></a>
    <button class="l-plaque l-line" type="button" @click="toggleMode">{{ mode === 'dark' ? 'Light mode' : 'Dark mode' }}</button>
  </header>
  <main class="sheet">
    <div class="intro"><h1>Lithic</h1><p>Ryoku’s design language. Try the controls, then take the code.</p></div>
    <div class="workbench">
      <nav class="index" aria-label="Components">
        <label for="component-search">Component index</label>
        <input id="component-search" type="search" v-model="search" placeholder="Find a component">
        <div v-for="group in groups" :key="group" v-show="visible.some(item => item.group === group)" class="nav-group">
          <h2>{{ group }}</h2>
          <a v-for="item in visible.filter(item => item.group === group)" :key="item.id" :href="'#'+item.id" @click="pick(item)" :aria-current="entry.id === item.id ? 'page' : undefined">{{ item.name }}</a>
        </div>
        <p v-if="!visible.length" class="quiet">No matching components.</p>
      </nav>
      <section class="paper" aria-labelledby="component-title">
        <header class="component-head"><h2 id="component-title">{{ entry.name }}</h2><p>{{ entry.description }}</p></header>
        <figure>
          <figcaption><span>Live web specimen</span><label><input type="checkbox" v-model="reduce"> Reduce motion</label><a :href="currentUrl">Open on its own</a></figcaption>
          <iframe ref="frame" :src="currentUrl" :title="entry.name + ' live preview'" @load="syncPreview"></iframe>
        </figure>
        <div class="wallpaper"><label for="wallpaper">Sample a wallpaper</label><input id="wallpaper" type="file" accept="image/*" @change="wallpaper"><button v-if="colourStatus" type="button" class="l-plaque l-quiet" @click="resetPalette">Reset palette</button><p v-if="colourStatus" role="status">{{ colourStatus }}</p><p v-else>Try your own image. It stays in this browser.</p></div>
        <div class="source-header"><h3>Source</h3><div class="platforms" role="group" aria-label="Source language"><button v-for="p in eligible" :key="p" type="button" class="l-plaque l-quiet" :aria-pressed="platform === p" @click="selectPlatform(p)">{{ p }}</button></div><button type="button" class="l-plaque l-line" @click="copy">Copy code</button></div>
        <p v-if="command" class="quiet source-note">Native gallery source. Run from the Lithic checkout: <code>{{ command }}</code></p>
        <p v-else-if="eligible.length === 1" class="quiet source-note">This treatment is available in the web kit.</p>
        <span class="copy-status" role="status">{{ copyStatus }}</span>
        <pre tabindex="0" aria-label="Source code"><code>{{ source }}</code></pre>
      </section>
    </div>
  </main>
  <footer class="folio">Lithic is made by <a href="https://ryoku.dev">Ryoku</a>.</footer>`
}).mount('#app');
