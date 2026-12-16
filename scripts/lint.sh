#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
source scripts/gate.sh

readonly SUPPRESSIONS='//nolint|//revive:disable|//gocyclo:ignore|#nosec|eslint-disable|stylelint-disable|@ts-ignore|@ts-expect-error|Code generated .* DO NOT EDIT'
readonly FOREIGN_BUILD_TAG='^\s*//go:build(?! integration$)|^\s*//\s*\+build'

gofmt_is_clean() {
  local unformatted
  unformatted=$("$(dirname "$GO")/gofmt" -l backend/cmd backend/internal) || return 1
  [[ -z $unformatted ]] || { echo "$unformatted"; return 1; }
}

in_backend() {
  (cd backend && "$@")
}

core_builds_without_cgo() {
  in_backend env CGO_ENABLED=0 "$GO" build ./internal/run/...
}

recover_only_in_httpapi() {
  local matches status=0
  matches=$(grep_committable 'backend/*.go' -n 'recover(') || status=$?
  ((status <= 1)) || return 1
  matches=$(awk '!/^backend\/internal\/httpapi\//' <<<"$matches")
  [[ -z $matches ]] || { echo "$matches"; return 1; }
}

lint_go() {
  step "gofmt" gofmt_is_clean
  step "go vet" in_backend "$GO" vet -tags=integration ./...
  step "golangci-lint" in_backend golangci-lint run --config ../.golangci.yml ./...
  step "golangci-lint advisory pass ran (F4-F6 findings never fail the gate)" \
    in_backend golangci-lint run --config ../.golangci-advisory.yml --issues-exit-code=0 ./...
  if compgen -G 'backend/internal/run/*.go' >/dev/null; then
    step "internal/run builds with CGO_ENABLED=0" core_builds_without_cgo
  else
    not_configured "CGO_ENABLED=0 build of internal/run: no Go files yet"
  fi
}

