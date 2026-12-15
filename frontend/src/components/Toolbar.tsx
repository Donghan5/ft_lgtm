import { EXAMPLE_GROUPS, findExampleBySource } from "../examples/examples";
import styles from "./Toolbar.module.css";

interface ToolbarProps {
  readonly running: boolean;
  readonly source: string;
  readonly onSelectExample: (id: string) => void;
  readonly onRun: () => void;
}

const NO_EXAMPLE = "";

function ExampleSelector({ source, onSelectExample }: Pick<ToolbarProps, "source" | "onSelectExample">) {
  return (
    <label className={styles.field}>
      <span className={styles.fieldLabel}>Example</span>
      <select
        className={styles.select}
        value={findExampleBySource(source)?.id ?? NO_EXAMPLE}
        onChange={(event) => {
          onSelectExample(event.target.value);
        }}
      >
        <option value={NO_EXAMPLE} disabled>
          Choose an example
        </option>
        {EXAMPLE_GROUPS.map((group) => (
          <optgroup key={group.label} label={group.label}>
            {group.examples.map((example) => (
              <option key={example.id} value={example.id}>
                {example.title}
              </option>
            ))}
          </optgroup>
        ))}
      </select>
    </label>
  );
}

export function Toolbar({ running, source, onSelectExample, onRun }: ToolbarProps) {
  return (
    <header className={styles.toolbar}>
      <span className={styles.name}>ft_lgtm</span>
      <label className={styles.field}>
        <span className={styles.fieldLabel}>Language</span>
        <select className={styles.select} value="c" disabled>
          <option value="c">C</option>
        </select>
      </label>
      <ExampleSelector source={source} onSelectExample={onSelectExample} />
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
