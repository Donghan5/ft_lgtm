import styles from "./Icon.module.css";

export type StatusIconKind = "success" | "error" | "warning";

const PATHS: Readonly<Record<StatusIconKind, string>> = {
  success: "M3 8.5l3 3 7-7",
  error: "M4 4l8 8M12 4l-8 8",
  warning: "M8 3v6M8 12.5v.5",
};

export function StatusIcon({ kind }: { readonly kind: StatusIconKind }) {
  return (
    <svg className={styles.stroke} viewBox="0 0 16 16" aria-hidden="true" focusable="false">
      <path d={PATHS[kind]} />
    </svg>
  );
}
