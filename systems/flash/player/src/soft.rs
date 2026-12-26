//! Ruffle's drawing interface, done by the processor alone.

use crate::cover::{Coverer, Runs};
use crate::filters::{self, Pic};
use crate::raster::*;
use ruffle_render::backend::{
    BitmapCacheEntry, Context3D, Context3DProfile, PixelBenderOutput, PixelBenderTarget, RenderBackend, ShapeHandle, ShapeHandleImpl,
    ViewportDimensions,
};
use ruffle_render::bitmap::{Bitmap, BitmapHandle, BitmapHandleImpl, BitmapSource, PixelRegion, PixelSnapping, RgbaBufRead, SyncHandle};
use ruffle_render::commands::{CommandHandler, CommandList, RenderBlendMode};
use ruffle_render::error::Error;
use ruffle_render::filters::Filter;
use ruffle_render::matrix::Matrix;
use ruffle_render::pixel_bender::{PixelBenderShader, PixelBenderShaderHandle, PixelBenderShaderImpl};
use ruffle_render::pixel_bender_support::{ImageInputTexture, PixelBenderShaderArgument};
use ruffle_render::quality::StageQuality;
use ruffle_render::shape_utils::{DistilledShape, DrawCommand, DrawPath, FillRule, LineScaleMode, LineScales};
use ruffle_render::transform::Transform;
use std::any::Any;
use std::borrow::Cow;
use std::cell::RefCell;
use std::fmt;
use std::num::NonZeroU32;
use std::rc::Rc;
use std::sync::Arc;
use swf::{BlendMode, Color, FillStyle, LineCapStyle, LineJoinStyle, Twips};
use tiny_skia::{LineCap, LineJoin, Path, PathBuilder, Stroke};

/// A picture kept for drawing.
pub struct Tex {
    pub w: u32,
    pub h: u32,
    pub px: RefCell<Vec<u32>>,
}

impl fmt::Debug for Tex {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "Tex {}x{}", self.w, self.h)
    }
}

impl BitmapHandleImpl for Tex {}

fn tex(h: &BitmapHandle) -> &Tex {
    <dyn Any>::downcast_ref(&*h.0).expect("a bitmap of this renderer")
}

fn pixels(b: &[u8]) -> Vec<u32> {
    b.chunks_exact(4).map(|p| u32::from_le_bytes([p[0], p[1], p[2], p[3]])).collect()
}

fn bytes(px: &[u32]) -> &[u8] {
    // SAFETY: any four bytes are a u32, and bytes need no alignment; the
    // machine this is built for is little-endian, as the pixels are.
    unsafe { std::slice::from_raw_parts(px.as_ptr().cast(), px.len() * 4) }
}

#[derive(Debug)]
struct Shader(PixelBenderShader);

impl PixelBenderShaderImpl for Shader {
    fn parsed_shader(&self) -> &PixelBenderShader {
        &self.0
    }
}

#[derive(Debug)]
struct Done {
    handle: BitmapHandle,
    region: PixelRegion,
}

impl SyncHandle for Done {}

#[derive(Debug)]
enum Style {
    Color(Color),
    Gradient(Box<Gradient>),
    Bitmap { handle: BitmapHandle, matrix: Affine, smooth: bool, repeat: bool },
}

#[derive(Debug)]
enum Piece {
    Fill { path: Path, rule: tiny_skia::FillRule, style: Style },
    Line { path: Path, style: Style, width: f32, scale: LineScaleMode, cap: LineCap, join: LineJoin, miter: f32 },
}

#[derive(Debug)]
struct Shape(Vec<Piece>);

impl ShapeHandleImpl for Shape {}

fn build_path(cmds: &[DrawCommand], close: bool) -> Option<Path> {
    let mut b = PathBuilder::with_capacity(cmds.len() + 1, cmds.len() * 2 + 1);
    let p = |p: &swf::Point<Twips>| (p.x.get() as f32 / 20.0, p.y.get() as f32 / 20.0);
    for c in cmds {
        match c {
            DrawCommand::MoveTo(q) => {
                let (x, y) = p(q);
                b.move_to(x, y);
            }
            DrawCommand::LineTo(q) => {
                let (x, y) = p(q);
                b.line_to(x, y);
            }
            DrawCommand::QuadraticCurveTo { control, anchor } => {
                let ((a, c), (x, y)) = (p(control), p(anchor));
                b.quad_to(a, c, x, y);
            }
            DrawCommand::CubicCurveTo { control_a, control_b, anchor } => {
                let ((a, c), (d, e), (x, y)) = (p(control_a), p(control_b), p(anchor));
                b.cubic_to(a, c, d, e, x, y);
            }
        }
    }
    // only a line that comes back to where it began is closed
    let start = cmds.iter().rev().find_map(|c| if let DrawCommand::MoveTo(q) = c { Some(*q) } else { None });
    if close && start == cmds.last().map(DrawCommand::end_point) {
        b.close();
    }
    b.finish()
}

