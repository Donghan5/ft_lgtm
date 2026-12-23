import { useCallback, useEffect, useReducer, useRef, useState } from "react";

import { requestRun, type Language } from "../api/runApi";
import {
  findExample,
  findExampleBySource,
  INITIAL_EXAMPLE_ID,
  LANGUAGE_EXAMPLES,
  type Example,
} from "../examples/examples";
import { initialRunState, isRunning, reduceRunState } from "../state/runState";
import styles from "./App.module.css";
import { EditorPanel } from "./EditorPanel";
import { Footer } from "./Footer";
import { Header } from "./Header";
import { ResultPanel } from "./ResultPanel";

function isRunShortcut(event: KeyboardEvent): boolean {
  return event.key === "Enter" && (event.ctrlKey || event.metaKey) && !event.defaultPrevented;
}

function perLanguage<T>(valueOf: (language: Language) => T): Readonly<Record<Language, T>> {
  return { c: valueOf("c"), rust: valueOf("rust"), go: valueOf("go"), assemblyscript: valueOf("assemblyscript") };
}

function initialExample(language: Language): Example {
  const example = findExample(language, INITIAL_EXAMPLE_ID);
  if (example === undefined) {
    throw new Error(`${language} has no example ${INITIAL_EXAMPLE_ID}`);
  }
  return example;
}

const INITIAL_EXAMPLES = perLanguage(initialExample);
const INITIAL_SOURCES = perLanguage((language) => LANGUAGE_EXAMPLES[language].initialSource);

export function App() {
  const [state, dispatch] = useReducer(reduceRunState, initialRunState);
  const [language, setLanguage] = useState<Language>("c");
  const [sources, setSources] = useState(INITIAL_SOURCES);
  const [chosenExamples, setChosenExamples] = useState(INITIAL_EXAMPLES);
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
      const example = findExampleBySource(language, edited);
      if (example !== undefined) {
        setChosenExamples((current) => ({ ...current, [language]: example }));
      }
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
      <Header />
      <main className={styles.panels}>
        <EditorPanel
          running={running}
          language={language}
          source={source}
          example={chosenExamples[language]}
          onSelectLanguage={setLanguage}
          onSelectExample={loadExample}
          onChange={setSource}
          onRun={startRun}
        />
        <ResultPanel state={state} currentLanguage={language} currentSource={source} />
      </main>
      <Footer />
    </div>
  );
}
