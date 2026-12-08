import { defineConfig, type OxfmtConfig } from "oxfmt";

export default defineConfig({
	arrowParens: "always",
	bracketSpacing: true,
	endOfLine: "lf",
	printWidth: 100,
	semi: true,
	singleQuote: false,
	tabWidth: 4,
	trailingComma: "all",
	useTabs: true,
	ignorePatterns: [
		"**/node_modules/**",
		"**/dist/**",
		"**/coverage/**",
		"pnpm-lock.yaml",
		"CHANGELOG.md",
	],
} satisfies OxfmtConfig);
