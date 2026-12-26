#!/bin/sh
# Builds Hopper's Flash player and puts it, packed, where the Go side embeds
# it. Needs git and Rust with the wasm32-wasip1 target (rustup target add
# wasm32-wasip1).
#
# look.rs reads parts of a running movie that Ruffle keeps to itself, so
# Ruffle's source is taken as it is at the version named in Cargo.toml, and
# only these places are changed in it (the changes are made each time, so they
# may be edited here):
# - four private modules are made public;
# - movies up to Flash 8 can't take away a clip above depth 1048575, as the
#   players of their day couldn't. Toon Shift relies on it: its briefing "takes
#   itself away" up there and then goes on with its script;
# - a clip with a filter may be as big as the movie's size allows, however big
#   it is drawn. Flash leaves the filters out above 2880 pixels, so on a 4K
#   screen the caves of Ben 10: Cavern Run turned from green to purple;
# - when it is drawn at more than one and a half times its size, a big clip
#   that a movie wants kept as a picture only for speed (cacheAsBitmap, no
#   filter) is drawn anew instead. Hero: 108 keeps all its scenery so, and at 4K
#   ran out of memory;
# - '@name' in a list of XML nodes looks for an attribute, as it does in Flash
#   and as Ruffle does for a single node. The monsters of Regular Show: Battle
#   of the Behemoths hardly fought without it;
# - an MP3 of only a few frames, whose length can't be guessed from its first
#   ones, is counted through. It had a length of 0, and Finn & Bones stopped for
#   good at its shortest sound;
# - a method taken as a value (a listener, as a rule) is kept with its object,
#   not with the class. Kept with the class, no object whose method ever was a
#   listener could be freed: Finn & Bones took twice as long for a frame after
#   five minutes, with 400 clips running that had long left the stage;
# - the player's version can be told in a way of ours, see SHOWN in lib.rs.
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
	mv "$src.new" "$src"
fi
git -C "$src" checkout -q -- .
sed -i -E 's/^mod (display_object|avm1|avm2|library|system_properties);/pub mod \1;/' "$src/core/src/lib.rs"
sed -i 's/depth < AVM_MAX_REMOVE_DEPTH \&\&/depth < (if activation.swf_version() <= 8 { AVM_DEPTH_BIAS + 1_048_576 } else { AVM_MAX_REMOVE_DEPTH }) \&\&/' "$src/core/src/avm1/globals.rs"
sed -i -E 's/^(    pub fn get_version_string\(&self, player_version: u8\) -> String \{)$/\1\n        if let Some(v) = SHOWN.get() { return format!("{} {v}", self.manufacturer.get_platform_name()); }/' "$src/core/src/system_properties.rs"
cat >> "$src/core/src/system_properties.rs" <<'EOF'
thread_local! { pub static SHOWN: std::cell::Cell<Option<&'static str>> = const { std::cell::Cell::new(None) }; }
EOF
sed -i -e '/^    fn update($/,/^    ) {$/s/swf_version: u8,/swf_version: u8,\n        zoom: f32,/' \
	-e '/^        let acceptable_size = /,/^        };$/{s/actual_width/wide/g;s/actual_height/high/g}' \
	-e 's/^        let acceptable_size = /        let (wide, high) = ((actual_width as f32 \/ zoom) as u32, (actual_height as f32 \/ zoom) as u32);\n&/' \
	-e '/^                    cache.update($/,/^                    );$/s/swf_version,/swf_version,\n                        stage_matrix.a.max(stage_matrix.d).max(1.0),/' \
	-e 's/^            if width <= u16::MAX as f64 \&\& height <= u16::MAX as f64 {$/            let zoom = context.stage.view_matrix().a;\n            if width <= u16::MAX as f64 \&\& height <= u16::MAX as f64 \&\& !(filters.is_empty() \&\& zoom > 1.5 \&\& width * height > 1_000_000.0) {/' \
	"$src/core/src/display_object.rs"
if [ "$(grep -c -e 'zoom > 1.5' -e 'zoom: f32,' -e 'wide < 2880' -e 'stage_matrix.a.max' "$src/core/src/display_object.rs")" != 4 ]; then echo "display_object.rs was not changed" >&2; exit 1; fi
sed -i -e '/^    fn has_own_property_string($/{
i\    fn has_property_via_in(self, activation: \&mut Activation<'"'_, 'gc"'>, name: \&Multiname<'"'gc"'>) -> Result<bool, Error<'"'gc"'>> {
i\        Ok(self.has_property(\&handle_input_multiname(name.clone(), activation)))
i\    }
}' "$src/core/src/avm2/object/xml_list_object.rs"
sed -i 's/^    let num_sample_frames = track.codec_params.n_frames.unwrap_or_default() as u32;$/    let num_sample_frames = match track.codec_params.n_frames { Some(n) => n as u32, None => Mp3Decoder::new(Cursor::new(data.clone()))?.count() as u32 };/' "$src/core/src/backend/audio/decoders/mp3.rs"
sed -i -e "/^    vtable: Lock<VTable<'gc>>,/a\\\\n    /// Its methods that were taken as values.\\n    bound: RefLock<fnv::FnvHashMap<usize, FunctionObject<'gc>>>," \
	-e 's/^            vtable: Lock::new(vtable),/&\n            bound: RefLock::new(Default::default()),/' \
	-e 's/^use crate::avm2::object::{ClassObject, Object, TObject};/use crate::avm2::object::{ClassObject, FunctionObject, Object, TObject};/' "$src/core/src/avm2/object/script_object.rs"
cat >> "$src/core/src/avm2/object/script_object.rs" <<'EOF'

impl<'gc> ScriptObjectWrapper<'gc> {
    /// The object's methods that were taken as values, by the method's place.
    pub fn bound(&self, mc: &Mutation<'gc>) -> RefMut<'_, fnv::FnvHashMap<usize, FunctionObject<'gc>>> {
        unlock!(Gc::write(mc, self.0), ScriptObjectData, bound).borrow_mut()
    }
}
EOF
sed -i '/^    pub fn bound_methods(/i\    pub fn place(self) -> usize { Gc::as_ptr(self.0) as usize }\n' "$src/core/src/avm2/method.rs"
sed -i -e '/^        let mut bound_methods = full_method.method.bound_methods/{
i\        if let Value::Object(o) = receiver {
i\            let place = full_method.method.place();
i\            let known = crate::avm2::object::TObject::base(\&o).bound(context.gc()).get(\&place).copied();
i\            return known.unwrap_or_else(|| {
i\                let f = FunctionObject::from_method(context, full_method.method, full_method.scope(), Some(receiver), full_method.super_class_obj);
i\                crate::avm2::object::TObject::base(\&o).bound(context.gc()).insert(place, f);
i\                f
i\            });
i\        }
}' "$src/core/src/avm2/vtable.rs"
for f in avm2/vtable avm2/method avm2/object/script_object backend/audio/decoders/mp3 avm1/globals avm2/object/xml_list_object system_properties lib; do
	if git -C "$src" diff --quiet -- core/src/$f.rs; then echo "$f.rs was not changed" >&2; exit 1; fi
done
use() { echo "patch.\"$url\".$1.path=\"$src/$2\""; }
cargo build --release --target wasm32-wasip1 \
	--config "$(use ruffle_core core)" --config "$(use ruffle_render render)" \
	--config "$(use ruffle_video_software video/software)" --config "$(use swf swf)"
gzip -9 -n -c target/wasm32-wasip1/release/hopper_flash.wasm > ../flash.wasm.gz
ls -l ../flash.wasm.gz
