//! Flash's bitmap filters on premultiplied pictures. The arithmetic follows
//! what Ruffle's graphics-card filters work out.

use crate::raster::{add_sat, mul_un8, premul};
use ruffle_render::filters::{DisplacementMapFilterComponent, DisplacementMapFilterMode, Filter};
use swf::{BlurFilter, Color};

pub struct Pic {
    pub w: usize,
    pub h: usize,
    pub px: Vec<u32>,
}

impl Pic {
    fn like(&self) -> Pic {
        Pic { w: self.w, h: self.h, px: vec![0; self.px.len()] }
    }

    fn alpha(&self, x: i32, y: i32) -> f32 {
        let x = x.clamp(0, self.w as i32 - 1) as usize;
        let y = y.clamp(0, self.h as i32 - 1) as usize;
        (self.px[y * self.w + x] >> 24) as f32 / 255.0
    }

    /// The alpha at a place between pixels; nothing outside.
    fn alpha_at(&self, x: f32, y: f32) -> f32 {
        if x < 0.0 || y < 0.0 || x > self.w as f32 || y > self.h as f32 {
            return 0.0;
        }
        let (x, y) = (x - 0.5, y - 0.5);
        let (xi, yi) = (x.floor(), y.floor());
        let (fx, fy) = (x - xi, y - yi);
        let (xi, yi) = (xi as i32, yi as i32);
        if fx == 0.0 && fy == 0.0 {
            return self.alpha(xi, yi);
        }
        let top = self.alpha(xi, yi) * (1.0 - fx) + self.alpha(xi + 1, yi) * fx;
        let low = self.alpha(xi, yi + 1) * (1.0 - fx) + self.alpha(xi + 1, yi + 1) * fx;
        top * (1.0 - fy) + low * fy
    }
}

pub fn supported(f: &Filter) -> bool {
    matches!(
        f,
        Filter::BlurFilter(_)
            | Filter::GlowFilter(_)
            | Filter::DropShadowFilter(_)
            | Filter::ColorMatrixFilter(_)
            | Filter::BevelFilter(_)
            | Filter::ConvolutionFilter(_)
            | Filter::DisplacementMapFilter(_)
    )
}

/// Applies a filter; `map` gives a displacement map's picture.
pub fn apply(src: Pic, f: &Filter, map: Option<&Pic>) -> Pic {
    match f {
        Filter::BlurFilter(b) => blur(src, b),
        Filter::GlowFilter(g) => {
            let soft = blur_copy(&src, &g.inner_blur_filter());
            glow(src, &soft, g.color, g.strength.to_f32(), (0.0, 0.0), g.is_inner(), g.is_knockout(), g.composite_source())
        }
        Filter::DropShadowFilter(d) => {
            let g = d.inner_glow_filter();
            let soft = blur_copy(&src, &g.inner_blur_filter());
            let (angle, dist) = (d.angle.to_f32(), d.distance.to_f32());
            let off = (-angle.cos() * dist, -angle.sin() * dist);
            glow(src, &soft, g.color, g.strength.to_f32(), off, g.is_inner(), g.is_knockout(), g.composite_source())
        }
        Filter::BevelFilter(b) => bevel(src, b),
        Filter::ColorMatrixFilter(m) => color_matrix(src, &m.matrix),
        Filter::ConvolutionFilter(c) => convolve(src, c),
        Filter::DisplacementMapFilter(d) => match map {
            Some(map) => displace(src, d, map),
            None => src,
        },
        _ => src,
    }
}

fn blur_copy(src: &Pic, f: &BlurFilter) -> Pic {
    blur(Pic { w: src.w, h: src.h, px: src.px.clone() }, f)
}

fn blur(mut src: Pic, f: &BlurFilter) -> Pic {
    if src.px.is_empty() {
        return src;
    }
    let mut out = src.like();
    for _ in 0..f.num_passes() {
        for (size, across) in [(f.blur_x.to_f32(), true), (f.blur_y.to_f32(), false)] {
            let size = size.min(255.0);
            if size <= 1.0 {
                continue;
            }
            box_pass(&src, &mut out, size, across);
            std::mem::swap(&mut src, &mut out);
        }
    }
    src
}

