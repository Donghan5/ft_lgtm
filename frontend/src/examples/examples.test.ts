import { describe, expect, test } from "vitest";

import { LANGUAGES } from "../api/runApi";
import { EXAMPLE_FILES, findExample, findExampleBySource, LANGUAGE_EXAMPLES } from "./examples";
import catalog from "./examples.json";

const EXAMPLES = LANGUAGES.flatMap((language) =>
  LANGUAGE_EXAMPLES[language].groups.flatMap((group) => group.examples.map((example) => ({ language, example }))),
);

describe("example catalog", () => {
  test("has exactly the languages of the API", () => {
    expect(catalog.languages.map(({ id }) => id)).toEqual([...LANGUAGES]);
  });

  test("lists every source file exactly once", () => {
    const listed = catalog.languages.flatMap(({ extension, groups }) =>
      groups.flatMap(({ examples }) => examples.map(({ id }) => `./${id}.${extension}`)),
    );
    expect(listed.toSorted()).toEqual(Object.keys(EXAMPLE_FILES).toSorted());
  });

  test.each(LANGUAGES)("the initial source of %s is its first example", (language) => {
    const { groups, initialSource } = LANGUAGE_EXAMPLES[language];
    expect(groups[0]?.examples[0]?.source).toBe(initialSource);
  });
});

describe("example lookup", () => {
  test.each(EXAMPLES)("$language $example.id is found by its id and by its source", ({ language, example }) => {
    expect(findExample(language, example.id)).toBe(example);
    expect(findExampleBySource(language, example.source)).toBe(example);
  });

  test("an edited source, an unknown id and another language match no example", () => {
    const { initialSource } = LANGUAGE_EXAMPLES.c;
    expect(findExampleBySource("c", `${initialSource} `)).toBeUndefined();
    expect(findExampleBySource("rust", initialSource)).toBeUndefined();
    expect(findExample("c", "")).toBeUndefined();
  });
});
