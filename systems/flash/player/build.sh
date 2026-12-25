#!/bin/sh
# Builds Hopper's Flash player and puts it, packed, where the Go side embeds
# it. Needs git and Rust with the wasm32-wasip1 target (rustup target add
# wasm32-wasip1).
#
# look.rs reads parts of a running movie that Ruffle keeps to itself, so
# Ruffle's source is taken as it is at the version named in Cargo.toml, and
# only its module list is changed: four private modules are made public.
set -e
cd "$(dirname "$0")"
url=https://github.com/ruffle-rs/ruffle
rev=$(sed -n 's/^ruffle_core .* rev = "\([0-9a-f]*\)".*/\1/p' Cargo.toml)
src=target/ruffle-$rev
if [ ! -d "$src" ]; then
	rm -rf "$src.new"
	git init -q "$src.new"
	git -C "$src.new" fetch -q --depth 1 "$url" "$rev"
	git -C "$src.new" checkout -q FETCH_HEAD
	sed -i -E 's/^mod (display_object|avm1|avm2|library);/pub mod \1;/' "$src.new/core/src/lib.rs"
	mv "$src.new" "$src"
fi
use() { echo "patch.\"$url\".$1.path=\"$src/$2\""; }
cargo build --release --target wasm32-wasip1 \
	--config "$(use ruffle_core core)" --config "$(use ruffle_render render)" \
	--config "$(use ruffle_video_software video/software)" --config "$(use swf swf)"
gzip -9 -n -c target/wasm32-wasip1/release/hopper_flash.wasm > ../flash.wasm.gz
ls -l ../flash.wasm.gz
