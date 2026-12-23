import type { ReactNode } from "react";

import styles from "./Banner.module.css";
import { StatusIcon, type StatusIconKind } from "./StatusIcon";

interface BannerProps {
  readonly kind: StatusIconKind | "running";
  readonly title: string;
  readonly children?: ReactNode;
}

export function Banner({ kind, title, children }: BannerProps) {
  return (
    <div className={[styles.banner, styles[kind]].join(" ")}>
      <span className={styles.icon}>{kind === "running" ? null : <StatusIcon kind={kind} />}</span>
      <div className={styles.text}>
        <p className={styles.title}>{title}</p>
        {children === undefined ? null : <p className={styles.detail}>{children}</p>}
      </div>
    </div>
  );
}
