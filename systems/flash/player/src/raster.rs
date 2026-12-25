//! Pixels: layers, clips, coverage and the ways a covered pixel gets its
//! colour. Colours are premultiplied RGBA bytes, held as little-endian u32.

use ruffle_render::matrix::Matrix;
use swf::{ColorTransform, GradientInterpolation, GradientSpread};
use tiny_skia::Transform as SkTransform;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Rect {
    pub x0: i32,
    pub y0: i32,
    pub x1: i32,
    pub y1: i32,
}

impl Rect {
    pub const EMPTY: Rect = Rect { x0: 0, y0: 0, x1: 0, y1: 0 };

    pub fn new(x0: i32, y0: i32, x1: i32, y1: i32) -> Self {
        Self { x0, y0, x1, y1 }
    }

    pub fn is_empty(&self) -> bool {
        self.x0 >= self.x1 || self.y0 >= self.y1
    }

    pub fn and(&self, o: &Rect) -> Rect {
        let r = Rect::new(
            self.x0.max(o.x0),
            self.y0.max(o.y0),
            self.x1.min(o.x1),
            self.y1.min(o.y1),
        );
        if r.is_empty() { Rect::EMPTY } else { r }
    }

    pub fn or(&self, o: &Rect) -> Rect {
        if self.is_empty() {
            return *o;
        }
        if o.is_empty() {
            return *self;
        }
        Rect::new(
            self.x0.min(o.x0),
            self.y0.min(o.y0),
            self.x1.max(o.x1),
            self.y1.max(o.y1),
        )
    }

    pub fn w(&self) -> i32 {
        self.x1 - self.x0
    }

    pub fn h(&self) -> i32 {
        self.y1 - self.y0
    }
}

/// A picture being drawn. `dirty` holds every pixel drawn since it was clear.
pub struct Layer {
    pub w: i32,
    pub h: i32,
    pub px: Vec<u32>,
    pub dirty: Rect,
}

impl Layer {
    pub fn new(w: i32, h: i32) -> Self {
        Self {
            w,
            h,
            px: vec![0; (w * h) as usize],
            dirty: Rect::EMPTY,
        }
    }

    pub fn bounds(&self) -> Rect {
        Rect::new(0, 0, self.w, self.h)
    }

    /// Makes it transparent again.
    pub fn wipe(&mut self) {
        let d = self.dirty;
        for y in d.y0..d.y1 {
            let o = (y * self.w) as usize;
            self.px[o + d.x0 as usize..o + d.x1 as usize].fill(0);
        }
        self.dirty = Rect::EMPTY;
    }
}

/// Where drawing is let through: nowhere outside `rect`, and inside it as
/// much as `cov` says (all of it, without one). `cov` covers the whole layer.
pub struct Clip {
    pub rect: Rect,
    pub cov: Option<Vec<u8>>,
}

#[inline(always)]
pub fn mul_un8(c: u32, a: u32) -> u32 {
    // each byte of c times a/255, rounded
    let t = (c & 0x00ff_00ff) * a + 0x0080_0080;
    let lo = ((t + ((t >> 8) & 0x00ff_00ff)) >> 8) & 0x00ff_00ff;
    let t = ((c >> 8) & 0x00ff_00ff) * a + 0x0080_0080;
    let hi = (t + ((t >> 8) & 0x00ff_00ff)) & 0xff00_ff00;
    lo | hi
}

/// Adds bytes, holding at 255.
#[inline(always)]
pub fn add_sat(a: u32, b: u32) -> u32 {
    let lo = (a & 0x00ff_00ff) + (b & 0x00ff_00ff);
    let hi = ((a >> 8) & 0x00ff_00ff) + ((b >> 8) & 0x00ff_00ff);
    let lo = (lo | (0x0100_0100 - ((lo >> 8) & 0x00ff_00ff))) & 0x00ff_00ff;
    let hi = (hi | (0x0100_0100 - ((hi >> 8) & 0x00ff_00ff))) & 0x00ff_00ff;
    lo | (hi << 8)
}

#[inline(always)]
pub fn over(src: u32, dst: u32) -> u32 {
    add_sat(src, mul_un8(dst, 255 - (src >> 24)))
}

pub fn premul(c: swf::Color) -> u32 {
    let opaque = u32::from_le_bytes([c.r, c.g, c.b, 255]);
    mul_un8(opaque, u32::from(c.a))
}

/// A colour transform made ready for premultiplied pixels.
#[derive(Clone, Copy)]
pub enum Tint {
    None,
    /// only fades
    Alpha(u32),
    Full {
        mult: [i32; 4],
        add: [i32; 4],
    },
}

