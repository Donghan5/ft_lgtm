import { describe, expect, test } from "vitest";

import type { RunCall } from "../api/runApi";
import { editedSinceRun, initialRunState, reduceRunState, type RunState } from "./runState";

const TIMEOUT: RunCall = { kind: "timeout" };

describe("reduceRunState", () => {
  test("a run starts from idle and finishes with its elapsed time", () => {
    const running = reduceRunState(initialRunState, { type: "started", source: "a", at: 1000 });
    expect(running).toEqual({ phase: "running", source: "a", startedAt: 1000 });
    expect(reduceRunState(running, { type: "finished", call: TIMEOUT, at: 3500 })).toEqual({
      phase: "finished",
      source: "a",
      elapsedMs: 2500,
      call: TIMEOUT,
    });
  });

  test("a second start while running is ignored", () => {
    const running: RunState = { phase: "running", source: "a", startedAt: 1000 };
    expect(reduceRunState(running, { type: "started", source: "b", at: 2000 })).toBe(running);
  });

  test("a finish without a running request is ignored", () => {
    expect(reduceRunState(initialRunState, { type: "finished", call: TIMEOUT, at: 1 })).toBe(initialRunState);
  });

  test("a new run can start after a finished one", () => {
    const finished: RunState = { phase: "finished", source: "a", elapsedMs: 1, call: TIMEOUT };
    expect(reduceRunState(finished, { type: "started", source: "b", at: 5 })).toEqual({
      phase: "running",
      source: "b",
      startedAt: 5,
    });
  });

  test("a clock that moved backwards never gives a negative elapsed time", () => {
    const running: RunState = { phase: "running", source: "a", startedAt: 1000 };
    expect(reduceRunState(running, { type: "finished", call: TIMEOUT, at: 900 })).toMatchObject({ elapsedMs: 0 });
  });
});

describe("editedSinceRun", () => {
  test.each<[string, RunState, string, boolean]>([
    ["idle", initialRunState, "a", false],
    ["running, unchanged", { phase: "running", source: "a", startedAt: 0 }, "a", false],
    ["running, edited", { phase: "running", source: "a", startedAt: 0 }, "ab", true],
    ["finished, edited", { phase: "finished", source: "a", elapsedMs: 0, call: TIMEOUT }, "b", true],
  ])("%s", (_name, state, source, edited) => {
    expect(editedSinceRun(state, source)).toBe(edited);
  });
});
