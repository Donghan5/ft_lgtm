import { useEffect, useRef, useState } from "react";

import type { Share } from "../api/runResponse";
import { copyText, type CopyResult } from "./copyText";
import { gatewayText, middleTruncate } from "./shareText";
import styles from "./ShareLinks.module.css";

const PUBLIC_GATEWAY_URL = "https://ipfs.orbitor.dev/ipfs/";
const COPIED_FEEDBACK_MS = 2000;

type CopyFeedback = "none" | CopyResult;

function feedbackText(feedback: CopyFeedback): string {
  switch (feedback) {
    case "none":
      return "";
    case "copied":
      return "Copied";
    case "failed":
      return "Copy failed. The CID is selected below: press Ctrl+C or Cmd+C";
    case "unavailable":
      return "This page cannot use the clipboard over HTTP. The CID is selected below: press Ctrl+C or Cmd+C";
  }
}

function selectForManualCopy(field: HTMLInputElement | null) {
  field?.focus();
  field?.select();
}

export function ShareLinks({ share }: { readonly share: Share }) {
  const [feedback, setFeedback] = useState<CopyFeedback>("none");

  const manualCopy = useRef<HTMLInputElement>(null);
  const manualCopyShown = feedback === "failed" || feedback === "unavailable";
  const publicUrl = `${PUBLIC_GATEWAY_URL}${share.cid}`;

  useEffect(() => {
    if (manualCopyShown) {
      selectForManualCopy(manualCopy.current);
    }
  }, [manualCopyShown]);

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

  const copyCid = async () => {
    const result = await copyText(share.cid);
    setFeedback(result);
    if (result !== "copied") {
      selectForManualCopy(manualCopy.current);
    }
  };

  return (
    <div className={styles.share}>
      <div className={styles.row}>
        <span className={styles.label}>CID</span>
        <span className={styles.cid} title={share.cid}>
          {middleTruncate(share.cid)}
        </span>
        <button type="button" className={styles.copy} onClick={() => void copyCid()} aria-label="Copy CID">
          Copy
        </button>
        <span className={styles.feedback} role="status">
          {feedbackText(feedback)}
        </span>
      </div>
      {manualCopyShown ? (
        <input ref={manualCopy} className={styles.manualCopy} value={share.cid} readOnly aria-label="CID" />
      ) : null}
      <div className={styles.row}>
        <span className={styles.label}>Local gateway</span>
        <a className={styles.cid} href={share.ipfsUrl} target="_blank" rel="noopener noreferrer" title={share.ipfsUrl}>
          {gatewayText(share.ipfsUrl, share.cid)}
        </a>
      </div>
      <div className={styles.row}>
        <span className={styles.label}>Public gateway</span>
        <a className={styles.cid} href={publicUrl} target="_blank" rel="noopener noreferrer" title={publicUrl}>
          {gatewayText(publicUrl, share.cid)}
        </a>
        <span className={styles.hint}>Public propagation may take a few minutes.</span>
      </div>
    </div>
  );
}
