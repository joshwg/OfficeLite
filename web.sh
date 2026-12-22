#!/usr/bin/env bash
# Build and run OfficeLite's web server (cmd/officeweb) and its
# WebAssembly client (cmd/officelite built with GOOS=js GOARCH=wasm).
#
#   ./web.sh build                 client + Linux server into bin/web/
#   ./web.sh run                   build, then serve on http://localhost:7100
#                                  with data in bin/webdata/
#   ./web.sh admin NAME            create an administrator in bin/webdata/
#   ./web.sh password NAME         set the password of user NAME in bin/webdata/
#   ./web.sh package               build for the server (linux/amd64) into
#                                  bin/officeweb-<version>.tar.gz
#   ./web.sh --help                show this help
#
# The client is precompressed (officelite.wasm.br with brotli when it is
# installed — sudo apt install brotli — and .gz always) so the server can
# send the small copy.
#
# A build is skipped when its sources are unchanged since the last one
# (stamp files in bin/web/), so "build" then "package" builds only once.
# Delete bin/web/ to force a full rebuild.
set -euo pipefail

cd "$(dirname "$0")"
ROOT=$(pwd)
OUT="$ROOT/bin/web"
DATA="$ROOT/bin/webdata"

# How often (seconds) a long step reports that it is still running.
PROGRESS_EVERY=10

# step prints what the script is about to do.
step() {
    printf '==> %s\n' "$*"
}

# with_progress runs a command that may take a while: every
# PROGRESS_EVERY seconds it prints how long the command has been running,
# then how long it took. The command runs in the foreground, so Ctrl+C
# stops it; its output and a failure (which stops the script) pass through.
with_progress() {
    local start=$SECONDS ticker status=0
    (
        n=0
        while sleep "$PROGRESS_EVERY"; do
            n=$((n + PROGRESS_EVERY))
            printf '    ... still working (%ds)\n' "$n"
        done
    ) &
    ticker=$!
    # Stop the ticker however the script ends (failure, Ctrl+C).
    trap 'kill "$ticker" 2>/dev/null || true' EXIT
    "$@" || status=$?
    kill "$ticker" 2>/dev/null || true
    wait "$ticker" 2>/dev/null || true
    trap - EXIT
    if ((status != 0)); then
        printf '    failed after %ds\n' $((SECONDS - start)) >&2
        exit "$status"
    fi
    printf '    done in %ds\n' $((SECONDS - start))
}

# fingerprint prints a hash of everything that goes into building Go
# package $1 for the current GOOS/GOARCH: the toolchain version, the target,
# go.mod/go.sum, every Go, assembly and embedded file of the package and its
# non-standard dependencies, and any further arguments (flags, tools).
fingerprint() {
    local pkg=$1
    shift
    {
        go version
        go env GOOS GOARCH
        printf '%s\n' "$@"
        cat go.mod go.sum
        go list -deps -f '{{if not .Standard}}{{$d:=.Dir}}{{range .GoFiles}}{{$d}}/{{.}}
{{end}}{{range .SFiles}}{{$d}}/{{.}}
{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}
{{end}}{{end}}' "$pkg" | xargs -d '\n' sha256sum
    } | sha256sum | cut -d' ' -f1
}

# up_to_date reports whether stamp file $1 holds fingerprint $2 and every
# remaining argument (the build's outputs) exists, so the build can be skipped.
up_to_date() {
    local stamp=$1 print=$2
    shift 2
    [[ -f "$stamp" && "$(cat "$stamp")" == "$print" ]] || return 1
    local f
    for f in "$@"; do
        [[ -e "$f" ]] || return 1
    done
}

