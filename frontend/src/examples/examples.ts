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

export const EXAMPLE_FILES: Readonly<Record<string, string>> = import.meta.glob<string>("./*.c", {
  query: "?raw",
  import: "default",
  eager: true,
});

function sourceOf(id: string): string {
  const source = EXAMPLE_FILES[`./${id}.c`];
  if (source === undefined) {
    throw new Error(`examples.json names ${id}, but ${id}.c does not exist`);
  }
  return source;
}

export const EXAMPLE_GROUPS: readonly ExampleGroup[] = catalog.groups.map(({ label, examples }) => ({
  label,
  examples: examples.map(({ id, title }) => ({ id, title, source: sourceOf(id) })),
}));

const EXAMPLES: readonly Example[] = EXAMPLE_GROUPS.flatMap((group) => group.examples);

export const INITIAL_SOURCE = sourceOf("language_tour");

export function findExample(id: string): Example | undefined {
  return EXAMPLES.find((example) => example.id === id);
}

export function findExampleBySource(source: string): Example | undefined {
  return EXAMPLES.find((example) => example.source === source);
}
