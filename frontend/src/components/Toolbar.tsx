import styles from "./Toolbar.module.css";

interface ToolbarProps {
  readonly running: boolean;
  readonly onRun: () => void;
}

export function Toolbar({ running, onRun }: ToolbarProps) {
  return (
    <header className={styles.toolbar}>
      <span className={styles.name}>ft_lgtm</span>
      <label className={styles.language}>
        <span className={styles.languageLabel}>Language</span>
        <select className={styles.select} value="c" disabled>
          <option value="c">C</option>
        </select>
      </label>
      <p className={styles.notice}>Running publishes your code and its output publicly and permanently on IPFS.</p>
      <button
        type="button"
        className={styles.run}
        onClick={onRun}
        disabled={running}
        aria-busy={running}
        title="Run (Ctrl or Cmd + Enter)"
        aria-keyshortcuts="Control+Enter Meta+Enter"
      >
        {running ? <span className={styles.spinner} aria-hidden="true" /> : null}
        {running ? "Running" : "Run"}
      </button>
    </header>
  );
}