impl Tint {
    pub fn new(c: &ColorTransform) -> Self {
        let m = c.mult_rgba_normalized();
        let no_add = c.r_add == 0 && c.g_add == 0 && c.b_add == 0 && c.a_add == 0;
        if no_add && m[0] == 1.0 && m[1] == 1.0 && m[2] == 1.0 && (0.0..=1.0).contains(&m[3]) {
            let a = (m[3] * 255.0 + 0.5) as u32;
            return if a == 255 { Tint::None } else { Tint::Alpha(a) };
        }
        Tint::Full {
            mult: m.map(|v| (v * 256.0) as i32),
            add: [
                i32::from(c.r_add),
                i32::from(c.g_add),
                i32::from(c.b_add),
                i32::from(c.a_add),
            ],
        }
    }

    #[inline(always)]
    pub fn apply(&self, c: u32) -> u32 {
        match self {
            Tint::None => c,
            Tint::Alpha(a) => mul_un8(c, *a),
            Tint::Full { mult, add } => {
                let [r, g, b, a] = c.to_le_bytes().map(i32::from);
                if a == 0 {
                    // a clear pixel has no colour to change
                    return 0;
                }
                let un = |v: i32| if a == 255 { v } else { (v * 255 + a / 2) / a };
                let ch = |v: i32, i: usize| (((v * mult[i]) >> 8) + add[i]).clamp(0, 255) as u32;
                let na = ch(a, 3);
                let rgb = ch(un(r), 0) | ch(un(g), 1) << 8 | ch(un(b), 2) << 16 | 0xff00_0000;
                mul_un8(rgb, na)
            }
        }
    }

    pub fn row(&self, row: &mut [u32]) {
        match self {
            Tint::None => {}
            Tint::Alpha(a) => row.iter_mut().for_each(|p| *p = mul_un8(*p, *a)),
            _ => row.iter_mut().for_each(|p| *p = self.apply(*p)),
        }
    }
}

/// A point of the picture turned into a point of a fill.
#[derive(Clone, Copy, Debug)]
pub struct Affine {
    pub a: f32,
    pub b: f32,
    pub c: f32,
    pub d: f32,
    pub tx: f32,
    pub ty: f32,
}

impl Affine {
    pub fn from_matrix(m: &Matrix) -> Self {
        Self {
            a: m.a,
            b: m.b,
            c: m.c,
            d: m.d,
            tx: m.tx.to_pixels() as f32,
            ty: m.ty.to_pixels() as f32,
        }
    }

    /// self after o
    pub fn mul(&self, o: &Affine) -> Affine {
        Affine {
            a: self.a * o.a + self.c * o.b,
            b: self.b * o.a + self.d * o.b,
            c: self.a * o.c + self.c * o.d,
            d: self.b * o.c + self.d * o.d,
            tx: self.a * o.tx + self.c * o.ty + self.tx,
            ty: self.b * o.tx + self.d * o.ty + self.ty,
        }
    }

    pub fn inverse(&self) -> Option<Affine> {
        let (a, b, c, d) = (self.a as f64, self.b as f64, self.c as f64, self.d as f64);
        let (tx, ty) = (self.tx as f64, self.ty as f64);
        let det = a * d - b * c;
        if det == 0.0 || !det.is_finite() {
            return None;
        }
        Some(Affine {
            a: (d / det) as f32,
            b: (-b / det) as f32,
            c: (-c / det) as f32,
            d: (a / det) as f32,
            tx: ((c * ty - d * tx) / det) as f32,
            ty: ((b * tx - a * ty) / det) as f32,
        })
    }

    pub fn sk(&self) -> SkTransform {
        SkTransform::from_row(self.a, self.b, self.c, self.d, self.tx, self.ty)
    }

    #[inline(always)]
    pub fn at(&self, x: f32, y: f32) -> (f32, f32) {
        (
            self.a * x + self.c * y + self.tx,
            self.b * x + self.d * y + self.ty,
        )
    }

