import styles from "./StatusIcon.module.css";

export type StatusIconKind = "success" | "error" | "warning";

const PATHS: Readonly<Record<StatusIconKind, string>> = {
  success: "M3 8.5l3 3 7-7",
  error: "M4 4l8 8M12 4l-8 8",
  warning: "M8 2l6.5 12h-13zM8 6.5v3.5M8 12v.5",
};

export function StatusIcon({ kind }: { readonly kind: StatusIconKind }) {
  return (
    <svg className={[styles.icon, styles[kind]].join(" ")} viewBox="0 0 16 16" aria-hidden="true" focusable="false">
      <path d={PATHS[kind]} />
    </svg>
  );
}