enum Building {
    Nothing,
    Rect(Rect),
    Cover(Vec<u8>, Rect),
}

#[derive(Clone, Copy, PartialEq)]
enum State {
    Content,
    /// drawing goes into this mask
    Mask(usize),
    Ignore,
}

struct MaskEntry {
    made: Building,
    clip: Option<Rc<Clip>>,
    state: State,
}

/// What draws a list of commands onto a layer.
struct Painter<'a> {
    layers: Vec<Layer>,
    spare_layers: &'a mut Vec<Layer>,
    coverer: &'a mut Coverer,
    runs: &'a mut Runs,
    row: Vec<u32>,
    clip: Option<Rc<Clip>>,
    masks: Vec<MaskEntry>,
    state: State,
    smooth: bool,
    /// whether a layer is there for the blend modes that cut into one
    in_layer: bool,
}

enum Paint<'a> {
    Solid(u32),
    Gradient { g: &'a Gradient, inv: Affine, colors: Box<[u32; 256]> },
    Image { s: Sampler<'a>, tint: Tint },
}

impl Painter<'_> {
    fn within(&self) -> Rect {
        let b = self.layers.last().expect("a layer").bounds();
        match &self.clip {
            Some(c) => b.and(&c.rect),
            None => b,
        }
    }

    /// Draws where `self.runs` says.
    fn draw(&mut self, paint: &Paint) {
        if self.runs.is_empty() {
            return;
        }
        match self.state {
            State::Ignore => return,
            State::Mask(i) => return self.draw_mask(i),
            State::Content => {}
        }
        let layer = self.layers.last_mut().expect("a layer");
        layer.dirty = layer.dirty.or(&self.runs.rect);
        let clip = self.clip.as_ref().and_then(|k| k.cov.as_ref());
        for (y, runs) in self.runs.rows() {
            let o = (y * layer.w) as usize;
            let at = |x: i32| o + x as usize;
            if let Paint::Solid(color) = paint {
                for r in runs {
                    let span = at(r.x0)..at(r.x1);
                    put_solid(&mut layer.px[span.clone()], *color, r.cov, clip.map(|k| &k[span]));
                }
                continue;
            }
            // runs that touch get their colours in one go
            for runs in runs.chunk_by(|a, b| a.x1 == b.x0) {
                let (x0, x1) = (runs[0].x0, runs[runs.len() - 1].x1);
                let n = (x1 - x0) as usize;
                if self.row.len() < n {
                    self.row.resize(n, 0);
                }
                let row = &mut self.row[..n];
                match paint {
                    Paint::Solid(_) => {}
                    Paint::Gradient { g, inv, colors } => g.row(inv, colors, x0, y, row),
                    Paint::Image { s, tint } => {
                        s.row(x0, y, row);
                        tint.row(row);
                    }
                }
                for r in runs {
                    let span = at(r.x0)..at(r.x1);
                    let src = &row[(r.x0 - x0) as usize..(r.x1 - x0) as usize];
                    put_row(&mut layer.px[span.clone()], src, r.cov, clip.map(|k| &k[span]));
                }
            }
        }
    }

    fn draw_mask(&mut self, i: usize) {
        let (w, h) = {
            let l = self.layers.last().expect("a layer");
            (l.w, l.h)
        };
        let clip = self.clip.as_ref().and_then(|c| c.cov.as_deref());
        let entry = &mut self.masks[i];
        let (mut data, all) = match std::mem::replace(&mut entry.made, Building::Nothing) {
            Building::Cover(d, r) => (d, r),
            old => {
                let mut d = vec![0u8; (w * h) as usize];
                let mut all = Rect::EMPTY;
                if let Building::Rect(r) = old {
                    for y in r.y0..r.y1 {
                        d[(y * w + r.x0) as usize..(y * w + r.x1) as usize].fill(255);
                    }
                    all = r;
                }
                (d, all)
            }
        };
        for (y, runs) in self.runs.rows() {
            for r in runs {
                let span = (y * w + r.x0) as usize..(y * w + r.x1) as usize;
                // shapes side by side in a mask must leave no seam
                match clip {
                    None => data[span].iter_mut().for_each(|d| *d = d.saturating_add(r.cov)),
                    Some(k) => {
                        for (d, k) in data[span.clone()].iter_mut().zip(&k[span]) {
                            *d = d.saturating_add(un8(u32::from(r.cov), u32::from(*k)) as u8);
                        }
                    }
                }
            }
        }
        entry.made = Building::Cover(data, all.or(&self.runs.rect));
    }

    /// Draws a rectangle of whole pixels.
    fn draw_rect_of(&mut self, rect: Rect, paint: &Paint) {
        let rect = rect.and(&self.within());
        if rect.is_empty() {
            return;
        }
        // most masks are one upright rectangle, which needs no picture
        if let State::Mask(i) = self.state
            && matches!(self.masks[i].made, Building::Nothing)
            && self.clip.as_ref().is_none_or(|c| c.cov.is_none())
        {
            self.masks[i].made = Building::Rect(rect);
            return;
        }
        self.coverer.all(rect, self.runs);
        self.draw(paint);
    }

    /// Works out `self.runs`: false if the path covers nothing.
    fn cover(&mut self, path: &Path, rule: tiny_skia::FillRule, t: tiny_skia::Transform) -> bool {
        let within = self.within();
        self.coverer.fill(path, rule, t, within, self.smooth, self.runs);
        !self.runs.is_empty()
    }

    fn draw_style(&mut self, style: &Style, at: &Affine, transform: &Transform) {
        let tint = Tint::new(&transform.color_transform);
        match style {
            Style::Color(color) => self.draw(&Paint::Solid(tint.apply(premul(*color)))),
            Style::Gradient(g) => {
                if let Some(inv) = at.mul(&g.matrix).inverse() {
                    let mut colors = Box::new([0u32; 256]);
                    for (o, [r, g, b, a]) in colors.iter_mut().zip(&g.table) {
                        *o = tint.apply(premul(Color { r: *r, g: *g, b: *b, a: *a }));
                    }
                    self.draw(&Paint::Gradient { g, inv, colors });
                }
            }
            Style::Bitmap { handle, matrix, smooth, repeat } => {
                let t = tex(handle);
                if let Some(inv) = at.mul(matrix).inverse()
                    && t.w > 0
                    && t.h > 0
                {
                    let px = t.px.borrow();
                    let s = Sampler {
                        px: &px,
                        stride: t.w as i32,
                        src: Rect::new(0, 0, t.w as i32, t.h as i32),
                        inv,
                        smooth: *smooth,
                        repeat: *repeat,
                    };
                    self.draw(&Paint::Image { s, tint });
                }
            }
        }
    }

    fn new_layer(&mut self) {
        let (w, h) = {
            let l = self.layers.last().expect("a layer");
            (l.w, l.h)
        };
        let l = match self.spare_layers.iter().position(|l| l.w == w && l.h == h) {
            Some(i) => self.spare_layers.swap_remove(i),
            None => Layer::new(w, h),
        };
        self.layers.push(l);
    }

    fn free_layer(&mut self, mut l: Layer) {
        l.wipe();
        if self.spare_layers.len() < 6 {
            self.spare_layers.push(l);
        }
    }

    /// Runs commands on a clear layer of their own.
    fn apart(&mut self, commands: CommandList) -> Layer {
        self.new_layer();
        let clip = self.clip.take();
        let state = std::mem::replace(&mut self.state, State::Content);
        commands.execute(self);
        self.state = state;
        self.clip = clip;
        self.layers.pop().expect("the layer just made")
    }

    fn lines(&mut self, points: &[(f32, f32)], color: Color, matrix: Matrix) {
        let mut at = Affine::from_matrix(&matrix);
        at.tx += 0.5;
        at.ty += 0.5;
        let mut b = PathBuilder::new();
        for (i, p) in points.iter().enumerate() {
            let (x, y) = at.at(p.0, p.1);
            if i == 0 { b.move_to(x, y) } else { b.line_to(x, y) }
        }
        let stroke = Stroke { width: 1.0, ..Default::default() };
        if let Some(p) = b.finish().and_then(|p| p.stroke(&stroke, 1.0))
            && self.cover(&p, tiny_skia::FillRule::Winding, Default::default())
        {
            self.draw(&Paint::Solid(premul(color)));
        }
    }
}

