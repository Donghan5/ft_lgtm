# Backend image (infrastructure.md §3.1). Build context: backend/.
#   runtime (default): the API server and the guest toolchains below /opt
#   test:              go test -race and the L2 integration tests as UID 10050 (rules/testing.md TS12)

FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS toolchain
ARG WASI_SDK_URL=https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-34/wasi-sdk-34.0-x86_64-linux.tar.gz
ARG WASI_SDK_SHA256=b761e3a0721dbae9c09a0059e5fdb2bf917d1b4a8a7b430fb3b5aafb0984b2c4
COPY link-command.sh /usr/local/bin/link-command.sh
RUN curl -fsSL -o /tmp/wasi-sdk.tar.gz "$WASI_SDK_URL" \
 && echo "$WASI_SDK_SHA256  /tmp/wasi-sdk.tar.gz" | sha256sum -c - \
 && mkdir /opt/wasi-sdk \
 && tar -xzf /tmp/wasi-sdk.tar.gz -C /opt/wasi-sdk --strip-components=1 \
 && rm /tmp/wasi-sdk.tar.gz \
 && cd /opt/wasi-sdk/share/wasi-sysroot \
 && rm -r experimental-coop-threads lib/wasm32-wasip1-threads lib/wasm32-wasip2 lib/wasm32-wasip3 \
    include/wasm32-wasip1-threads include/wasm32-wasip2 include/wasm32-wasip3 \
 && LGTM_TOOLCHAIN_DIR=/opt/wasi-sdk link-command.sh > /opt/wasi-sdk/link-command
COPY toolchains/c/allocations.c /tmp/allocations.c
RUN /opt/wasi-sdk/bin/clang --target=wasm32-wasip1 -O2 -Wall -Wextra -Werror -c /tmp/allocations.c -o /opt/wasi-sdk/allocations.o

FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS go-guest
COPY toolchains/go /tmp/toolchain
RUN /tmp/toolchain/build.sh /opt/go-guest

FROM rust:1.100.1-slim-trixie@sha256:391b75c3f92c9be38199a8c5b93a4e05394f1b33e288aac99f327706f918a578 AS rust-guest
ARG RUST_STD_URL=https://static.rust-lang.org/dist/2026-11-27/rust-std-1.100.1-wasm32-wasip1.tar.gz
ARG RUST_STD_SHA256=3f5e4a1afdba4d8bba2f0b3298f0594221809ca4697b9d42b1d70a4ca20e2670
ADD --checksum=sha256:$RUST_STD_SHA256 $RUST_STD_URL /tmp/rust-std.tar.gz
COPY toolchains/rust/build.sh /tmp/build.sh
RUN /tmp/build.sh /tmp/rust-std.tar.gz /opt/rust
COPY --from=toolchain /opt/wasi-sdk/allocations.o /opt/rust/

FROM node:26.15.0-trixie-slim@sha256:d1bc497dd8ceb2b022365a924f667bca16d1cfe64079911ede70f426a8346818 AS assemblyscript-packages
WORKDIR /opt/assemblyscript
COPY toolchains/assemblyscript/package.json toolchains/assemblyscript/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund && rm -r node_modules/binaryen/bin && cp /usr/local/bin/node .

FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS assemblyscript-guest
COPY --from=assemblyscript-packages /opt/assemblyscript /opt/assemblyscript
COPY toolchains/assemblyscript /tmp/toolchain
RUN /tmp/toolchain/build-runtime.sh /opt/assemblyscript

FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
ENV GOFLAGS=-mod=readonly GOTOOLCHAIN=local
WORKDIR /src
RUN apt-get update --error-on=any -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends xz-utils \
 && rm -rf /var/lib/apt/lists/*
COPY wasmtime-binding.sh ./
RUN ./wasmtime-binding.sh /usr/local/go/bin/go /src/third_party/wasmtime-go
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -o /out/backend ./cmd/server

FROM build AS test
COPY --from=toolchain /opt/wasi-sdk /opt/wasi-sdk
COPY --from=go-guest /opt/go-guest /opt/go-guest
COPY --from=rust-guest /opt/rust /opt/rust
COPY --from=assemblyscript-guest /opt/assemblyscript /opt/assemblyscript
RUN chmod -R a+rX /src /go/pkg/mod
USER 10050:10050
ENV HOME=/tmp GOCACHE=/tmp/go-build LGTM_TOOLCHAIN_DIR=/opt/wasi-sdk LGTM_RUST_DIR=/opt/rust LGTM_GO_DIR=/opt/go-guest \
    LGTM_ASSEMBLYSCRIPT_DIR=/opt/assemblyscript
RUN go test -race -count=1 ./... \
 && go test -tags=integration -count=1 -timeout 15m ./...

FROM debian:trixie-20261123-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS runtime
# Fixed HIGH findings in the pinned base with no newer base build yet (infrastructure.md §3.1, 2026-12-13).
RUN apt-get update --error-on=any -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --only-upgrade --no-install-recommends \
    libc6 libc-bin libssl3t64 openssl-provider-legacy libzstd1 login.defs passwd \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends libatomic1 \
 && rm -rf /var/lib/apt/lists/*
COPY --from=toolchain /opt/wasi-sdk /opt/wasi-sdk
COPY --from=go-guest /opt/go-guest /opt/go-guest
COPY --from=rust-guest /opt/rust /opt/rust
COPY --from=assemblyscript-guest /opt/assemblyscript /opt/assemblyscript
COPY --from=build /out/backend /usr/local/bin/backend
ENV LGTM_TOOLCHAIN_DIR=/opt/wasi-sdk LGTM_RUST_DIR=/opt/rust LGTM_GO_DIR=/opt/go-guest \
    LGTM_ASSEMBLYSCRIPT_DIR=/opt/assemblyscript \
    LGTM_LINK_COMMAND_FILE=/opt/wasi-sdk/link-command
USER 10050:10050
ENTRYPOINT ["/usr/local/bin/backend"]
