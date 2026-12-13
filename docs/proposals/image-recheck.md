# Backend and frontend image re-check

Requested 2026-12-12 (`docs/milestones.md` §3): re-check the backend and frontend images of `infrastructure.md` §3.1
before the first Dockerfile is written. Checked 2026-12-13 with Trivy 0.77.0 in the project VM (HIGH / CRITICAL; "fixable"
means a fixed version exists) and the Docker Hub tag API. Nothing has been changed; replacing an image needs approval
(`rules/security.md` SC4). After a decision, `infrastructure.md` §3.1 is updated and this file is deleted.

## 1. Results

| Use | Pinned image | Newer build? | Fixable HIGH / CRITICAL | Shipped? |
|---|---|---|---|---|
| Frontend runtime | `nginxinc/nginx-unprivileged:1.30.6-alpine` | **No: last build 2026-10-19** | 33 (5 critical) | Yes |
| Backend runtime | `debian:trixie-20261123-slim` | No (latest `trixie-slim` is the same digest) | 7 | Yes |
| Backend build | `golang:1.27.5-trixie` | No (same digest as `1.27-trixie`) | 7 (OS packages) | No |
| Frontend build | `node:26.15.0-trixie-slim` | No (same digest as `trixie-slim`) | 25 | No |

Counts are unchanged from the 2026-12-12 lookup: no upstream rebuild since then.

## 2. Frontend runtime: nginx-unprivileged is behind upstream

`nginxinc/nginx-unprivileged` has published nothing since 2026-10-19; its `stable` tags still point to nginx 1.30.6.
The official `nginx` image has 1.30.7 (2026-11-20) and **1.30.9** (2026-12-10).

| Image | nginx | Alpine | Fixable HIGH / CRITICAL |
|---|---|---|---|
| `nginxinc/nginx-unprivileged:1.30.6-alpine` (pinned) | 1.30.6 | 3.24.2 | 33, 5 critical: nginx itself (6, critical included), brotli (critical), OpenSSL, libxml2, libxslt, libexpat, curl, musl, busybox, zlib |
| `nginxinc/nginx-unprivileged:1.31.7-alpine` (mainline) | 1.31.7 | 3.24.2 | 27, 1 critical (same OS packages) |
| `nginxinc/nginx-unprivileged:1.30.6-trixie` | 1.30.6 | Debian 13.7 | 69, 1 critical |
| **`nginx:1.30.9-alpine`** `sha256:f4d899d80aace5e118306956588eb256be0a1bcac97058d98e4788cd1c9082d5` | 1.30.9 | 3.24.4 | **3** (busybox, busybox-binsh, ssl_client: one busybox fix) |

| Option | For | Against |
|---|---|---|
| **A. Official `nginx:1.30.9-alpine`** (recommended) | Maintained, 3 findings instead of 33; same license (BSD-2-Clause) and same publisher (NGINX) | Runs as root on port 80 by default. K1 needs: our `nginx.conf` listening on 8080, `pid` and temp paths under an emptyDir, `runAsUser: 101` (the image's `nginx` user). This is what the unprivileged image does for us today |
| B. Keep `nginx-unprivileged:1.30.6-alpine` and wait | No config work | 5 critical, including nginx itself; no sign of a release; the Trivy gate fails images built from this repository (`rules/security.md` §7), so the frontend image would fail `make scan` |
| C. `apk upgrade` in the frontend Dockerfile | Keeps the unprivileged image | Fixes OS packages but not nginx 1.30.6 itself; unpinned packages at build time contradict SC1 |

## 3. Backend runtime: `debian:trixie-20261123-slim`

7 fixable HIGH: `libc6` / `libc-bin` (deb13u6), OpenSSL 3.5.10 (`libssl3t64`, `openssl-provider-legacy`), `libzstd1`.
No newer Debian build exists; Debian publishes about monthly (the last four were 10-20, 10-27, 11-04, 11-23).

| Option | For | Against |
|---|---|---|
| **A. Keep the pin; re-check when the backend Dockerfile is written** (recommended) | A new `trixie-*-slim` build is likely before then; no work now | If the Dockerfile lands first, the Trivy gate fails on these 7 |
| B. `apt-get upgrade` in the Dockerfile | Fixes all 7 now | Unpinned packages at build time contradict SC1; build is not reproducible |
| C. Pin the fixed `.deb` versions explicitly | Reproducible, fixes all 7 | Version list to maintain by hand until the next base build |

Exposure differs: the Go backend uses Go's own TLS, not OpenSSL, while glibc is used by clang, lld and the cgo Wasmtime
binding, so the glibc fix matters most.

## 4. Build stages (not shipped)

- `golang:1.27.5-trixie`: 7 fixable, all Debian OS packages (OpenSSL, `libzstd1`); the Go 1.27.5 toolchain itself has no
  finding. Go 1.27.5 is the newest 1.27 release.
- `node:26.15.0-trixie-slim`: 22 of 25 come from the `tar` package bundled with npm (7.5.22, fixed in 8.0.0), plus
  glibc and `libzstd1`. Not shipped; `node:26.15.0-alpine` has the same 22 `tar` findings and nothing else. No change
  recommended: the build stage stays on Debian like the rest of the toolchain.

## 5. Reproduce

```sh
trivy image --quiet --image-src remote --scanners vuln --severity HIGH,CRITICAL --format json <image@digest>
```
