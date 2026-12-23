import { LANGUAGES, type Language } from "../api/runApi";
import { findExampleBySource, LANGUAGE_EXAMPLES, type Example } from "../examples/examples";
import { CodeEditor } from "./CodeEditor";
import styles from "./EditorPanel.module.css";
import { LanguageDot } from "./LanguageDot";
import { RunButton } from "./RunButton";

interface EditorPanelProps {
  readonly running: boolean;
  readonly language: Language;
  readonly source: string;
  readonly example: Example;
  readonly onSelectLanguage: (language: Language) => void;
  readonly onSelectExample: (id: string) => void;
  readonly onChange: (source: string) => void;
  readonly onRun: () => void;
}

const NO_EXAMPLE = "";
const SANDBOX_LIMITS = ["no network", "no filesystem", "10 MB memory", "5 s time", "10 kB output"] as const;

function LanguageSelector({ language, onSelectLanguage }: Pick<EditorPanelProps, "language" | "onSelectLanguage">) {
  return (
    <select
      className={styles.select}
      aria-label="Language"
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
  );
}

function ExampleSelector({
  language,
  source,
  onSelectExample,
}: Pick<EditorPanelProps, "language" | "source" | "onSelectExample">) {
  return (
    <select
      className={styles.select}
      aria-label="Example"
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
  );
}

function EditorFooter({ running, onRun }: Pick<EditorPanelProps, "running" | "onRun">) {
  return (
    <div className={styles.foot}>
      <div className={styles.conditions}>
        <ul className={styles.limits} aria-label="Sandbox limits">
          {SANDBOX_LIMITS.map((limit) => (
            <li key={limit}>{limit}</li>
          ))}
        </ul>
        <p className={styles.notice}>Running publishes your code and its output publicly and permanently on IPFS.</p>
      </div>
      <RunButton running={running} onRun={onRun} />
    </div>
  );
}

export function EditorPanel(props: EditorPanelProps) {
  const { running, language, source, example, onSelectLanguage, onSelectExample, onChange, onRun } = props;
  return (
    <section className={styles.panel} aria-label="Editor">
      <div className={styles.head}>
        <span className={styles.file}>
          <LanguageDot language={language} />
          {LANGUAGE_EXAMPLES[language].fileName}
        </span>
        <div className={styles.actions}>
          <LanguageSelector language={language} onSelectLanguage={onSelectLanguage} />
          <ExampleSelector language={language} source={source} onSelectExample={onSelectExample} />
          <button
            type="button"
            className={styles.reset}
            disabled={source === example.source}
            title={`Discard your changes and restore "${example.title}"`}
            onClick={() => {
              onSelectExample(example.id);
            }}
          >
            Reset
          </button>
        </div>
      </div>
      <p className={styles.description}>{example.description}</p>
      <CodeEditor key={language} language={language} source={source} onChange={onChange} onRun={onRun} />
      <EditorFooter running={running} onRun={onRun} />
    </section>
  );
}
