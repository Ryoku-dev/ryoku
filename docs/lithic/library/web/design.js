import styles from './styles.js';

// The style file an element draws in: the nearest data-lithic-design, through shadow roots.
export function styleOf(element) {
  for (let node = element; node; node = node.getRootNode?.().host) {
    const named = node.closest?.('[data-lithic-design]');
    if (named) return styles[named.dataset.lithicDesign] ?? styles.lithic;
  }
  return styles.lithic;
}
