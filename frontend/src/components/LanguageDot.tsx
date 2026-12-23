import type { Language } from "../api/runApi";
import styles from "./LanguageDot.module.css";

export function LanguageDot({ language }: { readonly language: Language }) {
  return <span className={[styles.dot, styles[language]].join(" ")} aria-hidden="true" />;
}