# build_client builds the WebAssembly client into $OUT/client, unless the
# last build there came from the same sources (e.g. build, then package).
build_client() {
    local stamp="$OUT/client/.stamp" print have_brotli=no outputs
    command -v brotli >/dev/null && have_brotli=yes
    print=$(GOOS=js GOARCH=wasm fingerprint ./cmd/officelite "-trimpath -ldflags -s -w" "brotli=$have_brotli")
    outputs=("$OUT/client/officelite.wasm" "$OUT/client/officelite.wasm.gz" "$OUT/client/wasm_exec.js")
    [[ $have_brotli == yes ]] && outputs+=("$OUT/client/officelite.wasm.br")
    if up_to_date "$stamp" "$print" "${outputs[@]}"; then
        step "WebAssembly client is up to date"
        return
    fi
    mkdir -p "$OUT/client"
    rm -f "$stamp"
    step "Building the WebAssembly client"
    with_progress env GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w" -o "$OUT/client/officelite.wasm" ./cmd/officelite
    # install, not cp: the toolchain's copy is read-only.
    install -m 0644 "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$OUT/client/"
    rm -f "$OUT/client/officelite.wasm.br" "$OUT/client/officelite.wasm.gz"
    if command -v brotli >/dev/null; then
        step "Compressing the client with brotli"
        with_progress brotli -q 11 -k "$OUT/client/officelite.wasm"
    else
        step "Skipping brotli (not installed: sudo apt install brotli)"
    fi
    step "Compressing the client with gzip"
    with_progress gzip -9 -k "$OUT/client/officelite.wasm"
    ls -l "$OUT/client"
    echo "$print" >"$stamp"
}

# build_server builds the server for GOOS/GOARCH (default: this machine),
# unless the last build came from the same sources for the same target.
build_server() {
    local stamp="$OUT/.officeweb.stamp" print target
    target="${GOOS:-$(go env GOOS)}/${GOARCH:-$(go env GOARCH)}"
    print=$(CGO_ENABLED=0 fingerprint ./cmd/officeweb "-trimpath")
    if up_to_date "$stamp" "$print" "$OUT/officeweb"; then
        step "Server ($target) is up to date"
        return
    fi
    rm -f "$stamp"
    step "Building the server ($target)"
    with_progress env CGO_ENABLED=0 go build -trimpath -o "$OUT/officeweb" ./cmd/officeweb
    echo "$print" >"$stamp"
}

case "${1:-}" in
-h | --help | help)
    sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'
    ;;
build)
    build_client
    build_server
    echo "built $OUT"
    ;;
run)
    build_client
    build_server
    mkdir -p "$DATA"
    step "Serving on http://localhost:7100 (Ctrl+C stops it)"
    # Over http://localhost browsers accept Secure cookies, so no
    # -insecure-cookies is needed.
    exec "$OUT/officeweb" -data "$DATA" -client "$OUT/client" -addr 127.0.0.1:7100
    ;;
admin)
    [[ -n "${2:-}" ]] || { echo "usage: $0 admin NAME" >&2; exit 2; }
    build_server
    mkdir -p "$DATA"
    step "Creating administrator $2"
    exec "$OUT/officeweb" -data "$DATA" -create-admin "$2"
    ;;
password)
    [[ -n "${2:-}" ]] || { echo "usage: $0 password NAME" >&2; exit 2; }
    build_server
    step "Setting the password of $2"
    exec "$OUT/officeweb" -data "$DATA" -reset-password "$2"
    ;;
package)
    build_client
    GOOS=linux GOARCH=amd64 build_server
    version=$(sed -n 's/^const Version = "\(.*\)"/\1/p' common/version/version.go)
    pkg="$ROOT/bin/officeweb-$version"
    step "Packaging version $version"
    rm -rf "$pkg"
    mkdir -p "$pkg"
    cp -r "$OUT/officeweb" "$OUT/client" web/deploy/* "$pkg/"
    with_progress tar -C "$ROOT/bin" -czf "$pkg.tar.gz" "officeweb-$version"
    echo "packaged $pkg.tar.gz"
    ;;
*)
    sed -n '2,19p' "$0" | sed 's/^# \{0,1\}//'
    exit 2
    ;;
esac
