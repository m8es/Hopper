//! From paths to pixels: how much of each pixel a filled path covers, as
//! runs of pixels. The work grows with the outline, not with the area.
//!
//! Each piece of an outline leaves, in the pixels it runs through, how far it
//! went down there (`down`) and how much of the pixel lies left of it
//! (`left`). Adding these up from left to right gives every pixel's coverage.

use crate::raster::Rect;
use tiny_skia::{FillRule, Path, PathSegment, Point, Transform};

/// Pixels in a row that are covered alike. `cov` is never 0.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Run {
    pub x0: i32,
    pub x1: i32,
    pub cov: u8,
}

/// The runs of the rows from `rect.y0` on; `ends[i]` is where row i's end.
#[derive(Default)]
pub struct Runs {
    pub rect: Rect,
    ends: Vec<u32>,
    runs: Vec<Run>,
}

impl Runs {
    pub fn is_empty(&self) -> bool {
        self.runs.is_empty()
    }

    pub fn rows(&self) -> impl Iterator<Item = (i32, &[Run])> {
        let mut from = 0;
        self.ends.iter().enumerate().filter_map(move |(i, end)| {
            let row = &self.runs[from..*end as usize];
            from = *end as usize;
            (!row.is_empty()).then_some((self.rect.y0 + i as i32, row))
        })
    }
}

#[derive(Clone, Copy, Default)]
struct Cell {
    x: i32,
    y: i32,
    down: i32,
    left: i32,
}

/// Works out coverage; kept, so that its memory can be used again.
#[derive(Default)]
pub struct Coverer {
    cells: Vec<Cell>,
    sorted: Vec<Cell>,
    starts: Vec<u32>,
    w: i32,
    h: i32,
}

/// Steps in a pixel, each way.
const ONE: i32 = 256;

impl Coverer {
    /// All of `rect`.
    pub fn all(&mut self, rect: Rect, out: &mut Runs) {
        out.rect = rect;
        out.ends.clear();
        out.runs.clear();
        if !rect.is_empty() {
            out.runs.resize(rect.h() as usize, Run { x0: rect.x0, x1: rect.x1, cov: 255 });
            out.ends.extend(1..=rect.h() as u32);
        }
    }

    /// What `path`, moved by `t`, covers inside `within`.
    pub fn fill(&mut self, path: &Path, rule: FillRule, t: Transform, within: Rect, smooth: bool, out: &mut Runs) {
        out.ends.clear();
        out.runs.clear();
        out.rect = around(path, t).and(&within);
        if out.rect.is_empty() {
            return;
        }
        let r = out.rect;
        self.w = r.w();
        self.h = r.h();
        self.cells.clear();
        self.outline(path, t.post_translate(-r.x0 as f32, -r.y0 as f32));
        self.sort();
        for y in 0..self.h as usize {
            let row = self.starts[y] as usize..self.starts[y + 1] as usize;
            sweep(&self.sorted[row], rule, smooth, r, &mut out.runs);
            out.ends.push(out.runs.len() as u32);
        }
    }

