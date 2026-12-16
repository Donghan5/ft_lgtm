import type { Language } from "../api/runApi";
import { editedSinceRun, type RunState } from "../state/runState";
import { elapsedLabel, runningSecondsLabel, statusOf } from "../state/resultStatus";
import { ResponseBody } from "./ResponseBody";
import styles from "./ResultPanel.module.css";
import { StatusIcon } from "./StatusIcon";
import { useElapsedMs } from "./useElapsedMs";

interface ResultPanelProps {
  readonly state: RunState;
  readonly currentLanguage: Language;
  readonly currentSource: string;
}

function RunningStatus({ startedAt }: { readonly startedAt: number }) {
  const elapsedMs = useElapsedMs(startedAt);
  return (
    <p className={styles.status}>
      Running… <span aria-hidden="true">{runningSecondsLabel(elapsedMs)}</span>
    </p>
  );
}

export function ResultPanel({ state, currentLanguage, currentSource }: ResultPanelProps) {
  return (
    <section className={styles.panel} aria-label="Result">
      <div aria-live="polite" className={styles.live}>
        {state.phase === "idle" ? <p className={styles.note}>Run the program to see its output here.</p> : null}
        {state.phase === "running" ? <RunningStatus startedAt={state.startedAt} /> : null}
        {state.phase === "finished" ? (
          <p className={styles.status}>
            <StatusIcon kind={statusOf(state.call).tone} />
            {statusOf(state.call).label} · {elapsedLabel(state.elapsedMs)}
          </p>
        ) : null}
      </div>
      {editedSinceRun(state, currentLanguage, currentSource) ? <p className={styles.note}>Edited since run</p> : null}
      {state.phase === "finished" ? <ResponseBody call={state.call} /> : null}
    </section>
  );
}
