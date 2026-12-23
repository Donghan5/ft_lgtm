import styles from "./EmptyState.module.css";
import { PlayIcon } from "./PlayIcon";

export function EmptyState() {
  return (
    <div className={styles.empty}>
      <span className={styles.icon}>
        <PlayIcon />
      </span>
      <h2 className={styles.title}>Press Run to see your program come to life</h2>
      <p>
        Your code is compiled to WebAssembly, executed by <strong>Wasmtime</strong> with no network and no filesystem,
        and published with its output to <strong>IPFS</strong>. Every run is traced in Grafana.
      </p>
      <p>
        <kbd>Ctrl</kbd> or <kbd>Cmd</kbd> + <kbd>Enter</kbd> runs from the editor.
      </p>
    </div>
  );
}
