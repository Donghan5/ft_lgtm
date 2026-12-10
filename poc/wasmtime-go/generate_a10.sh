#!/bin/bash
set -euo pipefail

readonly CLANG=$HOME/a2/wasi-sdk/bin/clang
readonly OUTPUT_DIR=${GUEST_DIR:?}/a10
readonly COMPILE_TIMEOUT=15

write_asm_source() {
  local count=$1 body=$2
  cat <<SOURCE
volatile int g_value;
int foo(int a) { return a ^ g_value; }
int main(void)
{
	int x = g_value;
	__asm__ volatile(".rept $count\n$body\n.endr" : "+r"(x));
	g_value = x;
	return foo(x);
}
SOURCE
}

write_macro_source() {
  local levels=$1 level
  echo 'volatile int g_value;'
  echo '#define L0 x = x * 31 + y; if (x & 64) y ^= x >> 3; else y += g_value;'
  for ((level = 1; level <= levels; level++)); do
    echo "#define L$level L$((level - 1)) L$((level - 1))"
  done
  echo "int main(void){int x = g_value, y = 1; L$levels return x + y;}"
}

write_function_source() {
  local levels=$1 level
  echo 'volatile int g_value;'
  echo '#define CAT2(a,b) a##b'
  echo '#define CAT(a,b) CAT2(a,b)'
  echo '#define F0 __attribute__((used)) static int CAT(f, __COUNTER__)(int x){ for (int i = 0; i < x; i++) x ^= g_value * i; return x; }'
  for ((level = 1; level <= levels; level++)); do
    echo "#define F$level F$((level - 1)) F$((level - 1))"
  done
  echo "F$levels"
  echo 'int main(void){return g_value;}'
}

build() {
  local name=$1 opt=$2 began status=0 module=-
  began=$EPOCHREALTIME
  timeout "$COMPILE_TIMEOUT" env -i "$CLANG" --target=wasm32-wasip1 "$opt" -w \
    -o "$OUTPUT_DIR/$name.part" "$OUTPUT_DIR/$name.c" 2>"$OUTPUT_DIR/$name.err" || status=$?
  if ((status == 0)); then
    mv "$OUTPUT_DIR/$name.part" "$OUTPUT_DIR/$name.wasm"
    module=$(stat -c %s "$OUTPUT_DIR/$name.wasm")
  fi
  printf '%-16s src=%5d B clang=%6.2fs status=%d wasm=%s %s\n' "$name" "$(stat -c %s "$OUTPUT_DIR/$name.c")" \
    "$(awk "BEGIN{print $EPOCHREALTIME-$began}")" "$status" "$module" "$(head -c 150 "$OUTPUT_DIR/$name.err" | tr '\n' ' ')"
}

build_asm() {
  local pattern=$1 count=$2 body=$3
  write_asm_source "$count" "$body" >"$OUTPUT_DIR/$pattern$count.c"
  build "$pattern$count" -O0
}

main() {
  local count levels opt
  mkdir -p "$OUTPUT_DIR"
  for count in 10000 100000 400000 700000; do
    build_asm linear "$count" 'local.get %0\ni32.const 7\ni32.mul\nlocal.set %0'
    build_asm branch "$count" 'block\nlocal.get %0\nbr_if 0\nlocal.get %0\ni32.const 1\ni32.add\nlocal.set %0\nend_block'
    build_asm call "$count" 'local.get %0\ncall foo\nlocal.set %0'
  done
  for levels in 12 15 17; do
    for opt in -O0 -O2; do
      write_macro_source "$levels" >"$OUTPUT_DIR/macro$levels$opt.c"
      build "macro$levels$opt" "$opt"
    done
    write_function_source "$levels" >"$OUTPUT_DIR/functions$levels.c"
    build "functions$levels" -O0
  done
}

main
