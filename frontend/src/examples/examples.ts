import type { Language } from "../api/runApi";
import catalog from "./examples.json";

export interface Example {
  readonly id: string;
  readonly title: string;
  readonly description: string;
  readonly source: string;
}

export interface ExampleGroup {
  readonly label: string;
  readonly examples: readonly Example[];
}

export interface LanguageExamples {
  readonly label: string;
  readonly fileName: string;
  readonly groups: readonly ExampleGroup[];
  readonly initialSource: string;
}

export const INITIAL_EXAMPLE_ID = "language_tour";

// AssemblyScript sources end in .as here, so that the frontend's TypeScript tools leave them alone.
export const EXAMPLE_FILES: Readonly<Record<string, string>> = import.meta.glob<string>("./*.{c,rs,go,as}", {
  query: "?raw",
  import: "default",
  eager: true,
});

function sourceOf(id: string, extension: string): string {
  const source = EXAMPLE_FILES[`./${id}.${extension}`];
  if (source === undefined) {
    throw new Error(`examples.json names ${id}, but ${id}.${extension} does not exist`);
  }
  return source;
}

function descriptionOf(id: string, source: string): string {
  const description = /^\/\/ (.+)/.exec(source)?.[1];
  if (description === undefined) {
    throw new Error(`the example ${id} does not open with a comment line`);
  }
  return description;
}

function exampleOf({ id, title }: { readonly id: string; readonly title: string }, extension: string): Example {
  const source = sourceOf(id, extension);
  return { id, title, source, description: descriptionOf(id, source) };
}

function examplesOf(language: Language): LanguageExamples {
  const entry = catalog.languages.find(({ id }) => id === language);
  if (entry === undefined) {
    throw new Error(`examples.json has no language ${language}`);
  }
  return {
    label: entry.label,
    fileName: `main.${entry.extension.replace(/^as$/, "ts")}`,
    groups: entry.groups.map(({ label, examples }) => ({
      label,
      examples: examples.map((example) => exampleOf(example, entry.extension)),
    })),
    initialSource: sourceOf(INITIAL_EXAMPLE_ID, entry.extension),
  };
}

export const LANGUAGE_EXAMPLES: Readonly<Record<Language, LanguageExamples>> = {
  c: examplesOf("c"),
  rust: examplesOf("rust"),
  go: examplesOf("go"),
  assemblyscript: examplesOf("assemblyscript"),
};

function listExamples(language: Language): readonly Example[] {
  return LANGUAGE_EXAMPLES[language].groups.flatMap((group) => group.examples);
}

export function findExample(language: Language, id: string): Example | undefined {
  return listExamples(language).find((example) => example.id === id);
}

export function findExampleBySource(language: Language, source: string): Example | undefined {
  return listExamples(language).find((example) => example.source === source);
}
