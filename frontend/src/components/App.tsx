import { useCallback, useEffect, useReducer, useRef, useState } from "react";

import { requestRun, type Language } from "../api/runApi";
import { findExample, LANGUAGE_EXAMPLES } from "../examples/examples";
import { initialRunState, isRunning, reduceRunState } from "../state/runState";
import styles from "./App.module.css";
import { CodeEditor } from "./CodeEditor";
import { ResultPanel } from "./ResultPanel";
import { Toolbar } from "./Toolbar";

function isRunShortcut(event: KeyboardEvent): boolean {
  return event.key === "Enter" && (event.ctrlKey || event.metaKey) && !event.defaultPrevented;
}

const INITIAL_SOURCES: Readonly<Record<Language, string>> = {
  c: LANGUAGE_EXAMPLES.c.initialSource,
  rust: LANGUAGE_EXAMPLES.rust.initialSource,
  go: LANGUAGE_EXAMPLES.go.initialSource,
  assemblyscript: LANGUAGE_EXAMPLES.assemblyscript.initialSource,
};

export function App() {
  const [state, dispatch] = useReducer(reduceRunState, initialRunState);
  const [language, setLanguage] = useState<Language>("c");
  const [sources, setSources] = useState(INITIAL_SOURCES);
  const source = sources[language];
  const running = isRunning(state);

  const requestInFlight = useRef(false);

  const run = useCallback(async () => {
    if (requestInFlight.current) {
      return;
    }
    requestInFlight.current = true;
    dispatch({ type: "started", language, source, at: Date.now() });
    const call = await requestRun(source, language);
    requestInFlight.current = false;
    dispatch({ type: "finished", call, at: Date.now() });
  }, [source, language]);

  const startRun = useCallback(() => {
    void run();
  }, [run]);

  const setSource = useCallback(
    (edited: string) => {
      setSources((current) => ({ ...current, [language]: edited }));
    },
    [language],
  );

  const loadExample = useCallback(
    (id: string) => {
      const example = findExample(language, id);
      if (example !== undefined) {
        setSource(example.source);
      }
    },
    [language, setSource],
  );

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (isRunShortcut(event)) {
        event.preventDefault();
        startRun();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [startRun]);

  return (
    <div className={styles.app}>
      <Toolbar
        running={running}
        language={language}
        source={source}
        onSelectLanguage={setLanguage}
        onSelectExample={loadExample}
        onRun={startRun}
      />
      <main className={styles.panels}>
        <CodeEditor key={language} language={language} source={source} onChange={setSource} onRun={startRun} />
        <ResultPanel state={state} currentLanguage={language} currentSource={source} />
      </main>
    </div>
  );
}
