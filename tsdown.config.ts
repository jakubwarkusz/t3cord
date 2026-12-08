import { defineConfig } from "tsdown";

export default defineConfig({
	entry: {
		index: "src/index.ts",
		cli: "src/cli/index.ts",
	},
	format: "esm",
	platform: "node",
	fixedExtension: false,
	dts: true,
	clean: true,
	banner: ({ fileName }) => (fileName === "cli.js" ? "#!/usr/bin/env node\n" : ""),
});
