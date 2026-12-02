import {defineConfig} from 'vite';
import {fileURLToPath} from 'node:url';

export default defineConfig({
  resolve: {
    alias: {'@wailsjs': fileURLToPath(new URL('./wailsjs', import.meta.url))},
  },
});