/// The corners of a rectangle's image as whole pixels, if it stays upright.
fn upright(at: &Affine, w: f32, h: f32) -> Option<Rect> {
    let small = |v: f32| v.abs() < 1e-4;
    if !((small(at.b) && small(at.c)) || (small(at.a) && small(at.d))) {
        return None;
    }
    let ((x0, y0), (x1, y1)) = (at.at(0.0, 0.0), at.at(w, h));
    // a pixel belongs to it if its middle does
    let edge = |v: f32| (v - 0.5).ceil().clamp(-1e6, 1e6) as i32;
    Some(Rect::new(edge(x0.min(x1)), edge(y0.min(y1)), edge(x0.max(x1)), edge(y0.max(y1))))
}

fn quad(at: &Affine, w: f32, h: f32) -> Option<Path> {
    let mut b = PathBuilder::new();
    let p = [at.at(0.0, 0.0), at.at(w, 0.0), at.at(w, h), at.at(0.0, h)];
    b.move_to(p[0].0, p[0].1);
    for q in &p[1..] {
        b.line_to(q.0, q.1);
    }
    b.close();
    b.finish()
}

impl CommandHandler for Painter<'_> {
    fn render_bitmap(&mut self, bitmap: BitmapHandle, transform: Transform, smoothing: bool, snap: PixelSnapping, region: PixelRegion) {
        let t = tex(&bitmap);
        let src = Rect::new(region.x_min as i32, region.y_min as i32, region.x_max.min(t.w) as i32, region.y_max.min(t.h) as i32);
        if src.is_empty() || self.state == State::Ignore {
            return;
        }
        let mut matrix = transform.matrix;
        snap.apply(&mut matrix);
        let mut at = Affine::from_matrix(&matrix);
        if let Some((x, y)) = at.whole_move() {
            at = Affine { a: 1.0, b: 0.0, c: 0.0, d: 1.0, tx: x as f32, ty: y as f32 };
        }
        let (w, h) = (src.w() as f32, src.h() as f32);
        let Some(inv) = at.inverse() else { return };
        let px = t.px.borrow();
        let s = Sampler { px: &px, stride: t.w as i32, src, inv, smooth: smoothing, repeat: false };
        let paint = Paint::Image { s, tint: Tint::new(&transform.color_transform) };
        if let Some(r) = upright(&at, w, h) {
            self.draw_rect_of(r, &paint);
        } else if let Some(p) = quad(&at, w, h)
            && self.cover(&p, tiny_skia::FillRule::Winding, Default::default())
        {
            self.draw(&paint);
        }
    }

    fn render_stage3d(&mut self, _bitmap: BitmapHandle, _transform: Transform) {}

    fn render_shape(&mut self, shape: ShapeHandle, transform: Transform) {
        if self.state == State::Ignore {
            return;
        }
        let shape: &Shape = <dyn Any>::downcast_ref(&*shape.0).expect("a shape of this renderer");
        let at = Affine::from_matrix(&transform.matrix);
        let mut widths = LineScales::new(&transform.matrix);
        for piece in &shape.0 {
            match piece {
                Piece::Fill { path, rule, style } => {
                    if self.cover(path, *rule, at.sk()) {
                        self.draw_style(style, &at, &transform);
                    }
                }
                Piece::Line { path, style, width, scale, cap, join, miter } => {
                    let stroke = Stroke {
                        width: widths.transform_width(*width, *scale),
                        miter_limit: *miter,
                        line_cap: *cap,
                        line_join: *join,
                        dash: None,
                    };
                    let line = path.clone().transform(at.sk()).and_then(|p| p.stroke(&stroke, 1.0));
                    if let Some(p) = line
                        && self.cover(&p, tiny_skia::FillRule::Winding, Default::default())
                    {
                        self.draw_style(style, &at, &transform);
                    }
                }
            }
        }
    }

    fn render_alpha_mask(&mut self, maskee: CommandList, mask: CommandList) {
        match self.state {
            State::Ignore => return,
            State::Mask(_) => return mask.execute(self),
            State::Content => {}
        }
        let was = std::mem::replace(&mut self.in_layer, false);
        let mut a = self.apart(maskee);
        let m = self.apart(mask);
        self.in_layer = was;
        let d = a.dirty;
        for y in d.y0..d.y1 {
            for i in (y * a.w + d.x0) as usize..(y * a.w + d.x1) as usize {
                a.px[i] = mul_un8(a.px[i], m.px[i] >> 24);
            }
        }
        self.free_layer(m);
        self.merge(a, BlendMode::Normal);
    }

    fn draw_rect(&mut self, color: Color, matrix: Matrix) {
        let at = Affine::from_matrix(&matrix);
        let paint = Paint::Solid(premul(color));
        if let Some(r) = upright(&at, 1.0, 1.0) {
            self.draw_rect_of(r, &paint);
        } else if let Some(p) = quad(&at, 1.0, 1.0)
            && self.cover(&p, tiny_skia::FillRule::Winding, Default::default())
        {
            self.draw(&paint);
        }
    }

    fn draw_line(&mut self, color: Color, matrix: Matrix) {
        self.lines(&[(0.0, 0.0), (1.0, 0.0)], color, matrix);
    }

    fn draw_line_rect(&mut self, color: Color, matrix: Matrix) {
        self.lines(&[(0.0, 0.0), (1.0, 0.0), (1.0, 1.0), (0.0, 1.0), (0.0, 0.0)], color, matrix);
    }

    fn push_mask(&mut self) {
        self.masks.push(MaskEntry { made: Building::Nothing, clip: self.clip.clone(), state: self.state });
        self.state = State::Mask(self.masks.len() - 1);
    }

    fn activate_mask(&mut self) {
        let e = self.masks.last_mut().expect("a mask");
        self.clip = Some(Rc::new(match std::mem::replace(&mut e.made, Building::Nothing) {
            Building::Nothing => Clip { rect: Rect::EMPTY, cov: None },
            Building::Rect(rect) => Clip { rect, cov: None },
            Building::Cover(cov, rect) => Clip { rect, cov: Some(cov) },
        }));
        self.state = e.state;
    }

    fn deactivate_mask(&mut self) {
        self.state = State::Ignore;
    }

    fn pop_mask(&mut self) {
        let e = self.masks.pop().expect("a mask");
        self.clip = e.clip;
        self.state = e.state;
    }

    fn blend(&mut self, commands: CommandList, mode: RenderBlendMode) {
        match self.state {
            State::Ignore => return,
            State::Mask(_) => return commands.execute(self),
            State::Content => {}
        }
        let mode = match mode {
            RenderBlendMode::Builtin(m) => m,
            RenderBlendMode::Shader(_) => BlendMode::Normal,
        };
        if matches!(mode, BlendMode::Alpha | BlendMode::Erase) && !self.in_layer {
            return;
        }
        let was = self.in_layer;
        self.in_layer |= mode == BlendMode::Layer;
        let l = self.apart(commands);
        self.in_layer = was;
        self.merge(l, mode);
    }
}

