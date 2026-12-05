import { loadEnv } from 'vite';
import { defineConfig } from 'vitest/config';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';

export default defineConfig(({ mode }) => ({
	plugins: [
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// A single-page app: every unknown path gets index.html, which
			// web/embed.go also serves for client routes.
			adapter: adapter({ fallback: 'index.html' }),
			// NSOP_COMMIT names the build after its commit, so that two builds
			// of one commit are identical; without it the name is the time.
			version: { name: loadEnv(mode, '.', 'NSOP_').NSOP_COMMIT }
		})
	],
	server: {
		// NSOP_API points the dev server at another API server.
		proxy: { '/api': loadEnv(mode, '.', 'NSOP_').NSOP_API ?? 'http://localhost:8080' }
	},
	test: {
		expect: { requireAssertions: true },
		include: ['src/**/*.test.ts'],
		environment: 'node'
	}
}));