/// One box blur, `size` pixels wide, the outermost pixels counting in part.
fn box_pass(src: &Pic, dst: &mut Pic, size: f32, across: bool) {
    let radius = (size - 1.0) / 2.0;
    let m = radius.ceil() - 1.0;
    let part = ((radius - m) * 255.0).floor() as u32;
    let m = m as isize;
    // sums are kept times 255; dividing goes by a multiplication
    let scale = (f64::from(1u32 << 24) / (f64::from(size) * 255.0) * 256.0) as u64;
    let (lines, len, step, next) = if across { (src.h, src.w, 1, src.w) } else { (src.w, src.h, src.w, 1) };
    let last = len as isize - 1;
    for line in 0..lines {
        let base = line * next;
        let at = |i: isize| src.px[base + i.clamp(0, last) as usize * step].to_le_bytes().map(u32::from);
        let mut sum = [0u32; 4];
        for i in -m..=m {
            let c = at(i);
            for k in 0..4 {
                sum[k] += c[k];
            }
        }
        for i in 0..len as isize {
            let (l, r) = (at(i - m - 1), at(i + m + 1));
            let mut px = [0u8; 4];
            for k in 0..4 {
                let t = u64::from(sum[k] * 255 + (l[k] + r[k]) * part);
                // a touch more, so an even area keeps its colour
                px[k] = ((t * scale + (1 << 24)) >> 32).min(255) as u8;
            }
            dst.px[base + i as usize * step] = u32::from_le_bytes(px);
            let out = at(i - m);
            for k in 0..4 {
                sum[k] = sum[k] + r[k] - out[k];
            }
        }
    }
}

#[expect(clippy::too_many_arguments)]
fn glow(mut src: Pic, soft: &Pic, color: Color, strength: f32, off: (f32, f32), inner: bool, knockout: bool, keep: bool) -> Pic {
    let solid = u32::from_le_bytes([color.r, color.g, color.b, 255]);
    let ca = f32::from(color.a) / 255.0;
    let still = off == (0.0, 0.0);
    for y in 0..src.h {
        for x in 0..src.w {
            let i = y * src.w + x;
            let b = if still {
                (soft.px[i] >> 24) as f32 / 255.0
            } else {
                soft.alpha_at(x as f32 + 0.5 + off.0, y as f32 + 0.5 + off.1)
            };
            let dest = src.px[i];
            let da = dest >> 24;
            let b = if inner { 1.0 - b } else { b };
            let alpha = (ca * (b * strength).clamp(0.0, 1.0) * 255.0 + 0.5) as u32;
            let g = mul_un8(solid, alpha);
            src.px[i] = match (inner, knockout, keep) {
                (true, false, true) => add_sat(mul_un8(g, da), mul_un8(dest, 255 - alpha)),
                (true, _, _) => mul_un8(g, da),
                (false, true, _) => mul_un8(g, 255 - da),
                (false, false, true) => add_sat(mul_un8(g, 255 - da), dest),
                (false, false, false) => g,
            };
        }
    }
    src
}

fn bevel(mut src: Pic, f: &swf::BevelFilter) -> Pic {
    let soft = blur_copy(&src, &f.inner_blur_filter());
    let (angle, dist) = (f.angle.to_f32(), f.distance.to_f32());
    let (ox, oy) = (angle.cos() * dist, angle.sin() * dist);
    let (light, dark) = (premul(f.highlight_color), premul(f.shadow_color));
    let s = f.strength.to_f32();
    for y in 0..src.h {
        for x in 0..src.w {
            let i = y * src.w + x;
            let (cx, cy) = (x as f32 + 0.5, y as f32 + 0.5);
            let l = soft.alpha_at(cx + ox, cy + oy);
            let r = soft.alpha_at(cx - ox, cy - oy);
            let hi = (((l - r) * s).clamp(0.0, 1.0) * 255.0 + 0.5) as u32;
            let lo = (((r - l) * s).clamp(0.0, 1.0) * 255.0 + 0.5) as u32;
            let g = add_sat(mul_un8(light, hi), mul_un8(dark, lo));
            let (ga, dest) = (g >> 24, src.px[i]);
            let da = dest >> 24;
            src.px[i] = match (f.is_on_top(), f.is_inner(), f.is_knockout()) {
                (true, _, true) => g,
                (true, _, false) => add_sat(mul_un8(dest, 255 - ga), g),
                (false, true, true) => mul_un8(g, da),
                (false, true, false) => add_sat(mul_un8(g, da), mul_un8(dest, 255 - ga)),
                (false, false, true) => mul_un8(g, 255 - da),
                (false, false, false) => add_sat(dest, mul_un8(g, 255 - da)),
            };
        }
    }
    src
}

