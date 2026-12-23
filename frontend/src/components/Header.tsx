import styles from "./Header.module.css";

const DASHBOARDS_URL = "http://grafana.lgtm.local/d/";
const DASHBOARDS = [
  { uid: "ft-lgtm-executions", label: "Metrics" },
  { uid: "ft-lgtm-traces", label: "Traces" },
  { uid: "ft-lgtm-profiling", label: "Profiling" },
  { uid: "ft-lgtm-infrastructure", label: "Infrastructure" },
] as const;

export function Header() {
  return (
    <header className={styles.header}>
      <div className={styles.brand}>
        <span className={styles.mark} aria-hidden="true">
          λ
        </span>
        <div>
          <h1 className={styles.name}>WASM Playground</h1>
          <p className={styles.summary}>
            C, Rust, Go, AssemblyScript → WebAssembly · sandboxed with WASI · shared on IPFS · observed with LGTM
          </p>
        </div>
      </div>
      <nav className={styles.links} aria-label="Grafana dashboards">
        {DASHBOARDS.map(({ uid, label }) => (
          <a key={uid} href={`${DASHBOARDS_URL}${uid}`} target="_blank" rel="noopener noreferrer">
            {label}
          </a>
        ))}
      </nav>
    </header>
  );
}
