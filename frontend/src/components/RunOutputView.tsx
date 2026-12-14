import type { RunOutput } from "../api/runResponse";
import { OUTPUT_CAP_LABEL } from "../state/resultStatus";
import styles from "./ResultPanel.module.css";

function OutputBlock({ label, text }: { readonly label: string; readonly text: string }) {
  if (text === "") {
    return null;
  }
  return (
    <figure className={styles.block}>
      <figcaption className={styles.blockLabel}>{label}</figcaption>
      <pre className={styles.text}>{text}</pre>
    </figure>
  );
}

export function RunOutputView({ run }: { readonly run: RunOutput }) {
  const empty = run.stdout === "" && run.stderr === "";
  return (
    <>
      <OutputBlock label="stdout" text={run.stdout} />
      <OutputBlock label="stderr" text={run.stderr} />
      {empty ? <p className={styles.note}>The program wrote no output.</p> : null}
      {run.truncated ? <p className={styles.note}>Output truncated at {OUTPUT_CAP_LABEL}</p> : null}
    </>
  );
}
