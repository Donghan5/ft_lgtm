import js from "@eslint/js";
import prettier from "eslint-config-prettier";
import reactHooks from "eslint-plugin-react-hooks";
import tseslint from "typescript-eslint";

const EMOJI = "/[\\u{1F300}-\\u{1FAFF}\\u{2600}-\\u{27BF}\\u{2B50}\\u{2B55}]/u";

export default tseslint.config(
  { ignores: ["dist/", "eslint.config.js", "stylelint.config.js"] },
  js.configs.recommended,
  tseslint.configs.strictTypeChecked,
  {
    languageOptions: {
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
    plugins: { "react-hooks": reactHooks },
    rules: {
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "error",
      "@typescript-eslint/switch-exhaustiveness-check": [
        "error",
        { allowDefaultCaseForExhaustiveSwitch: false, requireDefaultForNonUnion: true },
      ],
      "@typescript-eslint/no-floating-promises": "error",
      "@typescript-eslint/no-misused-promises": "error",
      "no-restricted-globals": ["error", { name: "fetch", message: "Call the API only through src/api/." }],
      "no-restricted-imports": [
        "error",
        { patterns: [{ group: ["@testing-library/*", "jsdom"], message: "Frontend tests run without DOM (TS13)." }] },
      ],
      "no-restricted-syntax": [
        "error",
        {
          selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']",
          message: "Render untrusted output as text only (DESIGN.md 6).",
        },
        {
          selector: `Literal[value=${EMOJI}]`,
          message: "No emoji in UI text (DESIGN.md 1); use an SVG icon.",
        },
        {
          selector: `JSXText[value=${EMOJI}]`,
          message: "No emoji in UI text (DESIGN.md 1); use an SVG icon.",
        },
      ],
    },
  },
  {
    files: ["**/*.ts"],
    rules: {
      "max-lines-per-function": ["error", { max: 50, skipBlankLines: false, skipComments: false }],
      complexity: ["error", 10],
      "max-depth": ["error", 3],
    },
  },
  {
    files: ["src/api/**"],
    rules: { "no-restricted-globals": "off" },
  },
  prettier,
);
