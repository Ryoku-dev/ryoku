# Lithic component catalog

An interactive source catalog for Ryoku’s design language. The web specimens run the shared library and the same markup shown in the source panel. QML, Gio and terminal tabs show the corresponding native gallery source, not translations of the web motion.

```sh
npm ci
npm run dev -- --host 127.0.0.1
```

`npm run build` produces a static site in `dist/`. `npm run preview` serves that build locally. Run `npm test` for the wallpaper seed fixtures.

To use a copied web specimen, expose `docs/lithic/library/` at `/library/` on your own site. Keep its font assets available at the paths referenced by `library/web/fonts.css`. The library draws the spatial motion itself (unfolding dropdowns, the swelling placard, the gliding selection, the side drawer), so a specimen needs only `lithic.css` and `lithic.js`. The separately documented [anchored-dialog study](../sheets/spatial-motion.html) shows the morph the library's dialogs now use.

Wallpaper sampling runs in the browser and leaves the image there. It selects a hue from the supplied image and applies the existing web role resolver. It is not the desktop wallpaper extractor and does not reflect a monitor’s crop.
