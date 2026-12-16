import { describe, expect, test } from "vitest";

import type { Language, RunCall } from "../api/runApi";
import { editedSinceRun, initialRunState, reduceRunState, type RunState } from "./runState";

const TIMEOUT: RunCall = { kind: "timeout" };

describe("reduceRunState", () => {
  test("a run starts from idle and finishes with its elapsed time", () => {
    const running = reduceRunState(initialRunState, { type: "started", language: "c", source: "a", at: 1000 });
    expect(running).toEqual({ phase: "running", language: "c", source: "a", startedAt: 1000 });
    expect(reduceRunState(running, { type: "finished", call: TIMEOUT, at: 3500 })).toEqual({
      phase: "finished",
      language: "c",
      source: "a",
      elapsedMs: 2500,
      call: TIMEOUT,
    });
  });

  test("a second start while running is ignored", () => {
    const running: RunState = { phase: "running", language: "c", source: "a", startedAt: 1000 };
    expect(reduceRunState(running, { type: "started", language: "c", source: "b", at: 2000 })).toBe(running);
  });

  test("a finish without a running request is ignored", () => {
    expect(reduceRunState(initialRunState, { type: "finished", call: TIMEOUT, at: 1 })).toBe(initialRunState);
  });

  test("a new run can start after a finished one", () => {
    const finished: RunState = { phase: "finished", language: "c", source: "a", elapsedMs: 1, call: TIMEOUT };
    expect(reduceRunState(finished, { type: "started", language: "c", source: "b", at: 5 })).toEqual({
      phase: "running",
      language: "c",
      source: "b",
      startedAt: 5,
    });
  });

  test("a clock that moved backwards never gives a negative elapsed time", () => {
    const running: RunState = { phase: "running", language: "c", source: "a", startedAt: 1000 };
    expect(reduceRunState(running, { type: "finished", call: TIMEOUT, at: 900 })).toMatchObject({ elapsedMs: 0 });
  });
});

describe("editedSinceRun", () => {
  test.each<[string, RunState, Language, string, boolean]>([
    ["idle", initialRunState, "c", "a", false],
    ["running, unchanged", { phase: "running", language: "c", source: "a", startedAt: 0 }, "c", "a", false],
    ["running, edited", { phase: "running", language: "c", source: "a", startedAt: 0 }, "c", "ab", true],
    [
      "finished, edited",
      { phase: "finished", language: "c", source: "a", elapsedMs: 0, call: TIMEOUT },
      "c",
      "b",
      true,
    ],
    ["same text in another language", { phase: "running", language: "c", source: "", startedAt: 0 }, "go", "", true],
  ])("%s", (_name, state, language, source, edited) => {
    expect(editedSinceRun(state, language, source)).toBe(edited);
  });
});