    /// Whether it only moves by whole pixels.
    pub fn whole_move(&self) -> Option<(i32, i32)> {
        let near = |v: f32, w: f32| (v - w).abs() < 0.0005;
        if near(self.a, 1.0) && near(self.d, 1.0) && near(self.b, 0.0) && near(self.c, 0.0) {
            let (x, y) = (self.tx.round(), self.ty.round());
            if (self.tx - x).abs() < 0.03 && (self.ty - y).abs() < 0.03 {
                return Some((x as i32, y as i32));
            }
        }
        None
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum GradientKind {
    Linear,
    Radial,
    Focal,
}

#[derive(Debug)]
pub struct Gradient {
    pub kind: GradientKind,
    pub focal: f32,
    pub spread: GradientSpread,
    /// the gradient's square (-1 to 1) in the shape's pixels
    pub matrix: Affine,
    /// straight (not premultiplied) colours
    pub table: Vec<[u8; 4]>,
}

fn to_linear(v: f32) -> f32 {
    if v <= 0.04045 { v / 12.92 } else { ((v + 0.055) / 1.055).powf(2.4) }
}

fn to_srgb(v: f32) -> f32 {
    if v <= 0.0031308 { v * 12.92 } else { 1.055 * v.powf(1.0 / 2.4) - 0.055 }
}

impl Gradient {
    pub fn new(g: &swf::Gradient, kind: GradientKind, focal: f32) -> Self {
        let linear = g.interpolation == GradientInterpolation::LinearRgb;
        let n = g.records.len();
        let mut table = Vec::with_capacity(256);
        // stops are taken in the order they are written, as Flash does, even
        // where their places go backwards
        let mut last = 0;
        for t in 0..256usize {
            if n == 0 {
                table.push([0; 4]);
                continue;
            }
            if last + 1 < n && t > usize::from(g.records[last + 1].ratio) {
                last += 1;
            }
            let (p, q) = (&g.records[last], &g.records[(last + 1).min(n - 1)]);
            let (from, to) = (f32::from(p.ratio), f32::from(q.ratio));
            let at = t as f32;
            let f = if at <= from || from == to {
                0.0
            } else if at > to {
                1.0
            } else {
                (at - from) / (to - from)
            };
            let mix = |a: u8, b: u8| (f32::from(a) + (f32::from(b) - f32::from(a)) * f) as u8;
            let mix_lin = |a: u8, b: u8| {
                let (a, b) = (to_linear(f32::from(a) / 255.0), to_linear(f32::from(b) / 255.0));
                (to_srgb(a + (b - a) * f) * 255.0 + 0.5) as u8
            };
            let (p, q) = (p.color, q.color);
            table.push(if linear {
                [mix_lin(p.r, q.r), mix_lin(p.g, q.g), mix_lin(p.b, q.b), mix(p.a, q.a)]
            } else {
                [mix(p.r, q.r), mix(p.g, q.g), mix(p.b, q.b), mix(p.a, q.a)]
            });
        }
        // the square is 32768 twips wide: 1638.4 pixels
        let m = Affine::from_matrix(&Matrix::from(g.matrix));
        let matrix = m.mul(&Affine { a: 819.2, b: 0.0, c: 0.0, d: 819.2, tx: 0.0, ty: 0.0 });
        Self { kind, focal: focal.clamp(-0.98, 0.98), spread: g.spread, matrix, table }
    }

    #[inline(always)]
    fn index(&self, t: f32) -> usize {
        let t = match self.spread {
            GradientSpread::Pad => t.clamp(0.0, 1.0),
            GradientSpread::Repeat => t - t.floor(),
            GradientSpread::Reflect => {
                let u = t.abs();
                let f = u - u.floor();
                if (u as i32) & 1 == 0 { f } else { 1.0 - f }
            }
        };
        ((t * 255.0 + 0.5) as usize).min(255)
    }

    pub fn row(&self, inv: &Affine, colors: &[u32; 256], x: i32, y: i32, out: &mut [u32]) {
        let (mut u, mut v) = inv.at(x as f32 + 0.5, y as f32 + 0.5);
        match self.kind {
            GradientKind::Linear => {
                for p in out {
                    *p = colors[self.index((u + 1.0) * 0.5)];
                    u += inv.a;
                }
            }
            GradientKind::Radial => {
                for p in out {
                    *p = colors[self.index((u * u + v * v).sqrt())];
                    u += inv.a;
                    v += inv.b;
                }
            }
            GradientKind::Focal => {
                let f = self.focal;
                for p in out {
                    let (dx, dy) = (f - u, -v);
                    let l = (dx * dx + dy * dy).sqrt();
                    let t = if l == 0.0 {
                        0.0
                    } else {
                        let (dx, dy) = (dx / l, dy / l);
                        l / ((1.0 - f * f * dy * dy).max(0.0).sqrt() + f * dx)
                    };
                    *p = colors[self.index(t)];
                    u += inv.a;
                    v += inv.b;
                }
            }
        }
    }
}

/// Reads a picture along a row of the output. `src` is the part of the
/// picture that may be read, `inv` goes from the output to the picture.
pub struct Sampler<'a> {
    pub px: &'a [u32],
    pub stride: i32,
    pub src: Rect,
    pub inv: Affine,
    pub smooth: bool,
    pub repeat: bool,
}

impl Sampler<'_> {
    #[inline(always)]
    fn texel(&self, x: i32, y: i32) -> u32 {
        let (w, h) = (self.src.w(), self.src.h());
        let (x, y) = if self.repeat {
            (x.rem_euclid(w), y.rem_euclid(h))
        } else {
            (x.clamp(0, w - 1), y.clamp(0, h - 1))
        };
        self.px[((y + self.src.y0) * self.stride + x + self.src.x0) as usize]
    }

