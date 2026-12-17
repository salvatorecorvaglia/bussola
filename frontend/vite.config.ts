import tailwind from "@tailwindcss/vite";
export default {
	plugins: [tailwind()],
	build: {
		rollupOptions: {
			onwarn(
				warning: { code?: string; message: string },
				forward: (w: unknown) => void,
			) {
				if (
					warning.code === "MODULE_LEVEL_DIRECTIVE" &&
					warning.message.includes("use client")
				)
					return;
				forward(warning);
			},
		},
	},
	server: { proxy: { "/api": "http://localhost:8080" } },
};
