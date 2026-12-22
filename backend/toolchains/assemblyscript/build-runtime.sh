#!/bin/bash
# Adds the runtime that counts allocations to the AssemblyScript toolchain in the directory $1: asc's own runtime with
# count-allocations.patch. counters.ts exports the counters to internal/wasm.
set -euo pipefail

toolchain=${1:?usage: build-runtime.sh <toolchain directory>}
patch=$(dirname "$(realpath "$0")")/count-allocations.patch
standard_library=$toolchain/node_modules/assemblyscript/std/assembly/rt
target=$toolchain/counting-runtime

mkdir "$target"
cp "$standard_library"/{common,itcms,rtrace,tlsf}.ts "$target/"
cd "$target"
git apply -p2 "$patch"
# The copies leave the standard library, so its other modules are no longer their neighbours.
sed -i 's|"\.\./util/|"util/|; s|"\.\./shared/|"shared/|' ./*.ts
printf 'import "./tlsf";\nimport "./itcms";\n' >index.ts
cat >counters.ts <<'TS'
export { allocationCount as __lgtm_allocation_count, allocationBytes as __lgtm_allocation_bytes } from "./tlsf";
TS