    fn outline(&mut self, path: &Path, t: Transform) {
        let (mut start, mut at) = (Point::zero(), Point::zero());
        let map = |p: Point| {
            let mut p = [p];
            t.map_points(&mut p);
            p[0]
        };
        for s in path.segments() {
            match s {
                PathSegment::MoveTo(p) => {
                    self.line(at, start);
                    start = map(p);
                    at = start;
                }
                PathSegment::LineTo(p) => {
                    let p = map(p);
                    self.line(at, p);
                    at = p;
                }
                PathSegment::QuadTo(c, p) => {
                    let (c, p) = (map(c), map(p));
                    let bend = (at.x - 2.0 * c.x + p.x).hypot(at.y - 2.0 * c.y + p.y);
                    let n = pieces(bend * 0.25);
                    let from = at;
                    for i in 1..n {
                        let f = i as f32 / n as f32;
                        let g = 1.0 - f;
                        let (a, b, d) = (g * g, 2.0 * g * f, f * f);
                        let q = Point::from_xy(a * from.x + b * c.x + d * p.x, a * from.y + b * c.y + d * p.y);
                        self.line(at, q);
                        at = q;
                    }
                    self.line(at, p);
                    at = p;
                }
                PathSegment::CubicTo(c, d, p) => {
                    let (c, d, p) = (map(c), map(d), map(p));
                    let one = (at.x - 2.0 * c.x + d.x).hypot(at.y - 2.0 * c.y + d.y);
                    let two = (c.x - 2.0 * d.x + p.x).hypot(c.y - 2.0 * d.y + p.y);
                    let n = pieces(one.max(two) * 0.75);
                    let from = at;
                    for i in 1..n {
                        let f = i as f32 / n as f32;
                        let g = 1.0 - f;
                        let k = [g * g * g, 3.0 * g * g * f, 3.0 * g * f * f, f * f * f];
                        let q = Point::from_xy(
                            k[0] * from.x + k[1] * c.x + k[2] * d.x + k[3] * p.x,
                            k[0] * from.y + k[1] * c.y + k[2] * d.y + k[3] * p.y,
                        );
                        self.line(at, q);
                        at = q;
                    }
                    self.line(at, p);
                    at = p;
                }
                PathSegment::Close => {
                    self.line(at, start);
                    at = start;
                }
            }
        }
        // a fill is closed even where its outline is not
        self.line(at, start);
    }

    /// Takes the part of a line that matters: what is above, below or right
    /// of the picture covers nothing in it, and what is left of it counts as
    /// if it ran down the picture's left edge.
    fn line(&mut self, a: Point, b: Point) {
        let fix = |v: f32| (v.clamp(-1e6, 1e6) * ONE as f32).round() as i32;
        let (mut x0, mut y0, mut x1, mut y1) = (fix(a.x), fix(a.y), fix(b.x), fix(b.y));
        let (w, h) = (self.w * ONE, self.h * ONE);
        if y0 == y1 || (y0 <= 0 && y1 <= 0) || (y0 >= h && y1 >= h) || (x0 >= w && x1 >= w) {
            return;
        }
        let x_at = |y: i32| x0 + part(x1 - x0, y - y0, y1 - y0);
        let (cx0, cy0) = if (0..=h).contains(&y0) { (x0, y0) } else { (x_at(y0.clamp(0, h)), y0.clamp(0, h)) };
        let (cx1, cy1) = if (0..=h).contains(&y1) { (x1, y1) } else { (x_at(y1.clamp(0, h)), y1.clamp(0, h)) };
        (x0, y0, x1, y1) = (cx0, cy0, cx1, cy1);
        if x0 >= 0 && x1 >= 0 && x0 <= w && x1 <= w {
            return self.inside(x0, y0, x1, y1);
        }
        // cut where it crosses the left and right edges
        let y_at = |x: i32| y0 + part(y1 - y0, x - x0, x1 - x0);
        let mut cuts = [0, w].map(|e| ((x0 < e) != (x1 < e)).then(|| (e, y_at(e))));
        if x0 > x1 {
            cuts.reverse();
        }
        let (mut x, mut y) = (x0, y0);
        for (nx, ny) in cuts.into_iter().flatten().chain([(x1, y1)]) {
            if x <= 0 && nx <= 0 {
                self.inside(0, y, 0, ny);
            } else if x < w || nx < w {
                self.inside(x, y, nx, ny);
            }
            (x, y) = (nx, ny);
        }
    }

    fn inside(&mut self, x0: i32, y0: i32, x1: i32, y1: i32) {
        let (mut x, mut y) = (x0, y0);
        while y != y1 {
            let (row, ny) = step(y, y1);
            let nx = if ny == y1 { x1 } else { x0 + part(x1 - x0, ny - y0, y1 - y0) };
            self.across(row, x, y, nx, ny);
            (x, y) = (nx, ny);
        }
    }

