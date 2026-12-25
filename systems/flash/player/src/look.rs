//! For finding out what a running movie is doing: what is on its stage, and
//! the values of its variables. Nothing here changes the movie.

use ruffle_core::Player;
use ruffle_core::avm1::{Activation as Activation1, ActivationIdentifier, Value as Value1};
use ruffle_core::avm2::{Activation as Activation2, Value as Value2};
use ruffle_core::context::UpdateContext;
use ruffle_core::display_object::{BoundsMode, DisplayObject, TDisplayObject, TDisplayObjectContainer};
use ruffle_core::string::AvmString;
use std::fmt::Write;

fn clean(s: &str) -> String {
    s.replace(['\t', '\n', '\r'], " ")
}

/// Everything on the stage, a line each, from back to front: how deep it is
/// nested, kind, name, class or character number, left, top, right and
/// bottom (in the movie's pixels), frame, visible and opaque (0 to 1), and
/// text, with tabs between.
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
    let b = to_movie * o.world_bounds(BoundsMode::Engine);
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
        if seen { alpha } else { 0.0 },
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
/// "_root.hero.health" (always from _root). What isn't there reads "undefined".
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

fn value1<'gc>(c: &mut UpdateContext<'gc>, root: DisplayObject<'gc>, path: &str) -> Option<String> {
    let path = AvmString::new_utf8(c.gc(), path);
    let mut a = Activation1::from_nothing(c, ActivationIdentifier::root("[Hopper]"), root);
    let v: Value1 = a.get_variable(path).ok()?.into();
    Some(v.coerce_to_string(&mut a).ok()?.to_string())
}

fn value2<'gc>(c: &mut UpdateContext<'gc>, root: DisplayObject<'gc>, path: &str) -> Option<String> {
    let mut v = Value2::from(root.object2()?);
    let mut a = Activation2::from_nothing(c);
    for name in path.split('.') {
        if name == "_root" {
            continue;
        }
        if matches!(v, Value2::Undefined | Value2::Null) {
            return None;
        }
        let name = AvmString::new_utf8(a.gc(), name);
        v = v.get_public_property(name, &mut a).ok()?;
    }
    Some(v.coerce_to_string(&mut a).ok()?.to_string())
}
