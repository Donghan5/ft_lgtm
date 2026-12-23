import { useEffect, useRef, useState, type ReactNode } from "react";

import { copyText } from "./copyText";
import styles from "./OutputBlock.module.css";

const COPIED_FEEDBACK_MS = 2000;

type CopyFeedback = "none" | "copied" | "selected";

const FEEDBACK_TEXT: Readonly<Record<CopyFeedback, string>> = {
  none: "",
  copied: "Copied",
  selected: "Selected: press Ctrl+C or Cmd+C",
};

function selectContents(element: HTMLElement | null) {
  if (element !== null) {
    window.getSelection()?.selectAllChildren(element);
  }
}

interface OutputBlockProps {
  readonly label: string;
  readonly text: string;
  readonly detail?: string;
  readonly tone?: "normal" | "error";
  readonly children?: ReactNode;
}

export function OutputBlock({ label, text, detail, tone = "normal", children = text }: OutputBlockProps) {
  const [feedback, setFeedback] = useState<CopyFeedback>("none");
  const content = useRef<HTMLPreElement>(null);

  useEffect(() => {
    if (feedback !== "copied") {
      return undefined;
    }
    const timer = window.setTimeout(() => {
      setFeedback("none");
    }, COPIED_FEEDBACK_MS);
    return () => {
      window.clearTimeout(timer);
    };
  }, [feedback]);

  const copy = async () => {
    const copied = (await copyText(text)) === "copied";
    if (!copied) {
      selectContents(content.current);
    }
    setFeedback(copied ? "copied" : "selected");
  };

  return (
    <figure className={styles.block}>
      <figcaption className={styles.head}>
        <span className={styles.label}>{label}</span>
        {detail === undefined ? null : <span className={styles.detail}>{detail}</span>}
        <span className={styles.feedback} role="status">
          {FEEDBACK_TEXT[feedback]}
        </span>
        <button type="button" className={styles.copy} onClick={() => void copy()} aria-label={`Copy ${label}`}>
          Copy
        </button>
      </figcaption>
      <pre ref={content} className={[styles.text, styles[tone]].join(" ")}>
        {children}
      </pre>
    </figure>
  );
}