    /// A piece of a line within one row.
    fn across(&mut self, row: i32, x0: i32, y0: i32, x1: i32, y1: i32) {
        if x0 == x1 {
            let cell = x0 >> 8;
            return self.cell(cell, row, y1 - y0, 2 * (x0 - cell * ONE));
        }
        let (mut x, mut y) = (x0, y0);
        while x != x1 {
            let (cell, nx) = step(x, x1);
            let ny = if nx == x1 { y1 } else { y0 + part(y1 - y0, nx - x0, x1 - x0) };
            self.cell(cell, row, ny - y, x + nx - 2 * cell * ONE);
            (x, y) = (nx, ny);
        }
    }

    #[inline(always)]
    fn cell(&mut self, x: i32, y: i32, down: i32, twice_x: i32) {
        if down == 0 || x >= self.w {
            return;
        }
        let left = down * twice_x;
        if let Some(c) = self.cells.last_mut()
            && c.x == x
            && c.y == y
        {
            c.down += down;
            c.left += left;
            return;
        }
        self.cells.push(Cell { x, y, down, left });
    }

    /// By rows, and by x in each row.
    fn sort(&mut self) {
        self.starts.clear();
        self.starts.resize(self.h as usize + 1, 0);
        for c in &self.cells {
            self.starts[c.y as usize] += 1;
        }
        let mut sum = 0;
        for s in &mut self.starts {
            sum += *s;
            *s = sum;
        }
        self.sorted.clear();
        self.sorted.resize(self.cells.len(), Cell::default());
        for c in self.cells.iter().rev() {
            let s = &mut self.starts[c.y as usize];
            *s -= 1;
            self.sorted[*s as usize] = *c;
        }
        for y in 0..self.h as usize {
            self.sorted[self.starts[y] as usize..self.starts[y + 1] as usize].sort_unstable_by_key(|c| c.x);
        }
    }
}

/// a * b / c, with room for the product.
#[inline(always)]
fn part(a: i32, b: i32, c: i32) -> i32 {
    (i64::from(a) * i64::from(b) / i64::from(c)) as i32
}

/// The pixel that a line at `v` going to `to` is in, and where it leaves it.
#[inline(always)]
fn step(v: i32, to: i32) -> (i32, i32) {
    if to > v {
        let c = v >> 8;
        (c, ((c + 1) * ONE).min(to))
    } else {
        let c = (v - 1) >> 8;
        (c, (c * ONE).max(to))
    }
}

/// How many lines to make of a curve that strays this far from one.
fn pieces(stray: f32) -> u32 {
    // within a twelfth of a pixel
    (stray * 12.0).sqrt().ceil().clamp(1.0, 200.0) as u32
}

fn around(path: &Path, t: Transform) -> Rect {
    let b = path.bounds();
    let mut p = [(b.left(), b.top()), (b.right(), b.top()), (b.left(), b.bottom()), (b.right(), b.bottom())].map(Point::from);
    t.map_points(&mut p);
    if p.iter().any(|p| !p.x.is_finite() || !p.y.is_finite()) {
        return Rect::EMPTY;
    }
    let of = |f: fn(f32, f32) -> f32, v: fn(&Point) -> f32| p.iter().map(v).reduce(f).expect("four").clamp(-1e6, 1e6);
    Rect::new(
        of(f32::min, |p| p.x).floor() as i32,
        of(f32::min, |p| p.y).floor() as i32,
        of(f32::max, |p| p.x).ceil() as i32 + 1,
        of(f32::max, |p| p.y).ceil() as i32 + 1,
    )
}

