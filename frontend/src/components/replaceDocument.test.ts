import { history, undo } from "@codemirror/commands";
import { EditorState } from "@codemirror/state";
import { expect, test } from "vitest";

import { replaceDocument } from "./replaceDocument";

test("undo after a replacement restores the code including an edit made just before it", () => {
  let state = EditorState.create({ doc: "int a;", extensions: [history()] });
  state = state.update({ changes: { from: 0, insert: "x" }, userEvent: "input.type" }).state;
  state = state.update(replaceDocument(state, "int main(void) {}")).state;
  expect(state.doc.toString()).toBe("int main(void) {}");

  undo({
    state,
    dispatch: (transaction) => {
      state = transaction.state;
    },
  });
  expect(state.doc.toString()).toBe("xint a;");
});
