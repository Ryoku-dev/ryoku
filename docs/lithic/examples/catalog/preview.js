import '../../library/web/lithic.css';
import '../../library/web/spatial-controls.css';
import './preview.css';
import Lithic from '../../library/web/lithic.js';
import {applyRoles, rolesFromPalette} from '../../library/web/palette.js';
import selectionURL from '../../library/web/spatial-selection.js?url';
import {entries} from './specimens.js';

const query = new URLSearchParams(location.search);
const mode = query.get('mode') === 'light' ? 'light' : 'dark';
const entry = entries.find(item => item.id === query.get('id')) ?? entries[0];
const stage = document.querySelector('#specimen');
Lithic.setMode(mode);
Lithic.setReduce(query.get('motion') === 'reduce' ? true : null);
stage.dataset.entry = entry.id;
stage.innerHTML = entry.html;
await Lithic.init();
for (const script of stage.querySelectorAll('script')) {
  const executable = document.createElement('script');
  executable.type = 'module';
  executable.textContent = script.textContent.replace('/library/web/spatial-selection.js', new URL(selectionURL, location.href).href);
  script.replaceWith(executable);
}
addEventListener('message', ({source, origin, data}) => {
  if (source !== parent || origin !== location.origin || data?.type !== 'lithic:catalog-palette') return;
  applyRoles(rolesFromPalette(data.palette ?? {}, {mode: data.palette ? 'follow' : mode, tint: 'medium'}));
});
