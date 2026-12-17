import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { cpp } from "@codemirror/lang-cpp";
import { go } from "@codemirror/lang-go";
import { javascript } from "@codemirror/lang-javascript";
import { rust } from "@codemirror/lang-rust";
import { bracketMatching, indentOnInput, syntaxHighlighting } from "@codemirror/language";
import { EditorState, Prec, type Extension } from "@codemirror/state";
import { EditorView, highlightActiveLineGutter, keymap, lineNumbers } from "@codemirror/view";
import { useEffect, useRef, useState } from "react";

import type { Language } from "../api/runApi";
import { editorHighlightStyle, editorTheme } from "./editorTheme";
import styles from "./CodeEditor.module.css";
import { replaceDocument } from "./replaceDocument";

const DESCRIPTION_ID = "editor-description";
const DESCRIPTION =
  "Tab indents. Press Escape, then Tab, to move focus out of the editor. Ctrl or Cmd + Enter runs the program.";

// AssemblyScript is a subset of TypeScript syntax, so the TypeScript grammar highlights it.
const LANGUAGE_SUPPORT: Readonly<Record<Language, () => Extension>> = {
  c: cpp,
  rust,
  go,
  assemblyscript: () => javascript({ typescript: true }),
};

interface CodeEditorProps {
  readonly language: Language;
  readonly source: string;
  readonly onChange: (source: string) => void;
  readonly onRun: () => void;
}

function editorExtensions(language: Language, onRun: () => void, onChange: (source: string) => void): Extension[] {
  return [
    Prec.highest(
      keymap.of([
        {
          key: "Mod-Enter",
          run: () => {
            onRun();
            return true;
          },
        },
      ]),
    ),
    lineNumbers(),
    highlightActiveLineGutter(),
    history(),
    indentOnInput(),
    bracketMatching(),
    LANGUAGE_SUPPORT[language](),
    syntaxHighlighting(editorHighlightStyle),
    keymap.of([...defaultKeymap, ...historyKeymap, indentWithTab]),
    editorTheme,
    EditorView.contentAttributes.of({ "aria-label": "Source code", "aria-describedby": DESCRIPTION_ID }),
    EditorView.updateListener.of((update) => {
      if (update.docChanged) {
        onChange(update.state.doc.toString());
      }
    }),
  ];
}

// The editor lives in a shadow root: CodeMirror then installs its styles as constructed stylesheets instead of
// <style> elements, which the frontend's Content-Security-Policy default-src 'self' would block (rules/security.md S6).
// The description sits in the same shadow root because aria-describedby does not cross it.
function attachEditorRoot(host: HTMLDivElement): ShadowRoot {
  const root = host.shadowRoot ?? host.attachShadow({ mode: "open" });
  const description = document.createElement("p");
  description.id = DESCRIPTION_ID;
  description.hidden = true;
  description.textContent = DESCRIPTION;
  root.replaceChildren(description);
  return root;
}

// The language is fixed for the life of an editor: App mounts a new one for each language.
export function CodeEditor({ language, source, onChange, onRun }: CodeEditorProps) {
  const [initialSource] = useState(source);
  const host = useRef<HTMLDivElement>(null);
  const viewRef = useRef<EditorView | null>(null);
  const onChangeRef = useRef(onChange);
  const onRunRef = useRef(onRun);

  useEffect(() => {
    onChangeRef.current = onChange;
    onRunRef.current = onRun;
  }, [onChange, onRun]);

  useEffect(() => {
    if (host.current === null) {
      return undefined;
    }
    const root = attachEditorRoot(host.current);
    const extensions = editorExtensions(
      language,
      () => {
        onRunRef.current();
      },
      (edited) => {
        onChangeRef.current(edited);
      },
    );
    const view = new EditorView({ root, parent: root, state: EditorState.create({ doc: initialSource, extensions }) });
    viewRef.current = view;
    return () => {
      viewRef.current = null;
      view.destroy();
      root.replaceChildren();
    };
  }, [initialSource, language]);

  useEffect(() => {
    const view = viewRef.current;
    if (view !== null && view.state.doc.toString() !== source) {
      view.dispatch(replaceDocument(view.state, source));
    }
  }, [source]);

  return (
    <section className={styles.editor} aria-label="Editor">
      <div ref={host} className={styles.host} />
    </section>
  );
}
