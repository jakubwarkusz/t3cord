import { defineConfig, type OxlintConfig } from "oxlint";

export default defineConfig({
	plugins: ["eslint", "typescript", "unicorn", "oxc", "import"],
	env: {
		node: true,
	},
	categories: {
		correctness: "error",
		suspicious: "error",
		perf: "off",
	},
	rules: {
		"eslint/no-debugger": "error",
		"eslint/no-unused-vars": "error",
		"eslint/prefer-const": "error",
		"eslint/no-duplicate-imports": [
			"error",
			{
				allowSeparateTypeImports: true,
			},
		],
		"eslint/no-shadow": "off",
		"eslint/no-underscore-dangle": "off",
		"import/no-unassigned-import": "off",
		"typescript/consistent-type-imports": "error",
		"typescript/no-explicit-any": "error",
	},
	overrides: [
		{
			files: ["**/*.{test,spec}.ts", "**/__tests__/**/*.ts"],
			rules: {
				"unicorn/consistent-function-scoping": "off",
			},
		},
	],
	ignorePatterns: ["**/node_modules/**", "**/dist/**", "**/coverage/**"],
}) satisfies OxlintConfig;
