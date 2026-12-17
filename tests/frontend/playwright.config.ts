import { defineConfig } from "@playwright/test";
export default defineConfig({
	testDir: "browser",
	use: { baseURL: "http://127.0.0.1:4173" },
	webServer: {
		cwd: "../../frontend",
		command: "pnpm exec vite preview --host 127.0.0.1 --strictPort",
		port: 4173,
	},
});
