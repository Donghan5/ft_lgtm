import { describe, expect, test } from "vitest";

import { EXAMPLE_FILES, EXAMPLE_GROUPS, findExample, findExampleBySource, INITIAL_SOURCE } from "./examples";

const EXAMPLES = EXAMPLE_GROUPS.flatMap((group) => group.examples);

describe("example catalog", () => {
  test("lists every source file exactly once", () => {
    const listed = EXAMPLES.map((example) => `./${example.id}.c`);
    expect(listed.toSorted()).toEqual(Object.keys(EXAMPLE_FILES).toSorted());
  });

  test("the initial source is the first example", () => {
    expect(EXAMPLES[0]?.source).toBe(INITIAL_SOURCE);
  });
});

describe("example lookup", () => {
  test.each(EXAMPLES)("$id is found by its id and by its source", (example) => {
    expect(findExample(example.id)).toBe(example);
    expect(findExampleBySource(example.source)).toBe(example);
  });

  test("an edited source and an unknown id match no example", () => {
    expect(findExampleBySource(`${INITIAL_SOURCE} `)).toBeUndefined();
    expect(findExample("")).toBeUndefined();
  });
});
