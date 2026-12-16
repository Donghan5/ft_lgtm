import type { Language, RunCall } from "../api/runApi";

export type RunState =
  | { readonly phase: "idle" }
  | { readonly phase: "running"; readonly language: Language; readonly source: string; readonly startedAt: number }
  | {
      readonly phase: "finished";
      readonly language: Language;
      readonly source: string;
      readonly elapsedMs: number;
      readonly call: RunCall;
    };

export type RunAction =
  | { readonly type: "started"; readonly language: Language; readonly source: string; readonly at: number }
  | { readonly type: "finished"; readonly call: RunCall; readonly at: number };

export const initialRunState: RunState = { phase: "idle" };

export function isRunning(state: RunState): boolean {
  return state.phase === "running";
}

export function reduceRunState(state: RunState, action: RunAction): RunState {
  switch (action.type) {
    case "started":
      return isRunning(state)
        ? state
        : { phase: "running", language: action.language, source: action.source, startedAt: action.at };
    case "finished":
      if (state.phase !== "running") {
        return state;
      }
      return {
        phase: "finished",
        language: state.language,
        source: state.source,
        elapsedMs: Math.max(0, action.at - state.startedAt),
        call: action.call,
      };
  }
}

export function editedSinceRun(state: RunState, language: Language, source: string): boolean {
  return state.phase !== "idle" && (state.language !== language || state.source !== source);
}
