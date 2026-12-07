import {defineConfig} from 'vite';
import {fileURLToPath} from 'node:url';

export default defineConfig({
  base: './',
  build: { rollupOptions: {input: {
    catalog: fileURLToPath(new URL('./index.html', import.meta.url)),
    preview: fileURLToPath(new URL('./specimen.html', import.meta.url)),
  }} },
});
