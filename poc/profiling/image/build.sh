#!/bin/bash
# Runs inside the backend test image. Compiles every guest twice with the product's commands: off/ as the product does
# today, on/ with allocation counters (C, Rust, AssemblyScript) and function names.
set -euo pipefail
cd "$(dirname "$0")"; here=$PWD; out=/tmp/work; mkdir -p $out/{off,on,lib,log}
sdk=$LGTM_TOOLCHAIN_DIR
(cd .. && go build -o $out/profiling .) &
for f in count/*.c; do "$sdk/bin/clang" --target=wasm32-wasip1 -O2 -c "$f" -o "$out/lib/$(basename "$f" .c).o"; done
"$sdk/bin/llvm-ar" rcs $out/lib/count.a $out/lib/*.o
wrap=; for f in malloc calloc realloc aligned_alloc posix_memalign; do wrap="$wrap --wrap=$f"; done
wrap="$wrap --export-if-defined=lgtm_allocations"
as=$LGTM_ASSEMBLYSCRIPT_DIR; runtime=$out/runtime
mkdir -p $runtime; cp "$as"/node_modules/assemblyscript/std/assembly/rt/{itcms,common,rtrace,tlsf}.ts $runtime
(cd $runtime && git apply -p2 "$here/tlsf.patch")
sed -i 's|"\.\./util/|"util/|; s|"\.\./shared/|"shared/|' $runtime/*.ts
printf 'import "./tlsf";\nimport "./itcms";\n' >$runtime/index.ts
echo 'export { ftCount as lgtm_allocation_count, ftTotal as lgtm_allocation_bytes } from "./tlsf";' >$runtime/counters.ts

compile() {
  local source=$1 mode=$2 name language dir
  name=$(basename "${source%.*}"); language=${source##*.}; [[ $language == as ]] && language=ts
  dir=$(mktemp -d); cp "$source" "$dir/main.$language"; cd "$dir"
  local begun=${EPOCHREALTIME/./}
  case $language in
    c)
      "$sdk/bin/clang" --target=wasm32-wasip1 -O2 -std=gnu23 -fno-crash-diagnostics -D_WASI_EMULATED_PROCESS_CLOCKS -w -c main.c -o main.o
      local extra=; [[ $mode == on ]] && extra="$out/lib/count.a $wrap"
      eval "$(tail -1 "$sdk/link-command") $extra" ;;
    rs)
      local extra=(); [[ $mode == on ]] && for a in $wrap $out/lib/count.a; do extra+=("-Clink-arg=$a"); done
      "$LGTM_RUST_DIR/bin/rustc" --target=wasm32-wasip1 --edition=2024 --crate-name=main -Copt-level=2 -Ccodegen-units=1 \
        -Cstrip=debuginfo -Clink-arg=--threads=1 "${extra[@]}" -Awarnings -o main.wasm main.rs ;;
    go)
      local strip=-s; [[ $mode == on ]] && strip=
      GOOS=wasip1 GOARCH=wasm GOMAXPROCS=2 "$LGTM_GO_DIR/compile" -p main -complete -trimpath "$dir" -importcfg "$LGTM_GO_DIR/importcfg" -o main.o main.go
      GOOS=wasip1 GOARCH=wasm GOMAXPROCS=2 "$LGTM_GO_DIR/link" -importcfg "$LGTM_GO_DIR/importcfg.link" -buildmode=exe $strip -w -o main.wasm main.o ;;
    ts)
      local extra=() use=() g
      [[ $mode == on ]] && { ln -s $runtime rt; extra=(rt/counters.ts --runtime ./rt/index --debug); }
      for g in abort trace seed console crypto performance process Date; do use+=(--use "$g=wasi_$g"); done
      "$as/node" --liftoff-only --v8-pool-size=1 --enable-source-maps "$as/node_modules/assemblyscript/bin/asc.js" main.ts "${extra[@]}" \
        --lib "$(realpath --relative-to=. "$as/node_modules/@assemblyscript/wasi-shim/assembly")" --use ASC_WASI=1 "${use[@]}" --exportStart _start -O2 -o main.wasm ;;
  esac >$out/log/$name.$language.$mode 2>&1 && cp main.wasm "$out/$mode/$name.$language.wasm" && echo "$mode $name.$language $(((${EPOCHREALTIME/./} - begun) / 1000))" || echo "FAILED $mode $name.$language"
  rm -rf "$dir"
}
export -f compile; export sdk out wrap as runtime
wait
ls ../../../frontend/src/examples/*.{c,rs,go,as} ../guests/*.c guests/* | sed "s|^|$here/|" |
  while read -r f; do echo "$f off"; echo "$f on"; done | xargs -P 4 -L 1 bash -c 'compile "$0" "$1"' | sort >$out/build.txt
