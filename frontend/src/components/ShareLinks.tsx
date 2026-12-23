import { useEffect, useRef, useState, type ReactNode } from "react";

import type { Share } from "../api/runResponse";
import { copyText, type CopyResult } from "./copyText";
import { gatewayText, middleTruncate, withoutScheme } from "./shareText";
import styles from "./ShareLinks.module.css";

const PUBLIC_GATEWAY_URL = "https://ipfs.orbitor.dev/ipfs/";
const COPIED_FEEDBACK_MS = 2000;

type CopyFeedback = "none" | CopyResult;

function feedbackText(feedback: CopyFeedback, label: string): string {
  switch (feedback) {
    case "none":
      return "";
    case "copied":
      return "Copied";
    case "failed":
      return `Copy failed. The ${label} is selected below: press Ctrl+C or Cmd+C`;
    case "unavailable":
      return `This page cannot use the clipboard over HTTP. The ${label} is selected below: press Ctrl+C or Cmd+C`;
  }
}

function selectForManualCopy(field: HTMLInputElement | null) {
  field?.focus();
  field?.select();
}

interface CopyRowProps {
  readonly label: string;
  readonly value: string;
  readonly children: ReactNode;
}

function CopyRow({ label, value, children }: CopyRowProps) {
  const [feedback, setFeedback] = useState<CopyFeedback>("none");

  const manualCopy = useRef<HTMLInputElement>(null);
  const manualCopyShown = feedback === "failed" || feedback === "unavailable";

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

  const copyValue = async () => {
    const result = await copyText(value);
    setFeedback(result);
    if (result !== "copied") {
      selectForManualCopy(manualCopy.current);
    }
  };

  return (
    <>
      <div className={styles.row}>
        <span className={styles.label}>{label}</span>
        {children}
        <button type="button" className={styles.copy} onClick={() => void copyValue()} aria-label={`Copy ${label}`}>
          Copy
        </button>
        <span className={styles.feedback} role="status">
          {feedbackText(feedback, label)}
        </span>
      </div>
      {manualCopyShown ? (
        <input ref={manualCopy} className={styles.manualCopy} value={value} readOnly aria-label={label} />
      ) : null}
    </>
  );
}

interface ShareLinksProps {
  readonly share: Share;
  readonly shortUrl: string | null;
}

export function ShareLinks({ share, shortUrl }: ShareLinksProps) {
  const publicUrl = `${PUBLIC_GATEWAY_URL}${share.cid}`;
  return (
    <section className={styles.share} aria-label="Sharing">
      <h2 className={styles.title}>Shared on IPFS</h2>
      <CopyRow label="CID" value={share.cid}>
        <span className={styles.cid} title={share.cid}>
          {middleTruncate(share.cid)}
        </span>
      </CopyRow>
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
      {shortUrl === null ? null : (
        <CopyRow label="Short URL" value={shortUrl}>
          <a className={styles.cid} href={shortUrl} target="_blank" rel="noopener noreferrer" title={shortUrl}>
            {withoutScheme(shortUrl)}
          </a>
        </CopyRow>
      )}
    </section>
  );
}