fn color_matrix(mut src: Pic, m: &[f32; 20]) -> Pic {
    let mut last = (0u32, 0u32);
    let mut known = false;
    for p in &mut src.px {
        if known && last.0 == *p {
            *p = last.1;
            continue;
        }
        let c = p.to_le_bytes().map(f32::from);
        let a = c[3];
        let un = |v: f32| if a > 0.0 { v * 255.0 / a } else { 0.0 };
        let s = [un(c[0]), un(c[1]), un(c[2]), a];
        let o = |r: usize| {
            let r = &m[r * 5..r * 5 + 5];
            (r[0] * s[0] + r[1] * s[1] + r[2] * s[2] + r[3] * s[3] + r[4]).clamp(0.0, 255.0)
        };
        let na = (o(3) + 0.5) as u32;
        let rgb = u32::from_le_bytes([(o(0) + 0.5) as u8, (o(1) + 0.5) as u8, (o(2) + 0.5) as u8, 255]);
        last = (*p, mul_un8(rgb, na));
        known = true;
        *p = last.1;
    }
    src
}

fn convolve(src: Pic, f: &swf::ConvolutionFilter) -> Pic {
    let (cols, rows) = (usize::from(f.num_matrix_cols), usize::from(f.num_matrix_rows));
    if cols == 0 || rows == 0 || f.matrix.len() < cols * rows {
        return src;
    }
    let mut out = src.like();
    let div = if f.divisor == 0.0 { 1.0 } else { f.divisor };
    let outside = premul(f.default_color).to_le_bytes().map(f32::from);
    let clamp = f.is_clamped();
    let keep_alpha = f.is_preserve_alpha();
    for y in 0..src.h as i32 {
        for x in 0..src.w as i32 {
            let mut sum = [0f32; 4];
            for r in 0..rows {
                for c in 0..cols {
                    let (sx, sy) = (x + c as i32 - cols as i32 / 2, y + r as i32 - rows as i32 / 2);
                    let inside = sx >= 0 && sy >= 0 && sx < src.w as i32 && sy < src.h as i32;
                    let p = if inside || clamp {
                        let (sx, sy) = (sx.clamp(0, src.w as i32 - 1), sy.clamp(0, src.h as i32 - 1));
                        src.px[sy as usize * src.w + sx as usize].to_le_bytes().map(f32::from)
                    } else {
                        outside
                    };
                    let k = f.matrix[r * cols + c];
                    for i in 0..4 {
                        sum[i] += p[i] * k;
                    }
                }
            }
            let i = y as usize * src.w + x as usize;
            let v = sum.map(|v| (v / div + f.bias).clamp(0.0, 255.0));
            let a = if keep_alpha { (src.px[i] >> 24) as f32 } else { v[3] };
            out.px[i] = u32::from_le_bytes([v[0].min(a) as u8, v[1].min(a) as u8, v[2].min(a) as u8, a as u8]);
        }
    }
    out
}

fn displace(src: Pic, f: &ruffle_render::filters::DisplacementMapFilter, map: &Pic) -> Pic {
    let mut out = src.like();
    let channel = |c: u32, p: u32| -> f32 {
        let i = match DisplacementMapFilterComponent::from_value(c) {
            Some(DisplacementMapFilterComponent::Red) => 0,
            Some(DisplacementMapFilterComponent::Green) => 1,
            Some(DisplacementMapFilterComponent::Blue) => 2,
            Some(DisplacementMapFilterComponent::Alpha) => 3,
            None => return 0.0,
        };
        f32::from(p.to_le_bytes()[i]) / 255.0 - 0.5
    };
    let (w, h) = (src.w as i32, src.h as i32);
    for y in 0..h {
        for x in 0..w {
            let mx = ((x as f32 + 0.5) - f.map_point.0 as f32) / f.viewscale_x;
            let my = ((y as f32 + 0.5) - f.map_point.1 as f32) / f.viewscale_y;
            let here = (y * w + x) as usize;
            let (mut sx, mut sy) = (x, y);
            if mx >= 0.0 && my >= 0.0 && (mx as usize) < map.w && (my as usize) < map.h {
                let p = map.px[my as usize * map.w + mx as usize];
                sx += (channel(f.component_x, p) * f.scale_x * f.viewscale_x).round() as i32;
                sy += (channel(f.component_y, p) * f.scale_y * f.viewscale_y).round() as i32;
            }
            let inside = sx >= 0 && sy >= 0 && sx < w && sy < h;
            out.px[here] = if inside {
                src.px[(sy * w + sx) as usize]
            } else {
                match f.mode {
                    DisplacementMapFilterMode::Clamp => src.px[(sy.clamp(0, h - 1) * w + sx.clamp(0, w - 1)) as usize],
                    DisplacementMapFilterMode::Ignore => src.px[here],
                    DisplacementMapFilterMode::Wrap => src.px[(sy.rem_euclid(h) * w + sx.rem_euclid(w)) as usize],
                    DisplacementMapFilterMode::Color => premul(f.color),
                }
            };
        }
    }
    out
}
