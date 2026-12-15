import { useCallback, useEffect, useReducer, useRef, useState } from "react";

import { requestRun } from "../api/runApi";
import { findExample, INITIAL_SOURCE } from "../examples/examples";
import { initialRunState, isRunning, reduceRunState } from "../state/runState";
import styles from "./App.module.css";
import { CodeEditor } from "./CodeEditor";
import { ResultPanel } from "./ResultPanel";
import { Toolbar } from "./Toolbar";

function isRunShortcut(event: KeyboardEvent): boolean {
  return event.key === "Enter" && (event.ctrlKey || event.metaKey) && !event.defaultPrevented;
}

export function App() {
  const [state, dispatch] = useReducer(reduceRunState, initialRunState);
  const [source, setSource] = useState(INITIAL_SOURCE);
  const running = isRunning(state);

  const requestInFlight = useRef(false);

  const run = useCallback(async () => {
    if (requestInFlight.current) {
      return;
    }
    requestInFlight.current = true;
    dispatch({ type: "started", source, at: Date.now() });
    const call = await requestRun(source, "c");
    requestInFlight.current = false;
    dispatch({ type: "finished", call, at: Date.now() });
  }, [source]);

  const startRun = useCallback(() => {
    void run();
  }, [run]);

  const loadExample = useCallback((id: string) => {
    const example = findExample(id);
    if (example !== undefined) {
      setSource(example.source);
    }
  }, []);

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
      <Toolbar running={running} source={source} onSelectExample={loadExample} onRun={startRun} />
      <main className={styles.panels}>
        <CodeEditor source={source} onChange={setSource} onRun={startRun} />
        <ResultPanel state={state} currentSource={source} />
      </main>
    </div>
  );
}