impl Painter<'_> {
    /// Puts a layer on the one below it.
    fn merge(&mut self, l: Layer, mode: BlendMode) {
        let r = l.dirty.and(&self.within());
        if !r.is_empty() {
            let clip = self.clip.clone();
            let cov = clip.as_ref().and_then(|c| c.cov.as_deref());
            let to = self.layers.last_mut().expect("a layer");
            to.dirty = to.dirty.or(&r);
            for y in r.y0..r.y1 {
                let span = (y * l.w + r.x0) as usize..(y * l.w + r.x1) as usize;
                let k = cov.map(|c| &c[span.clone()]);
                let (dst, src) = (&mut to.px[span.clone()], &l.px[span]);
                if matches!(mode, BlendMode::Normal | BlendMode::Layer) {
                    put_row(dst, src, 255, k);
                } else {
                    blend_row(dst, src, k, mode);
                }
            }
        }
        self.free_layer(l);
    }
}

/// One loop for each mode, so that none has to ask at every pixel which it is.
fn blend_row(dst: &mut [u32], src: &[u32], clip: Option<&[u8]>, mode: BlendMode) {
    macro_rules! each {
        ($($m:ident)*) => {
            match mode {
                $(BlendMode::$m => blend_row_as(dst, src, clip, BlendMode::$m),)*
                _ => put_row(dst, src, 255, clip),
            }
        };
    }
    each!(Add Erase Alpha Subtract Screen Multiply Lighten Darken Difference Invert Overlay HardLight)
}

