//! For finding out what a running movie is doing: what is on its stage, and
//! the values of its variables. Nothing here changes the movie.

use ruffle_core::Player;
use ruffle_core::avm1::{Activation as Activation1, ActivationIdentifier, Value as Value1};
use ruffle_core::avm2::object::TObject;
use ruffle_core::avm2::property::Property as Property2;
use ruffle_core::avm2::{Activation as Activation2, Multiname as Multiname2, Value as Value2};
use ruffle_core::context::UpdateContext;
use ruffle_core::display_object::{BoundsMode, DisplayObject, TDisplayObject, TDisplayObjectContainer, TInteractiveObject};
use ruffle_core::string::AvmString;
use std::fmt::Write;

fn clean(s: &str) -> String {
    s.replace(['\t', '\n', '\r'], " ")
}

/// Everything on the stage, a line each, from back to front: how deep it is
/// nested, kind, name, class or character number, left, top, right and
/// bottom (in the movie's pixels; of a button with nothing drawn, those of the
/// place to click), frame, visible and opaque (0 to 1; a button
/// that works has more than 0), and text, with tabs between.
pub fn stage(p: &mut Player) -> String {
    p.mutate_with_update_context(|c| {
        let mut out = String::new();
        let to_movie = c.stage.inverse_view_matrix();
        if let Some(root) = c.stage.root_clip() {
            object(c, root, 0, true, 1.0, to_movie, &mut out);
        }
        out
    })
}

fn object<'gc>(
    c: &mut UpdateContext<'gc>,
    o: DisplayObject<'gc>,
    deep: usize,
    seen: bool,
    alpha: f64,
    to_movie: ruffle_render::matrix::Matrix,
    out: &mut String,
) {
    let seen = seen && o.visible();
    let alpha = alpha * o.alpha();
    let button = o.as_avm1_button().is_some() || o.as_avm2_button().is_some();
    let mut b = o.world_bounds(BoundsMode::Engine);
    if button && (!b.is_valid() || b.width() == swf::Twips::ZERO || b.height() == swf::Twips::ZERO) {
        // it only has a place to click, with nothing drawn
        if let Some(i) = o.as_interactive() {
            b = i.highlight_bounds();
        }
    }
    let b = to_movie * b;
    let kind = format!("{o:?}");
    let kind = kind.split(|c: char| !c.is_alphanumeric()).next().unwrap_or("");
    let name = o.name().map(|n| n.to_string()).unwrap_or_default();
    let class = match o.object2() {
        Some(s) => {
            let mut a = Activation2::from_nothing(c);
            Value2::from(s).instance_class(&mut a).name().local_name().to_string()
        }
        None => o.id().to_string(),
    };
    let frame = o.as_movie_clip().map_or(0, |m| m.current_frame());
    let text = o.as_edit_text().map(|t| t.text().to_string()).unwrap_or_default();
    let edge = |t: swf::Twips| t.to_pixels();
    let b = if b.is_valid() { [edge(b.x_min), edge(b.y_min), edge(b.x_max), edge(b.y_max)] } else { [0.0; 4] };
    let _ = writeln!(
        out,
        "{deep}\t{kind}\t{}\t{}\t{:.2}\t{:.2}\t{:.2}\t{:.2}\t{frame}\t{:.3}\t{}",
        clean(&name),
        clean(&class),
        b[0],
        b[1],
        b[2],
        b[3],
        // a button works however clear it is, so it is never quite 0
        match (seen, button) {
            (false, _) => 0.0,
            (_, true) => alpha.max(0.001),
            _ => alpha,
        },
        clean(&text)
    );
    if let Some(k) = o.as_container() {
        let list: Vec<_> = k.iter_render_list().collect();
        for o in list {
            object(c, o, deep + 1, seen, alpha, to_movie, out);
        }
    }
}

/// The values of variables, a line for each line of `paths`, as
/// "_root.hero.health" (always from _root). What isn't there reads
/// "undefined". A path that ends in ".*" lists what the thing before it
/// holds, as name=value with the character 31 between.
///
/// In an ActionScript 3 movie a path finds names whatever their namespace,
/// so private ones too. A step may also be the name of something on the
/// stage, "#2" for the third thing in a clip, a place in an array, or, as the
/// first step, the name of a class, for what the class itself holds.
pub fn values(p: &mut Player, paths: &str) -> String {
    p.mutate_with_update_context(|c| {
        let mut out = String::new();
        for path in paths.lines() {
            let v = match c.stage.root_clip() {
                None => None,
                Some(root) if root.object2().is_some() => value2(c, root, path),
                Some(root) => value1(c, root, path),
            };
            out.push_str(&clean(v.as_deref().unwrap_or("undefined")));
            out.push('\n');
        }
        out
    })
}

const BETWEEN: char = '\x1f';

