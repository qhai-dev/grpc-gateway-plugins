#!/usr/bin/env bash
# Verification helper for the protoc-gen-grpc-gateway-typescript generator.
#
#   verify.sh doctor
#   verify.sh build
#   verify.sh gen <run-dir> <proto-root> <out-dir> <param> <proto>...
#   verify.sh typecheck <run-dir>
#   verify.sh execute <run-dir> <entry.ts>
#
# Every run lives in its own <run-dir>; evidence logs are written under
# <run-dir>/evidence/. Copy the ones you want to keep to
# bin/verify-artifacts/<feature>/ before cleanup.
set -euo pipefail

script_dir="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$script_dir/../../../.." && pwd)"
plugin="$root/bin/protoc-gen-grpc-gateway-typescript"
api_include="$root/third_party/protoc-gen-grpc-gateway-ts/integration_tests"
tsc="$root/examples/bookstore/node_modules/typescript/bin/tsc"

winpath() {
  if command -v cygpath >/dev/null 2>&1; then
    cygpath -w "$1"
  else
    printf '%s' "$1"
  fi
}

protoc_include() {
  if [ -n "${PROTOC_INCLUDE:-}" ]; then
    printf '%s' "$PROTOC_INCLUDE"
  else
    printf '%s' "$(dirname "$(dirname "$(command -v protoc)")")/include"
  fi
}

die() { printf 'verify.sh: %s\n' "$*" >&2; exit 1; }

cmd_doctor() {
  local ok=0
  printf 'repo: %s\n' "$root"
  if command -v git >/dev/null 2>&1 && git -C "$root" rev-parse --short HEAD >/dev/null 2>&1; then
    printf 'revision: %s%s\n' "$(git -C "$root" rev-parse --short HEAD)" \
      "$([ -n "$(git -C "$root" status --porcelain)" ] && printf ' (dirty)')"
  else
    printf 'revision: unavailable\n'; ok=1
  fi
  if command -v go >/dev/null 2>&1; then
    printf 'go: %s\n' "$(go version)"
  else
    printf 'go: MISSING\n'; ok=1
  fi
  if command -v protoc >/dev/null 2>&1; then
    printf 'protoc: %s\n' "$(protoc --version)"
    local inc; inc="$(protoc_include)"
    if [ -f "$inc/google/protobuf/timestamp.proto" ]; then
      printf 'protoc include: %s\n' "$inc"
    else
      printf 'protoc include: MISSING google/protobuf/timestamp.proto under %s (set PROTOC_INCLUDE)\n' "$inc"; ok=1
    fi
  else
    printf 'protoc: MISSING\n'; ok=1
  fi
  if [ -f "$api_include/google/api/annotations.proto" ]; then
    printf 'google/api include: %s\n' "$api_include"
  else
    printf 'google/api include: MISSING under %s\n' "$api_include"; ok=1
  fi
  if command -v node >/dev/null 2>&1; then
    printf 'node: %s\n' "$(node --version)"
  else
    printf 'node: MISSING\n'; ok=1
  fi
  if [ -f "$tsc" ]; then
    printf 'tsc: %s\n' "$(node "$(winpath "$tsc")" --version)"
  else
    printf 'tsc: MISSING (run: cd examples/bookstore && npm install)\n'; ok=1
  fi
  if [ -x "$plugin" ]; then
    printf 'plugin binary: present at %s\n' "$plugin"
  else
    printf 'plugin binary: not built yet (verify.sh gen builds it)\n'
  fi
  return "$ok"
}

cmd_build() {
  (cd "$root" && go build -o "$plugin" .)
  printf 'built %s\n' "$plugin"
}