#[inline(always)]
fn blend_row_as(dst: &mut [u32], src: &[u32], clip: Option<&[u8]>, mode: BlendMode) {
    for (i, (d, s)) in dst.iter_mut().zip(src).enumerate() {
        let s = match clip {
            Some(k) => mul_un8(*s, u32::from(k[i])),
            None => *s,
        };
        let sa = s >> 24;
        if sa == 0 {
            continue;
        }
        let to = *d;
        let over_alpha = sa + un8(to >> 24, 255 - sa);
        *d = match mode {
            BlendMode::Add => (add_sat(s, to) & 0x00ff_ffff) | over_alpha << 24,
            BlendMode::Erase => mul_un8(to, 255 - sa),
            BlendMode::Alpha => mul_un8(to, sa),
            _ => {
                let (a, b) = (s.to_le_bytes().map(u32::from), to.to_le_bytes().map(u32::from));
                let mut o = [0u8, 0, 0, over_alpha as u8];
                for c in 0..3 {
                    o[c] = channel(a[c], a[3], b[c], b[3], mode).min(over_alpha) as u8;
                }
                u32::from_le_bytes(o)
            }
        };
    }
}

#[inline(always)]
fn channel(s: u32, sa: u32, d: u32, da: u32, mode: BlendMode) -> u32 {
    match mode {
        BlendMode::Subtract => return d.saturating_sub(s),
        BlendMode::Screen => return s + un8(d, 255 - s),
        _ => {}
    }
    let outside = un8(s, 255 - da) + un8(d, 255 - sa);
    if da == 0 {
        return outside;
    }
    // a division for each byte is slow, and most pixels are opaque
    let us = if sa == 255 { s } else { (s * 255 + sa / 2) / sa };
    let ud = if da == 255 { d } else { (d * 255 + da / 2) / da };
    let hard = |s: u32, d: u32| {
        if s <= 127 { un8(s * 2, d) } else { 255 - un8(255 - d, 2 * (255 - s)) }
    };
    let f = match mode {
        BlendMode::Multiply => un8(us, ud),
        BlendMode::Lighten => us.max(ud),
        BlendMode::Darken => us.min(ud),
        BlendMode::Difference => us.abs_diff(ud),
        BlendMode::Invert => return un8(d, 255 - sa) + un8(sa, da - d.min(da)),
        BlendMode::Overlay => hard(ud, us),
        BlendMode::HardLight => hard(us, ud),
        _ => us,
    };
    outside + un8(un8(sa, da), f)
}

