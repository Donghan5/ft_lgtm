import type { RunOutput } from "../api/runResponse";
import { OUTPUT_CAP_LABEL } from "../state/resultStatus";
import { OutputBlock } from "./OutputBlock";
import styles from "./ResultPanel.module.css";
import { byteLabel } from "./shareText";

export function RunOutputView({ run }: { readonly run: RunOutput }) {
  const { stdout, stderr, truncated } = run;
  return (
    <>
      {stdout === "" ? null : <OutputBlock label="stdout" text={stdout} detail={byteLabel(stdout)} />}
      {stderr === "" ? null : <OutputBlock label="stderr" text={stderr} detail={byteLabel(stderr)} tone="error" />}
      {stdout === "" && stderr === "" ? <p className={styles.note}>The program wrote no output.</p> : null}
      {truncated ? <p className={styles.note}>Output truncated at {OUTPUT_CAP_LABEL}</p> : null}
    </>
  );
}
