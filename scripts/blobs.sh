#!/bin/sh
# scripts/blobs.sh — the blob drawer carries, built again from source.
#
#   internal/svg/resvg.wasm       blobs/resvg, a C-ABI shim over resvg at the
#                                 version its Cargo.lock pins, built for
#                                 wasm32-unknown-unknown
#
# internal/svg/SOURCE is one line: the blob, its sha256, the source commit
# it came from and the compiler that built it. scripts/check.sh holds the
# blob to its line, so a blob changed without this script is a failed
# check.
#
# Needs: cargo with rustc's wasm32-unknown-unknown std. On Arch that is
# the packages rust and rust-wasm.
#
#   RUSTFLAGS          as cargo reads it; a --sysroot where the wasm32 std
#                      is not in the toolchain's own
#   DRAWER_BLOBS_WORK  where the blob is built (a fresh
#                      temporary directory, removed after)
set -e
cd "$(dirname "$0")/.."

if [ -n "$DRAWER_BLOBS_WORK" ]; then
	work=$DRAWER_BLOBS_WORK
	mkdir -p "$work"
else
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
fi
sha256() {
	if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1
	else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

# resvg. The commit is the one crates.io's package says it was cut from,
# in the .cargo_vcs_info.json cargo unpacked with it.
CARGO_TARGET_DIR=$work/target cargo build -q --release --locked \
	--target wasm32-unknown-unknown --manifest-path blobs/resvg/Cargo.toml
cp "$work/target/wasm32-unknown-unknown/release/drawer_resvg.wasm" internal/svg/resvg.wasm
chmod 644 internal/svg/resvg.wasm
v=$(sed -n 's/^resvg = { version = "=\([^"]*\)".*/\1/p' blobs/resvg/Cargo.toml)
info=$(ls "${CARGO_HOME:-$HOME/.cargo}"/registry/src/*/"resvg-$v"/.cargo_vcs_info.json 2>/dev/null | head -1)
commit=$(sed -n 's/.*"sha1": *"\([0-9a-f]*\)".*/\1/p' "$info" 2>/dev/null)
printf 'resvg.wasm sha256:%s resvg %s, commit %s (https://github.com/linebender/resvg), with blobs/resvg, %s, wasm32-unknown-unknown\n' \
	"$(sha256 internal/svg/resvg.wasm)" "$v" "${commit:-unknown}" "$(rustc --version)" >internal/svg/SOURCE
echo "built internal/svg/resvg.wasm $(du -h internal/svg/resvg.wasm | cut -f1)"