cmd_gen() {
  [ "$#" -ge 5 ] || die "usage: verify.sh gen <run-dir> <proto-root> <out-dir> <param> <proto>..."
  local run_dir="$1" proto_root="$2" out_dir="$3" param="$4"; shift 4
  mkdir -p "$run_dir/evidence" "$out_dir"
  cmd_build >/dev/null
  local log="$run_dir/evidence/gen.log"
  local -a args=(
    -I "$(winpath "$proto_root")"
    -I "$(winpath "$(protoc_include)")"
    -I "$(winpath "$api_include")"
    --plugin=protoc-gen-ts="$(winpath "$plugin")"
    "--ts_out=${param}:$(winpath "$out_dir")"
    "$@"
  )
  {
    printf 'command: protoc'
    printf ' %q' "${args[@]}"
    printf '\n'
  } > "$log"
  local status=0
  protoc "${args[@]}" >> "$log" 2>&1 || status=$?
  printf 'exit: %s\n' "$status" >> "$log"
  if [ "$status" -eq 0 ]; then
    (cd "$out_dir" && find . -name '*.pb.gw.ts' -type f | sort) > "$run_dir/evidence/generated-files.txt"
  fi
  printf 'protoc exit %s; log: %s\n' "$status" "$log"
  return "$status"
}

tsconfig_body() {
  local out_dir="$1" no_emit="$2"
  cat <<EOF
{
  "compilerOptions": {
    "strict": true,
    "exactOptionalPropertyTypes": true,
    "noUncheckedIndexedAccess": true,
    "verbatimModuleSyntax": true,
    "module": "NodeNext",
    "moduleResolution": "NodeNext",
    "target": "ES2022",
    "lib": ["ES2022", "DOM"],
    "noEmit": $no_emit,
    "skipLibCheck": true,
    "outDir": "./dist"
  },
  "include": ["**/*.ts"],
  "exclude": ["dist"]
}
EOF
}

cmd_typecheck() {
  [ "$#" -ge 1 ] || die "usage: verify.sh typecheck <run-dir>"
  local run_dir="$1"
  [ -f "$tsc" ] || die "tsc missing; run: cd examples/bookstore && npm install"
  local cfg="$run_dir/tsconfig.json"
  if [ ! -f "$cfg" ]; then
    cfg="$run_dir/tsconfig.verify.json"
    tsconfig_body "$run_dir" true > "$cfg"
  fi
  if [ ! -f "$run_dir/package.json" ]; then
    printf '{"private":true,"type":"module"}\n' > "$run_dir/package.json"
  fi
  local log="$run_dir/evidence/typecheck.log"
  local status=0
  node "$(winpath "$tsc")" -p "$(winpath "$cfg")" > "$log" 2>&1 || status=$?
  printf 'exit: %s\n' "$status" >> "$log"
  printf 'tsc exit %s; log: %s\n' "$status" "$log"
  return "$status"
}

cmd_execute() {
  [ "$#" -ge 2 ] || die "usage: verify.sh execute <run-dir> <entry.ts>"
  local run_dir="$1" entry="$2"
  [ -f "$tsc" ] || die "tsc missing; run: cd examples/bookstore && npm install"
  local cfg="$run_dir/tsconfig.execute.json"
  tsconfig_body "$run_dir" false > "$cfg"
  if [ ! -f "$run_dir/package.json" ]; then
    printf '{"private":true,"type":"module"}\n' > "$run_dir/package.json"
  fi
  local log="$run_dir/evidence/execute.log"
  {
    printf 'command: node %s\n' "$(winpath "$tsc") -p $(winpath "$cfg")"
  } > "$log"
  local status=0
  node "$(winpath "$tsc")" -p "$(winpath "$cfg")" >> "$log" 2>&1 || status=$?
  printf 'tsc exit: %s\n' "$status" >> "$log"
  if [ "$status" -eq 0 ]; then
    local js="$run_dir/dist/${entry%.ts}.js"
    printf 'command: node %s\n' "$(winpath "$js")" >> "$log"
    node "$(winpath "$js")" >> "$log" 2>&1 || status=$?
    printf 'node exit: %s\n' "$status" >> "$log"
  fi
  printf 'execute exit %s; log: %s\n' "$status" "$log"
  return "$status"
}

sub="${1:-}"; shift || true
case "$sub" in
  doctor) cmd_doctor "$@" ;;
  build) cmd_build "$@" ;;
  gen) cmd_gen "$@" ;;
  typecheck) cmd_typecheck "$@" ;;
  execute) cmd_execute "$@" ;;
  *) die "unknown command '${sub}'; use doctor|build|gen|typecheck|execute" ;;
esac
