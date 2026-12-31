#!/usr/bin/env bash
# Builds the speech engine smithy embeds (ADR 0029): TinyASR's library as WebAssembly, from the commit below, into
# apps/cli/internal/surface/dictation/tinyasr.wasm.gz. Needs git, gzip and a Rust toolchain with the wasm32-unknown-unknown target.
# With Rust 1.99.1 on macOS arm64 the module's sha256 is b44be2fd3157625f3c11df67327c608c6cb7235bb51d89bc10776ce2cea58c4d.
set -euo pipefail
commit=c2e03f26442ab2e4b9e14c3919a85eede2f86d84
out=$(cd "$(dirname "$0")/../.." && pwd)/apps/cli/internal/surface/dictation/tinyasr.wasm.gz
tmp=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$tmp"' EXIT
git init -q "$tmp/src"
cd "$tmp/src"
# Only the code: the repository also holds over 1 GB of models.
git remote add origin https://github.com/dkaraush/tinyasr
git config remote.origin.promisor true
git config remote.origin.partialclonefilter blob:none
git sparse-checkout set --no-cone '/src/' '/include/' '/Cargo.toml' '/README.md'
git fetch -q --depth 1 --filter=blob:none origin "$commit"
git checkout -q FETCH_HEAD
# The paths of this machine stay out of the module, so the same toolchain gives the same bytes anywhere.
export RUSTFLAGS="-C target-feature=+simd128 -C strip=symbols --remap-path-prefix=$PWD=/tinyasr --remap-path-prefix=${CARGO_HOME:-$HOME/.cargo}=/cargo --remap-path-prefix=$(rustc --print sysroot)=/rust"
CARGO_TARGET_DIR=$tmp/target cargo rustc -q --release --lib --features c-api --target wasm32-unknown-unknown --crate-type cdylib
wasm=$tmp/target/wasm32-unknown-unknown/release/tinyasr.wasm
gzip -9nc "$wasm" >"$out"
if command -v sha256sum >/dev/null; then sha256sum "$wasm"; else shasum -a 256 "$wasm"; fi | cut -d' ' -f1
