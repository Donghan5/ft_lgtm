import { HighlightStyle } from "@codemirror/language";
import { EditorView } from "@codemirror/view";
import { tags } from "@lezer/highlight";

export const editorTheme = EditorView.theme(
  {
    "&": {
      height: "100%",
      backgroundColor: "var(--color-bg-panel)",
      color: "var(--color-text)",
      fontSize: "var(--text-md)",
    },
    "&.cm-focused": {
      outline: "var(--focus-width) solid var(--color-accent)",
      outlineOffset: "calc(-1 * var(--focus-width))",
    },
    ".cm-scroller": { fontFamily: "var(--font-mono)" },
    ".cm-content": { caretColor: "var(--color-accent)" },
    ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--color-accent)" },
    "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": {
      backgroundColor: "var(--color-bg-elevated)",
    },
    ".cm-activeLine": { backgroundColor: "transparent" },
    ".cm-gutters": {
      backgroundColor: "var(--color-bg-panel)",
      color: "var(--color-text-muted)",
      border: "none",
    },
    ".cm-activeLineGutter": { backgroundColor: "transparent", color: "var(--color-text-secondary)" },
    ".cm-matchingBracket": { backgroundColor: "var(--color-bg-elevated)" },
  },
  { dark: true },
);

export const editorHighlightStyle = HighlightStyle.define([
  { tag: [tags.keyword, tags.controlKeyword, tags.modifier], fontWeight: "var(--weight-medium)" },
  { tag: [tags.typeName, tags.standard(tags.typeName)], fontWeight: "var(--weight-medium)" },
  { tag: [tags.string, tags.character, tags.number, tags.bool], color: "var(--color-text-secondary)" },
  { tag: [tags.processingInstruction, tags.macroName], color: "var(--color-text-secondary)" },
  {
    tag: [tags.comment, tags.lineComment, tags.blockComment],
    color: "var(--color-text-secondary)",
    fontStyle: "italic",
  },
]);
