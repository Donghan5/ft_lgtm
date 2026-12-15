import { isolateHistory } from "@codemirror/commands";
import type { EditorState, TransactionSpec } from "@codemirror/state";

// Isolated in the undo history: one undo restores exactly the code that was replaced, not an earlier state.
export function replaceDocument(state: EditorState, source: string): TransactionSpec {
  return {
    changes: { from: 0, to: state.doc.length, insert: source },
    selection: { anchor: 0 },
    annotations: isolateHistory.of("full"),
  };
}
