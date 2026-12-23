import type { Language } from "../api/runApi";
import { elapsedLabel, runningSecondsLabel, statusOf } from "../state/resultStatus";
import { editedSinceRun, type RunState } from "../state/runState";
import { Banner } from "./Banner";
import { EmptyState } from "./EmptyState";
import { ResponseBody } from "./ResponseBody";
import styles from "./ResultPanel.module.css";
import { useElapsedMs } from "./useElapsedMs";

interface ResultPanelProps {
  readonly state: RunState;
  readonly currentLanguage: Language;
  readonly currentSource: string;
}

function RunningStatus({ startedAt }: { readonly startedAt: number }) {
  const elapsedMs = useElapsedMs(startedAt);
  return (
    <Banner kind="running" title="Running…">
      <span aria-hidden="true">{runningSecondsLabel(elapsedMs)}</span>
    </Banner>
  );
}

function RunStatus({ state }: { readonly state: RunState }) {
  switch (state.phase) {
    case "idle":
      return null;
    case "running":
      return <RunningStatus startedAt={state.startedAt} />;
    case "finished": {
      const { tone, label } = statusOf(state.call);
      return (
        <Banner kind={tone} title={label}>
          {elapsedLabel(state.elapsedMs)} in total
        </Banner>
      );
    }
  }
}

export function ResultPanel({ state, currentLanguage, currentSource }: ResultPanelProps) {
  return (
    <section className={styles.panel} aria-label="Result">
      <div aria-live="polite">
        <RunStatus state={state} />
      </div>
      {state.phase === "idle" ? <EmptyState /> : null}
      {editedSinceRun(state, currentLanguage, currentSource) ? <p className={styles.note}>Edited since run</p> : null}
      {state.phase === "finished" ? <ResponseBody call={state.call} /> : null}
    </section>
  );
}
