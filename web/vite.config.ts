import { sveltekit } from '@sveltejs/kit/vite';
import adapter from '@sveltejs/adapter-static';
import { defineConfig } from 'vite';

// Backend for `npm run dev` – start it with:  go run ./server -mock   (or point it at your box)
const backend = process.env.NEXTWEBIF_BACKEND ?? 'http://127.0.0.1:8090';

export default defineConfig({
	plugins: [
		sveltekit({
			adapter: adapter({ pages: 'build', assets: 'build', fallback: 'index.html', strict: false }),
			compilerOptions: { runes: true },
			alias: { '$lib': 'src/lib' }
		})
	],
	server: {
		proxy: { '/api': { target: backend, changeOrigin: true } }
	},
	build: { chunkSizeWarningLimit: 900 }
});