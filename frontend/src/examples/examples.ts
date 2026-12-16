import type { Language } from "../api/runApi";
import catalog from "./examples.json";

export interface Example {
  readonly id: string;
  readonly title: string;
  readonly source: string;
}

export interface ExampleGroup {
  readonly label: string;
  readonly examples: readonly Example[];
}

export interface LanguageExamples {
  readonly label: string;
  readonly groups: readonly ExampleGroup[];
  readonly initialSource: string;
}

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

function examplesOf(language: Language): LanguageExamples {
  const entry = catalog.languages.find(({ id }) => id === language);
  if (entry === undefined) {
    throw new Error(`examples.json has no language ${language}`);
  }
  return {
    label: entry.label,
    groups: entry.groups.map(({ label, examples }) => ({
      label,
      examples: examples.map(({ id, title }) => ({ id, title, source: sourceOf(id, entry.extension) })),
    })),
    initialSource: sourceOf("language_tour", entry.extension),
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