/// The renderer: `frame` is the newest finished picture.
pub struct SoftRenderer {
    size: ViewportDimensions,
    quality: StageQuality,
    base: Option<Layer>,
    spare_layers: Vec<Layer>,
    coverer: Coverer,
    runs: Runs,
}

impl SoftRenderer {
    pub fn new(width: u32, height: u32) -> Self {
        Self {
            size: ViewportDimensions { width, height, scale_factor: 1.0 },
            quality: StageQuality::High,
            base: None,
            spare_layers: Vec::new(),
            coverer: Coverer::default(),
            runs: Runs::default(),
        }
    }

    pub fn frame(&self) -> Option<(&[u32], u32, u32)> {
        self.base.as_ref().map(|l| (&l.px[..], l.w as u32, l.h as u32))
    }

    fn paint(&mut self, onto: Layer, commands: CommandList, quality: StageQuality, in_layer: bool) -> Layer {
        let mut p = Painter {
            layers: vec![onto],
            spare_layers: &mut self.spare_layers,
            coverer: &mut self.coverer,
            runs: &mut self.runs,
            row: Vec::new(),
            clip: None,
            masks: Vec::new(),
            state: State::Content,
            smooth: quality != StageQuality::Low,
            in_layer,
        };
        commands.execute(&mut p);
        p.layers.pop().expect("the layer")
    }

    fn style(&mut self, f: &FillStyle, bitmaps: &dyn BitmapSource) -> Option<Style> {
        Some(match f {
            FillStyle::Color(c) => Style::Color(*c),
            FillStyle::LinearGradient(g) => Style::Gradient(Box::new(Gradient::new(g, GradientKind::Linear, 0.0))),
            FillStyle::RadialGradient(g) => Style::Gradient(Box::new(Gradient::new(g, GradientKind::Radial, 0.0))),
            FillStyle::FocalGradient { gradient, focal_point } => {
                Style::Gradient(Box::new(Gradient::new(gradient, GradientKind::Focal, focal_point.to_f32())))
            }
            FillStyle::Bitmap { id, matrix, is_smoothed, is_repeating } => {
                let handle = bitmaps.bitmap_handle(*id, self)?;
                let m = Affine::from_matrix(&Matrix::from(*matrix));
                // it takes a picture's pixels to twentieths of a pixel
                let t = 1.0 / 20.0;
                let matrix = Affine { a: m.a * t, b: m.b * t, c: m.c * t, d: m.d * t, ..m };
                Style::Bitmap { handle, matrix, smooth: *is_smoothed, repeat: *is_repeating }
            }
        })
    }
}

fn layer_of(t: &Tex) -> Layer {
    let (w, h) = (t.w as i32, t.h as i32);
    Layer { w, h, px: std::mem::take(&mut *t.px.borrow_mut()), dirty: Rect::EMPTY }
}

impl RenderBackend for SoftRenderer {
    fn viewport_dimensions(&self) -> ViewportDimensions {
        self.size
    }

    fn set_viewport_dimensions(&mut self, d: ViewportDimensions) {
        self.size = d;
        self.spare_layers.clear();
    }

