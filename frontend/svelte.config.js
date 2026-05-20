import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import path from 'path';

export default {
  preprocess: vitePreprocess(),
  vite: {
    resolve: {
      alias: {
        '$lib': path.resolve('./src/lib'),
      },
    },
  },
};