fn sweep(cells: &[Cell], rule: FillRule, smooth: bool, r: Rect, runs: &mut Vec<Run>) {
    let first = runs.len();
    let mut push = |x0: i32, x1: i32, v: i32| {
        let mut a = (v >> 9).abs();
        if rule == FillRule::EvenOdd {
            a &= 511;
            a = a.min(512 - a);
        }
        let cov = if smooth { a.min(255) as u8 } else if a >= 128 { 255 } else { 0 };
        if cov == 0 {
            return;
        }
        if let Some(l) = runs[first..].last_mut()
            && l.x1 == r.x0 + x0
            && l.cov == cov
        {
            l.x1 = r.x0 + x1;
            return;
        }
        runs.push(Run { x0: r.x0 + x0, x1: r.x0 + x1, cov });
    };
    let mut down = 0;
    let mut i = 0;
    while i < cells.len() {
        let x = cells[i].x;
        let mut left = 0;
        while i < cells.len() && cells[i].x == x {
            down += cells[i].down;
            left += cells[i].left;
            i += 1;
        }
        push(x, x + 1, (down << 9) - left);
        let next = cells.get(i).map_or(r.w(), |c| c.x);
        if next > x + 1 && down != 0 {
            push(x + 1, next, down << 9);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use tiny_skia::PathBuilder;

    fn covered(path: &Path, rule: FillRule, t: Transform, within: Rect) -> Vec<Vec<u8>> {
        let mut out = Runs::default();
        Coverer::default().fill(path, rule, t, within, true, &mut out);
        let mut px = vec![vec![0; within.w() as usize]; within.h() as usize];
        for (y, runs) in out.rows() {
            for r in runs {
                px[(y - within.y0) as usize][(r.x0 - within.x0) as usize..(r.x1 - within.x0) as usize].fill(r.cov);
            }
        }
        px
    }

    fn polygon(p: &[(f32, f32)]) -> Path {
        let mut b = PathBuilder::new();
        b.move_to(p[0].0, p[0].1);
        p[1..].iter().for_each(|p| b.line_to(p.0, p.1));
        b.finish().unwrap()
    }

    #[test]
    fn rectangle_between_pixels() {
        let p = polygon(&[(1.5, 1.0), (3.25, 1.0), (3.25, 2.5), (1.5, 2.5)]);
        let px = covered(&p, FillRule::Winding, Transform::identity(), Rect::new(0, 0, 5, 4));
        assert_eq!(px, [[0, 0, 0, 0, 0], [0, 128, 255, 64, 0], [0, 64, 128, 32, 0], [0; 5]]);
    }

    /// Cut anywhere, a shape looks as it does whole.
    #[test]
    fn cut_as_whole() {
        let mut b = PathBuilder::new();
        b.move_to(-20.0, 5.0);
        b.quad_to(30.0, -40.0, 52.5, 14.0);
        b.line_to(12.0, 60.0);
        b.cubic_to(80.0, 10.0, -60.0, 70.0, -9.0, 22.0);
        b.close();
        let p = b.finish().unwrap();
        for rule in [FillRule::Winding, FillRule::EvenOdd] {
            let whole = covered(&p, rule, Transform::identity(), Rect::new(-70, -50, 90, 80));
            let part = covered(&p, rule, Transform::identity(), Rect::new(3, 2, 31, 29));
            for (y, row) in part.iter().enumerate() {
                for (x, c) in row.iter().enumerate() {
                    let w = whole[y + 52][x + 73];
                    assert!(w.abs_diff(*c) <= 2, "{x},{y}: {c}, whole {w}");
                }
            }
        }
    }

    #[test]
    fn holes() {
        let mut b = PathBuilder::new();
        b.push_rect(tiny_skia::Rect::from_xywh(0.0, 0.0, 9.0, 9.0).unwrap());
        b.push_rect(tiny_skia::Rect::from_xywh(3.0, 3.0, 3.0, 3.0).unwrap());
        let p = b.finish().unwrap();
        let r = Rect::new(0, 0, 9, 9);
        assert_eq!(covered(&p, FillRule::EvenOdd, Transform::identity(), r)[4], [255, 255, 255, 0, 0, 0, 255, 255, 255]);
        assert_eq!(covered(&p, FillRule::Winding, Transform::identity(), r)[4], [255; 9]);
    }
}
