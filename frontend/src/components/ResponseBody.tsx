import type { RunCall } from "../api/runApi";
import type { RunResponse } from "../api/runResponse";
import { clientFailureHint } from "../state/resultStatus";
import { Banner } from "./Banner";
import { Diagnostics } from "./Diagnostics";
import styles from "./ResultPanel.module.css";
import { RunOutputView } from "./RunOutputView";
import { ShareLinks } from "./ShareLinks";

function ServiceError({ message, traceId }: { readonly message: string; readonly traceId?: string }) {
  return (
    <>
      <p className={styles.message}>{message}</p>
      {traceId === undefined ? null : (
        <p className={styles.note}>
          Trace ID: <code>{traceId}</code>
        </p>
      )}
    </>
  );
}

function OutcomeBody({ response }: { readonly response: RunResponse }) {
  switch (response.outcome) {
    case "success":
      return (
        <>
          <RunOutputView run={response.run} />
          <ShareLinks share={response.share} shortUrl={response.shortUrl} />
        </>
      );
    case "partial_success":
      return response.warning === "ipfs_upload_failed" ? (
        <>
          <RunOutputView run={response.run} />
          <Banner kind="warning" title="Sharing unavailable: IPFS upload failed" />
        </>
      ) : (
        <>
          <RunOutputView run={response.run} />
          <ShareLinks share={response.share} shortUrl={null} />
          <Banner kind="warning" title="Short URL unavailable" />
        </>
      );
    case "runtime_error":
      return <RunOutputView run={response.run} />;
    case "compile_error":
      return <Diagnostics text={response.diagnostics} />;
    case "invalid_request":
    case "busy":
      return <ServiceError message={response.message} />;
    case "internal_error":
      return <ServiceError message={response.message} traceId={response.traceId} />;
  }
}

export function ResponseBody({ call }: { readonly call: RunCall }) {
  if (call.kind === "response") {
    return <OutcomeBody response={call.response} />;
  }
  return <p className={styles.message}>{clientFailureHint(call)}</p>;
}