# Existing committable TypeScript sources under frontend/src/, relative to frontend/, one per line. A name git would
# still quote (control characters, quotes, backslashes) fails instead of being skipped.
frontend_sources() {
  local listing file
  listing=$(git -c safe.directory="$PWD" -c core.quotePath=false ls-files -co --exclude-standard -- \
    'frontend/src/*.ts' 'frontend/src/*.tsx') || return 1
  while IFS= read -r file; do
    [[ -z $file ]] && continue
    [[ $file == \"* ]] && { echo "unsupported file name: $file" >&2; return 1; }
    [[ -f $file ]] && echo "${file#frontend/}"
  done <<<"$listing"
}

# rules/clean-code.md 4: strict and noUncheckedIndexedAccess, no strict-family option turned back off, type checking
# not disabled, every source compiled.
readonly TSCONFIG_REQUIRED='.compilerOptions
  | .strict == true and .noUncheckedIndexedAccess == true and .noCheck != true
  and all(.[("strictNullChecks", "strictFunctionTypes", "strictBindCallApply", "strictPropertyInitialization",
    "strictBuiltinIteratorReturn", "noImplicitAny", "noImplicitThis", "alwaysStrict",
    "useUnknownInCatchVariables")]; . != false)'

tsconfig_is_strict() {
  in_frontend tsc --showConfig -p . |
    jq -e "$TSCONFIG_REQUIRED" >/dev/null
}

tsconfig_covers_sources() {
  local sources compiled missing status=0
  sources=$(frontend_sources) || return 1
  [[ -n $sources ]] || return 0
  compiled=$(in_frontend tsc --listFilesOnly -p .) || return 1
  missing=$(grep -vxFf <(printf '%s\n' "$compiled") <(sed "s#^#$PWD/frontend/#" <<<"$sources")) || status=$?
  ((status <= 1)) || return 1
  [[ -z $missing ]] || { echo "not compiled by tsconfig.json: $missing"; return 1; }
}

# Prints {"file", "ignored", "rules"} per file, as ESLint resolves its configuration.
readonly ESLINT_RESOLVE='
  const { ESLint } = await import("eslint");
  const eslint = new ESLint();
  for (const file of process.argv.slice(1)) {
    const ignored = await eslint.isPathIgnored(file);
    const config = ignored ? undefined : await eslint.calculateConfigForFile(file);
    console.log(JSON.stringify({ file, ignored, rules: config?.rules ?? {} }));
  }'

# Names of the rules a resolved configuration fails: F1-F3 (rules/clean-code.md 5) on .ts files, which hold the
# functions without JSX; E6 and react-hooks on every file; fetch restricted outside src/api/ (clean-architecture 7).
readonly ESLINT_REQUIRED='
  def severity: if type == "array" then .[0] else . end | if . == "error" then 2 else . end;
  def options: if type == "array" and length > 1 then .[1] else null end;
  def limit: options | if type == "object" then (.max // .maximum) else . end;
  def on($rule): ((.rules[$rule] // 0) | severity) == 2;
  def within($rule; $max): on($rule) and (((.rules[$rule] | limit) // 1e9) <= $max);
  def counts_every_line: (.rules["max-lines-per-function"] | options) as $o
    | ($o | type) != "object" or ($o.skipBlankLines != true and $o.skipComments != true);
  def fetch_restricted: (.rules["no-restricted-globals"] // [0]) as $r
    | on("no-restricted-globals") and any($r[1:][]; . == "fetch" or .name? == "fetch");
  . as $c
  | if .ignored then ["ignored by ESLint"] else
      [ (if (.file | endswith(".ts")) then
          (["max-lines-per-function", 50], ["complexity", 10], ["max-depth", 3])
          | select(. as [$rule, $max] | $c | within($rule; $max) | not) | .[0]
        else empty end),
        (if (.file | endswith(".ts")) and (counts_every_line | not) then "max-lines-per-function counts every line"
         else empty end),
        (("react-hooks/rules-of-hooks", "react-hooks/exhaustive-deps", "@typescript-eslint/switch-exhaustiveness-check",
          "@typescript-eslint/no-floating-promises", "@typescript-eslint/no-misused-promises")
         | select(. as $rule | $c | on($rule) | not)),
        (if (.file | startswith("src/api/") | not) and (fetch_restricted | not) then "no-restricted-globals fetch"
         else empty end) ]
    end
  | select(length > 0) | "\($c.file): \(join(", "))"'

# Checks every source file and a probe in each place that has none yet, so a directory override cannot slip through.
eslint_config_enforces_rules() {
  local sources violations file files=(src/gate-probe.ts src/components/gate-probe.tsx)
  sources=$(frontend_sources) || return 1
  while IFS= read -r file; do
    [[ -n $file ]] && files+=("$file")
  done <<<"$sources"
  violations=$(
    cd frontend && node --input-type=module -e "$ESLINT_RESOLVE" -- "${files[@]}" | jq -r "$ESLINT_REQUIRED"
  ) || return 1
  [[ -z $violations ]] || { echo "$violations"; return 1; }
}

lint_frontend() {
  step "npm ci" install_frontend_dependencies || return 0
  step "tsconfig: strict, noUncheckedIndexedAccess, type checking on" tsconfig_is_strict
  step "tsconfig compiles every source under src/" tsconfig_covers_sources
  step "tsc" in_frontend tsc --noEmit -p .
  step "ESLint config enforces F1-F3, E6, react-hooks and the fetch boundary on every source" eslint_config_enforces_rules
  step "ESLint" in_frontend eslint --max-warnings 0 .
  step "stylelint" in_frontend stylelint --max-warnings 0 --allow-empty-input 'src/**/*.css'
  step "Prettier" in_frontend prettier --check .
}

main() {
  step "recover( only in internal/httpapi (R8)" recover_only_in_httpapi
  step "no lint suppression directive (F13)" finds_nothing 'backend' -nE "$SUPPRESSIONS"
  step "no lint suppression directive in frontend (F13)" finds_nothing 'frontend' -nE "$SUPPRESSIONS"
  step "no build tag other than integration (F13)" finds_nothing 'backend/*.go' -nP "$FOREIGN_BUILD_TAG"
  if has_go_packages "Go lint"; then
    lint_go
  fi
  if has_frontend_project "frontend lint"; then
    lint_frontend
  fi
  step "DESIGN.md color table matches tokens.css (DESIGN.md 11)" node scripts/contrast-table.mjs
  step "free Go build cache" free_go_build_cache
  finish
}

main