fn list(out: &mut String, name: &str, value: &str) {
    if !out.is_empty() {
        out.push(BETWEEN);
    }
    let _ = write!(out, "{name}={}", value.replace(BETWEEN, " "));
}

fn value1<'gc>(c: &mut UpdateContext<'gc>, root: DisplayObject<'gc>, path: &str) -> Option<String> {
    let (path, all) = match path.strip_suffix(".*") {
        Some(p) => (p, true),
        None => (path, false),
    };
    let path = AvmString::new_utf8(c.gc(), path);
    let mut a = Activation1::from_nothing(c, ActivationIdentifier::root("[Hopper]"), root);
    let v: Value1 = a.get_variable(path).ok()?.into();
    if !all {
        return Some(v.coerce_to_string(&mut a).ok()?.to_string());
    }
    let o = v.as_object_resolving_clip(&mut a)?;
    let mut out = String::new();
    for k in o.get_keys(&mut a, false) {
        let v = o.get(k, &mut a).ok().and_then(|v| v.coerce_to_string(&mut a).ok());
        list(&mut out, &k.to_string(), &v.map(|v| v.to_string()).unwrap_or_default());
    }
    Some(out)
}

fn value2<'gc>(c: &mut UpdateContext<'gc>, root: DisplayObject<'gc>, path: &str) -> Option<String> {
    let mut v = Value2::from(root.object2()?);
    let mut path = path.split('.').peekable();
    if path.next_if_eq(&"_root").is_none() {
        let name = *path.peek()?;
        if let Some(k) = class2(c, name) {
            v = k;
            path.next();
        }
    }
    let mut a = Activation2::from_nothing(c);
    for name in path {
        if name == "*" {
            return Some(list2(&mut a, v));
        }
        v = step2(&mut a, v, name)?;
    }
    text2(&mut a, v)
}

fn text2<'gc>(a: &mut Activation2<'_, 'gc>, v: Value2<'gc>) -> Option<String> {
    Some(v.coerce_to_string(a).ok()?.to_string())
}

/// A class of any of the running movies.
fn class2<'gc>(c: &mut UpdateContext<'gc>, name: &str) -> Option<Value2<'gc>> {
    let movies: Vec<_> = c.library.known_movies().collect();
    for m in movies {
        let Some(d) = c.library.library_for_movie(m).and_then(|l| l.try_avm2_domain()) else { continue };
        for (n, _, class) in d.classes().iter() {
            if n.to_string() == name
                && let Some(o) = class.class_objects().last()
            {
                return Some((*o).into());
            }
        }
    }
    None
}

fn step2<'gc>(a: &mut Activation2<'_, 'gc>, v: Value2<'gc>, name: &str) -> Option<Value2<'gc>> {
    if matches!(v, Value2::Undefined | Value2::Null) {
        return None;
    }
    let shown = v.as_object().and_then(|o| o.as_display_object()).and_then(|o| o.as_container());
    if let Some(n) = name.strip_prefix('#') {
        return Some(shown?.child_by_index(n.parse().ok()?)?.object2()?.into());
    }
    let own = v.vtable(a).resolved_traits().iter().find(|(n, ..)| n.to_string() == name).map(|(n, ns, _)| (n, ns));
    if let Some((n, ns)) = own {
        return v.get_property(&Multiname2::new(ns, n), a).ok();
    }
    let n = AvmString::new_utf8(a.gc(), name);
    if let Some(o) = shown.and_then(|s| s.child_by_name(&n, true)).and_then(|o| o.object2()) {
        return Some(o.into());
    }
    v.get_public_property(n, a).ok()
}

/// What an object holds: its variables, then what was added to it. What it
/// works out when asked (its getters) is left out, as asking could change it.
fn list2<'gc>(a: &mut Activation2<'_, 'gc>, v: Value2<'gc>) -> String {
    let mut out = String::new();
    let Some(o) = v.as_object() else { return out };
    let mut own: Vec<_> = (o.vtable().resolved_traits().iter())
        .filter_map(|(n, _, p)| match p {
            Property2::Slot { slot_id } | Property2::ConstSlot { slot_id } => Some((n.to_string(), *slot_id)),
            _ => None,
        })
        .collect();
    own.sort();
    for (n, slot) in own {
        let v = o.get_slot(slot);
        let v = text2(a, v).unwrap_or_default();
        list(&mut out, &n, &v);
    }
    let mut at = 0;
    while let Ok(next) = o.get_next_enumerant(at, a) {
        if next == 0 {
            break;
        }
        at = next;
        let name = o.get_enumerant_name(at, a).ok().and_then(|n| text2(a, n)).unwrap_or_default();
        let v = o.get_enumerant_value(at, a).ok().and_then(|v| text2(a, v)).unwrap_or_default();
        list(&mut out, &name, &v);
    }
    out
}
