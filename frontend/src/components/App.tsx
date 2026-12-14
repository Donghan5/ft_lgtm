import { useCallback, useEffect, useReducer, useRef, useState } from "react";

import { requestRun } from "../api/runApi";
import { initialRunState, isRunning, reduceRunState } from "../state/runState";
import styles from "./App.module.css";
import { CodeEditor } from "./CodeEditor";
import { ResultPanel } from "./ResultPanel";
import { Toolbar } from "./Toolbar";

const EXAMPLE_SOURCE = `#include <stdio.h>

int main(void)
{
    printf("hello, world\\n");
    return 0;
}
`;

function isRunShortcut(event: KeyboardEvent): boolean {
  return event.key === "Enter" && (event.ctrlKey || event.metaKey) && !event.defaultPrevented;
}

export function App() {
  const [state, dispatch] = useReducer(reduceRunState, initialRunState);
  const [source, setSource] = useState(EXAMPLE_SOURCE);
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
      <Toolbar running={running} onRun={startRun} />
      <main className={styles.panels}>
        <CodeEditor initialSource={EXAMPLE_SOURCE} onChange={setSource} onRun={startRun} />
        <ResultPanel state={state} currentSource={source} />
      </main>
    </div>
  );
}