    fn register_shape(&mut self, shape: DistilledShape, bitmaps: &dyn BitmapSource) -> ShapeHandle {
        let mut out = Vec::with_capacity(shape.paths.len());
        for p in &shape.paths {
            match p {
                DrawPath::Fill { style, commands, winding_rule } => {
                    if let Some(path) = build_path(commands, false)
                        && let Some(style) = self.style(style, bitmaps)
                    {
                        let rule = match winding_rule {
                            FillRule::EvenOdd => tiny_skia::FillRule::EvenOdd,
                            FillRule::NonZero => tiny_skia::FillRule::Winding,
                        };
                        out.push(Piece::Fill { path, rule, style });
                    }
                }
                DrawPath::Stroke { style: line, is_closed, commands } => {
                    if let Some(path) = build_path(commands, *is_closed)
                        && let Some(style) = self.style(line.fill_style(), bitmaps)
                    {
                        let (join, miter) = match line.join_style() {
                            LineJoinStyle::Round => (LineJoin::Round, 4.0),
                            LineJoinStyle::Bevel => (LineJoin::Bevel, 4.0),
                            LineJoinStyle::Miter(l) => (LineJoin::Miter, l.to_f32().max(1.0)),
                        };
                        out.push(Piece::Line {
                            path,
                            style,
                            width: line.width().to_pixels() as f32,
                            scale: match (line.allow_scale_x(), line.allow_scale_y()) {
                                (false, false) => LineScaleMode::None,
                                (true, false) => LineScaleMode::Horizontal,
                                (false, true) => LineScaleMode::Vertical,
                                (true, true) => LineScaleMode::Both,
                            },
                            cap: match line.start_cap() {
                                LineCapStyle::Round => LineCap::Round,
                                LineCapStyle::None => LineCap::Butt,
                                LineCapStyle::Square => LineCap::Square,
                            },
                            join,
                            miter,
                        });
                    }
                }
            }
        }
        ShapeHandle(Arc::new(Shape(out)))
    }

    fn render_offscreen(
        &mut self,
        handle: BitmapHandle,
        commands: CommandList,
        quality: StageQuality,
        bounds: PixelRegion,
    ) -> Option<Box<dyn SyncHandle>> {
        let t = tex(&handle);
        // the commands may read the picture they draw on
        let px = t.px.borrow().clone();
        let l = Layer { w: t.w as i32, h: t.h as i32, px, dirty: Rect::EMPTY };
        let l = self.paint(l, commands, quality, true);
        *t.px.borrow_mut() = l.px;
        Some(Box::new(Done { handle, region: bounds }))
    }

    fn apply_filter(
        &mut self,
        source: BitmapHandle,
        source_point: (u32, u32),
        source_size: (u32, u32),
        destination: BitmapHandle,
        dest_point: (i32, i32),
        filter: Filter,
    ) -> Option<Box<dyn SyncHandle>> {
        let (from, to) = (tex(&source), tex(&destination));
        let (w, h) = (source_size.0 as usize, source_size.1 as usize);
        let mut px = vec![0u32; w * h];
        {
            let f = from.px.borrow();
            for y in 0..h.min((from.h.saturating_sub(source_point.1)) as usize) {
                let o = (y + source_point.1 as usize) * from.w as usize + source_point.0 as usize;
                let n = w.min(from.w.saturating_sub(source_point.0) as usize);
                px[y * w..y * w + n].copy_from_slice(&f[o..o + n]);
            }
        }
        let p = filters::apply(Pic { w, h, px }, &filter, map_of(&filter).as_ref());
        let mut out = to.px.borrow_mut();
        for y in 0..p.h as i32 {
            let ty = y + dest_point.1;
            if ty < 0 || ty >= to.h as i32 {
                continue;
            }
            for x in 0..p.w as i32 {
                let tx = x + dest_point.0;
                if tx >= 0 && tx < to.w as i32 {
                    out[ty as usize * to.w as usize + tx as usize] = p.px[y as usize * p.w + x as usize];
                }
            }
        }
        drop(out);
        let region = PixelRegion::for_whole_size(to.w, to.h);
        Some(Box::new(Done { handle: destination, region }))
    }

    fn is_filter_supported(&self, filter: &Filter) -> bool {
        filters::supported(filter)
    }

    fn is_offscreen_supported(&self) -> bool {
        true
    }

    fn submit_frame(&mut self, clear: Color, commands: CommandList, cache_entries: Vec<BitmapCacheEntry>) {
        for e in cache_entries {
            let t = tex(&e.handle);
            let mut l = layer_of(t);
            l.px.fill(premul(e.clear));
            let l = self.paint(l, e.commands, self.quality, false);
            let mut p = Pic { w: t.w as usize, h: t.h as usize, px: l.px };
            for f in &e.filters {
                p = filters::apply(p, f, map_of(f).as_ref());
            }
            *t.px.borrow_mut() = p.px;
        }
        let (w, h) = (self.size.width as i32, self.size.height as i32);
        let mut l = match self.base.take() {
            Some(l) if l.w == w && l.h == h => l,
            _ => Layer::new(w, h),
        };
        l.px.fill(premul(clear));
        self.base = Some(self.paint(l, commands, self.quality, false));
    }

