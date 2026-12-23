import { PlayIcon } from "./PlayIcon";
import styles from "./RunButton.module.css";

interface RunButtonProps {
  readonly running: boolean;
  readonly onRun: () => void;
}

export function RunButton({ running, onRun }: RunButtonProps) {
  return (
    <button
      type="button"
      className={styles.run}
      onClick={onRun}
      disabled={running}
      aria-busy={running}
      title="Run (Ctrl or Cmd + Enter)"
      aria-keyshortcuts="Control+Enter Meta+Enter"
    >
      {running ? <span className={styles.spinner} aria-hidden="true" /> : <PlayIcon />}
      {running ? "Running…" : "Run"}
      {running ? null : (
        <kbd className={styles.shortcut} aria-hidden="true">
          Ctrl ↵
        </kbd>
      )}
    </button>
  );
}
