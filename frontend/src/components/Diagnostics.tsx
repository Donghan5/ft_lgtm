import { diagnosticTone } from "./diagnosticTone";
import styles from "./Diagnostics.module.css";
import { OutputBlock } from "./OutputBlock";

export function Diagnostics({ text }: { readonly text: string }) {
  return (
    <OutputBlock label="Compiler diagnostics" text={text}>
      {text.split("\n").map((line, index, lines) => (
        <span key={index} className={styles[diagnosticTone(line)]}>
          {index < lines.length - 1 ? `${line}\n` : line}
        </span>
      ))}
    </OutputBlock>
  );
}
