import { LANGUAGES, type Language } from "../api/runApi";
import { findExampleBySource, LANGUAGE_EXAMPLES } from "../examples/examples";
import styles from "./Toolbar.module.css";

interface ToolbarProps {
  readonly running: boolean;
  readonly language: Language;
  readonly source: string;
  readonly onSelectLanguage: (language: Language) => void;
  readonly onSelectExample: (id: string) => void;
  readonly onRun: () => void;
}

const NO_EXAMPLE = "";

function LanguageSelector({ language, onSelectLanguage }: Pick<ToolbarProps, "language" | "onSelectLanguage">) {
  return (
    <label className={styles.field}>
      <span className={styles.fieldLabel}>Language</span>
      <select
        className={styles.select}
        value={language}
        onChange={(event) => {
          const selected = LANGUAGES.find((candidate) => candidate === event.target.value);
          if (selected !== undefined) {
            onSelectLanguage(selected);
          }
        }}
      >
        {LANGUAGES.map((candidate) => (
          <option key={candidate} value={candidate}>
            {LANGUAGE_EXAMPLES[candidate].label}
          </option>
        ))}
      </select>
    </label>
  );
}

function ExampleSelector({
  language,
  source,
  onSelectExample,
}: Pick<ToolbarProps, "language" | "source" | "onSelectExample">) {
  return (
    <label className={styles.field}>
      <span className={styles.fieldLabel}>Example</span>
      <select
        className={styles.select}
        value={findExampleBySource(language, source)?.id ?? NO_EXAMPLE}
        onChange={(event) => {
          onSelectExample(event.target.value);
        }}
      >
        <option value={NO_EXAMPLE} disabled>
          Choose an example
        </option>
        {LANGUAGE_EXAMPLES[language].groups.map((group) => (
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

export function Toolbar({ running, language, source, onSelectLanguage, onSelectExample, onRun }: ToolbarProps) {
  return (
    <header className={styles.toolbar}>
      <span className={styles.name}>ft_lgtm</span>
      <LanguageSelector language={language} onSelectLanguage={onSelectLanguage} />
      <ExampleSelector language={language} source={source} onSelectExample={onSelectExample} />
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
