import { expect, test } from "vitest";

import wireNames from "../../../backend/internal/run/testdata/wire-names.json";
import { LIMITS, OUTCOMES, WARNINGS } from "./runResponse";

test("the response union uses the backend wire names (TS14)", () => {
  expect({ outcomes: [...OUTCOMES], limits: [...LIMITS], warnings: [...WARNINGS] }).toEqual(wireNames);
});
