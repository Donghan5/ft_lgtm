import { HighlightStyle } from "@codemirror/language";
import { EditorView } from "@codemirror/view";
import { tags } from "@lezer/highlight";

export const editorTheme = EditorView.theme(
  {
    "&": {
      height: "100%",
      backgroundColor: "var(--color-bg-inset)",
      color: "var(--color-text)",
      fontSize: "var(--text-md)",
    },
    "&.cm-focused": {
      outline: "var(--focus-width) solid var(--color-link)",
      outlineOffset: "calc(-1 * var(--focus-width))",
    },
    ".cm-scroller": { fontFamily: "var(--font-mono)" },
    ".cm-content": { caretColor: "var(--color-link)", padding: "var(--space-2) 0" },
    ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--color-link)" },
    "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": {
      backgroundColor: "var(--tint-selection)",
    },
    ".cm-activeLine": { backgroundColor: "var(--tint-active-line)" },
    ".cm-gutters": {
      backgroundColor: "var(--color-bg-inset)",
      color: "var(--color-text-muted)",
      border: "none",
      borderRight: "var(--border-width) solid var(--color-border)",
    },
    ".cm-activeLineGutter": { backgroundColor: "transparent", color: "var(--color-link)" },
    "&.cm-focused .cm-matchingBracket": { backgroundColor: "var(--tint-bracket)" },
  },
  { dark: true },
);

export const editorHighlightStyle = HighlightStyle.define([
  {
    tag: [tags.keyword, tags.controlKeyword, tags.modifier, tags.processingInstruction],
    color: "var(--color-syntax-keyword)",
  },
  { tag: [tags.typeName, tags.standard(tags.typeName)], color: "var(--color-syntax-type)" },
  { tag: [tags.function(tags.variableName), tags.macroName], color: "var(--color-syntax-function)" },
  { tag: [tags.string, tags.character], color: "var(--color-syntax-string)" },
  { tag: [tags.number, tags.bool], color: "var(--color-syntax-number)" },
  {
    tag: [tags.comment, tags.lineComment, tags.blockComment],
    color: "var(--color-text-muted)",
    fontStyle: "italic",
  },
]);