    fn create_empty_texture(&mut self, width: NonZeroU32, height: NonZeroU32) -> Result<BitmapHandle, Error> {
        let (w, h) = (width.get(), height.get());
        if w as u64 * h as u64 > 80_000_000 {
            return Err(Error::TooLarge); // it is drawn without its filters then
        }
        Ok(BitmapHandle(Arc::new(Tex { w, h, px: RefCell::new(vec![0; (w * h) as usize]) })))
    }

    fn register_bitmap(&mut self, bitmap: Bitmap<'_>) -> Result<BitmapHandle, Error> {
        let b = bitmap.to_rgba();
        Ok(BitmapHandle(Arc::new(Tex { w: b.width(), h: b.height(), px: RefCell::new(pixels(b.data())) })))
    }

    fn update_texture(&mut self, handle: &BitmapHandle, bitmap: Bitmap<'_>, region: PixelRegion) -> Result<(), Error> {
        let t = tex(handle);
        let b = bitmap.to_rgba();
        let mut px = t.px.borrow_mut();
        let (x0, x1) = (region.x_min.min(t.w) as usize, region.x_max.min(t.w) as usize);
        for y in region.y_min.min(t.h) as usize..region.y_max.min(t.h) as usize {
            let o = y * t.w as usize;
            for (d, s) in px[o + x0..o + x1].iter_mut().zip(b.data()[(o + x0) * 4..(o + x1) * 4].chunks_exact(4)) {
                *d = u32::from_le_bytes([s[0], s[1], s[2], s[3]]);
            }
        }
        Ok(())
    }

    fn create_context3d(&mut self, _profile: Context3DProfile) -> Result<Box<dyn Context3D>, Error> {
        Err(Error::Unimplemented("createContext3D".into()))
    }

    fn debug_info(&self) -> Cow<'static, str> {
        Cow::Borrowed("Renderer: Hopper, software")
    }

    fn name(&self) -> &'static str {
        "software"
    }

    fn set_quality(&mut self, quality: StageQuality) {
        self.quality = quality;
    }

    fn compile_pixelbender_shader(&mut self, shader: PixelBenderShader) -> Result<PixelBenderShaderHandle, Error> {
        Ok(PixelBenderShaderHandle(Arc::new(Shader(shader))))
    }

    /// Shaders written in Pixel Bender are not run: what goes in comes out.
    /// An error here would stop the movie.
    fn run_pixelbender_shader(
        &mut self,
        _handle: PixelBenderShaderHandle,
        arguments: &[PixelBenderShaderArgument],
        target: &PixelBenderTarget,
    ) -> Result<PixelBenderOutput, Error> {
        let handle = match target {
            PixelBenderTarget::Bytes { width, height } => {
                return Ok(PixelBenderOutput::Bytes(vec![0; (width * height) as usize * 16]));
            }
            PixelBenderTarget::Bitmap(h) => h.clone(),
        };
        let to = tex(&handle);
        let from = arguments.iter().find_map(|a| match a {
            PixelBenderShaderArgument::ImageInput { texture: Some(ImageInputTexture::Bitmap(b)), .. } => Some(b),
            _ => None,
        });
        if let Some(from) = from.map(tex) {
            let px = from.px.borrow().clone();
            let (w, h) = (from.w.min(to.w) as usize, from.h.min(to.h) as usize);
            let mut out = to.px.borrow_mut();
            for y in 0..h {
                let (o, i) = (y * to.w as usize, y * from.w as usize);
                out[o..o + w].copy_from_slice(&px[i..i + w]);
            }
        }
        let region = PixelRegion::for_whole_size(to.w, to.h);
        Ok(PixelBenderOutput::Bitmap(Box::new(Done { handle, region })))
    }

    fn resolve_sync_handle(&mut self, handle: Box<dyn SyncHandle>, with_rgba: RgbaBufRead) -> Result<(), Error> {
        let d = Box::<dyn Any>::downcast::<Done>(handle).expect("a handle of this renderer");
        let t = tex(&d.handle);
        let px = t.px.borrow();
        let r = d.region;
        let (w, h) = (r.width() as usize, r.height() as usize);
        if w == t.w as usize {
            let o = r.y_min as usize * w;
            with_rgba(bytes(&px[o..o + w * h]), r.width() * 4);
            return Ok(());
        }
        let mut part = Vec::with_capacity(w * h);
        for y in r.y_min as usize..r.y_max as usize {
            let o = y * t.w as usize + r.x_min as usize;
            part.extend_from_slice(&px[o..o + w]);
        }
        with_rgba(bytes(&part), r.width() * 4);
        Ok(())
    }
}

fn map_of(f: &Filter) -> Option<Pic> {
    let Filter::DisplacementMapFilter(d) = f else { return None };
    let t = tex(d.map_bitmap.as_ref()?);
    Some(Pic { w: t.w as usize, h: t.h as usize, px: t.px.borrow().clone() })
}