    pub fn row(&self, x: i32, y: i32, out: &mut [u32]) {
        let (u0, v0) = self.inv.at(x as f32 + 0.5, y as f32 + 0.5);
        // 16.16 steps; far away places are pulled in so they can't run over
        let fix = |v: f32| (f64::from(v) * 65536.0) as i64;
        let (du, dv) = (fix(self.inv.a), fix(self.inv.b));
        if !self.smooth || self.inv.whole_move().is_some() {
            let (mut u, mut v) = (fix(u0), fix(v0));
            if !self.repeat && du == 65536 && dv == 0 {
                let (x, y) = ((u >> 16) as i32, (v >> 16) as i32);
                if x >= 0 && y >= 0 && y < self.src.h() && x as usize + out.len() <= self.src.w() as usize {
                    let o = ((y + self.src.y0) * self.stride + x + self.src.x0) as usize;
                    out.copy_from_slice(&self.px[o..o + out.len()]);
                    return;
                }
            }
            for p in out {
                *p = self.texel((u >> 16) as i32, (v >> 16) as i32);
                u += du;
                v += dv;
            }
            return;
        }
        let (mut u, mut v) = (fix(u0 - 0.5), fix(v0 - 0.5));
        let (w, h) = (i64::from(self.src.w()), i64::from(self.src.h()));
        let stride = self.stride as usize;
        for p in out {
            let (xi, yi) = (u >> 16, v >> 16);
            let (fx, fy) = ((u >> 8) as u64 & 255, (v >> 8) as u64 & 255);
            let [a, b, c, d] = if xi >= 0 && yi >= 0 && xi + 1 < w && yi + 1 < h {
                let o = (yi as usize + self.src.y0 as usize) * stride + xi as usize + self.src.x0 as usize;
                let (up, down) = (&self.px[o..o + 2], &self.px[o + stride..o + stride + 2]);
                [up[0], up[1], down[0], down[1]]
            } else {
                let (x, y) = (xi as i32, yi as i32);
                [self.texel(x, y), self.texel(x + 1, y), self.texel(x, y + 1), self.texel(x + 1, y + 1)]
            };
            *p = if a == b && c == d && a == c {
                a
            } else {
                narrow(mix(mix(wide(a), wide(b), fx), mix(wide(c), wide(d), fx), fy))
            };
            u += du;
            v += dv;
        }
    }
}

const BYTES: u64 = 0x00ff_00ff_00ff_00ff;

/// A colour with 16 bits of room for each byte.
#[inline(always)]
fn wide(c: u32) -> u64 {
    (u64::from(c) | u64::from(c) << 24) & BYTES
}

#[inline(always)]
fn narrow(c: u64) -> u32 {
    (c | c >> 24) as u32
}

#[inline(always)]
fn mix(a: u64, b: u64, f: u64) -> u64 {
    ((a * (256 - f) + b * f + 0x0080_0080_0080_0080) >> 8) & BYTES
}

/// Puts a row of colours on the picture, as far as `clip` lets it through.
#[inline]
pub fn put_row(dst: &mut [u32], src: &[u32], cov: u8, clip: Option<&[u8]>) {
    match (clip, cov) {
        (None, 255) => {
            for (d, s) in dst.iter_mut().zip(src) {
                *d = over(*s, *d);
            }
        }
        (None, _) => {
            for (d, s) in dst.iter_mut().zip(src) {
                *d = over(mul_un8(*s, u32::from(cov)), *d);
            }
        }
        (Some(k), _) => {
            for ((d, s), k) in dst.iter_mut().zip(src).zip(k) {
                *d = over(mul_un8(*s, un8(u32::from(cov), u32::from(*k))), *d);
            }
        }
    }
}

/// The same for one colour.
#[inline]
pub fn put_solid(dst: &mut [u32], color: u32, cov: u8, clip: Option<&[u8]>) {
    let color = mul_un8(color, u32::from(cov));
    match clip {
        None if color >> 24 == 255 => dst.fill(color),
        None => {
            for d in dst {
                *d = over(color, *d);
            }
        }
        Some(k) => {
            for (d, k) in dst.iter_mut().zip(k) {
                *d = over(mul_un8(color, u32::from(*k)), *d);
            }
        }
    }
}

#[inline(always)]
pub fn un8(a: u32, b: u32) -> u32 {
    let t = a * b + 128;
    (t + (t >> 8)) >> 8
}
