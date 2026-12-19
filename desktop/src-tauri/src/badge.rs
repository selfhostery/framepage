//! The tray icon with the bell's count: the app's icon with a badge in its
//! lower right corner, amber with navy figures as the web app's bell has it
//! (1 to 9, then "9+"). The figures are drawn from a 3×5 pixel font, so they
//! stay legible when Windows shows the icon at 16 pixels.

/// The badge's colors: the brand amber (DESIGN.md) and the bell's navy.
const AMBER: [u8; 3] = [0xff, 0xb9, 0x1f];
const NAVY: [u8; 3] = [0x07, 0x1a, 0x33];

/// The figures, 3 columns × 5 rows, one row a byte (the low three bits).
const FONT: [(char, [u8; 5]); 11] = [
    ('0', [0b111, 0b101, 0b101, 0b101, 0b111]),
    ('1', [0b010, 0b110, 0b010, 0b010, 0b111]),
    ('2', [0b111, 0b001, 0b111, 0b100, 0b111]),
    ('3', [0b111, 0b001, 0b111, 0b001, 0b111]),
    ('4', [0b101, 0b101, 0b111, 0b001, 0b001]),
    ('5', [0b111, 0b100, 0b111, 0b001, 0b111]),
    ('6', [0b111, 0b100, 0b111, 0b101, 0b111]),
    ('7', [0b111, 0b001, 0b001, 0b010, 0b010]),
    ('8', [0b111, 0b101, 0b111, 0b101, 0b111]),
    ('9', [0b111, 0b101, 0b111, 0b001, 0b111]),
    ('+', [0b000, 0b010, 0b111, 0b010, 0b000]),
];

/// What the badge says: nothing for 0, the number up to 9, then "9+".
pub fn label(count: u64) -> Option<String> {
    match count {
        0 => None,
        1..=9 => Some(count.to_string()),
        _ => Some("9+".to_owned()),
    }
}

/// The icon (`rgba`, `size`×`size` pixels) with a badge saying `label`.
/// Sizes are worked out on a 16-unit grid: the badge is 9 units tall in the
/// lower right corner, a circle for one figure and a pill for two, with a
/// clear ring of one unit around it.
pub fn draw(rgba: &[u8], size: u32, label: &str) -> Vec<u8> {
    let mut out = rgba.to_vec();
    let unit = size as f32 / 16.0;
    let glyphs: Vec<[u8; 5]> = label
        .chars()
        .filter_map(|c| FONT.iter().find(|(f, _)| *f == c).map(|(_, g)| *g))
        .collect();
    let width = if glyphs.len() > 1 { 13.0 } else { 9.0 };
    let (x0, y0, x1, y1) = ((16.0 - width) * unit, 7.0 * unit, 16.0 * unit, 16.0 * unit);
    let center = ((x0 + x1) / 2.0, (y0 + y1) / 2.0);
    let half = ((x1 - x0) / 2.0, (y1 - y0) / 2.0);
    let radius = half.1;

    // The badge and its ring, smoothed by 4×4 samples a pixel.
    const SAMPLES: u32 = 4;
    for y in 0..size {
        for x in 0..size {
            let (mut inside, mut ring) = (0u32, 0u32);
            for sy in 0..SAMPLES {
                for sx in 0..SAMPLES {
                    let p = (
                        x as f32 + (sx as f32 + 0.5) / SAMPLES as f32,
                        y as f32 + (sy as f32 + 0.5) / SAMPLES as f32,
                    );
                    let d = rounded_box(p, center, half, radius);
                    if d <= 0.0 {
                        inside += 1;
                    } else if d <= unit {
                        ring += 1;
                    }
                }
            }
            let all = (SAMPLES * SAMPLES) as f32;
            let (inside, ring) = (inside as f32 / all, ring as f32 / all);
            if inside == 0.0 && ring == 0.0 {
                continue;
            }
            let i = ((y * size + x) * 4) as usize;
            let alpha = f32::from(out[i + 3]) / 255.0 * (1.0 - inside - ring);
            for c in 0..3 {
                // The icon's own color keeps its share; the badge's is laid over it.
                let own = f32::from(out[i + c]) * alpha;
                let mixed = own + f32::from(AMBER[c]) * inside;
                let total = alpha + inside;
                out[i + c] = if total > 0.0 {
                    (mixed / total).round() as u8
                } else {
                    0
                };
            }
            out[i + 3] = ((alpha + inside) * 255.0).round() as u8;
        }
    }

    // The figures, a whole number of pixels a unit, centred in the badge.
    let px = unit.round().max(1.0) as u32;
    let text_width = (glyphs.len() as u32 * 4).saturating_sub(1) * px;
    let gx = (center.0 - text_width as f32 / 2.0).round() as u32;
    let gy = (center.1 - (5 * px) as f32 / 2.0).round() as u32;
    for (n, glyph) in glyphs.iter().enumerate() {
        for (row, bits) in glyph.iter().enumerate() {
            for col in 0..3u32 {
                if bits & (0b100 >> col) == 0 {
                    continue;
                }
                let left = gx + (n as u32 * 4 + col) * px;
                let top = gy + row as u32 * px;
                for y in top..(top + px).min(size) {
                    for x in left..(left + px).min(size) {
                        let i = ((y * size + x) * 4) as usize;
                        out[i..i + 3].copy_from_slice(&NAVY);
                        out[i + 3] = 255;
                    }
                }
            }
        }
    }
    out
}

/// The signed distance from `p` to a box with rounded corners: negative inside.
fn rounded_box(p: (f32, f32), center: (f32, f32), half: (f32, f32), radius: f32) -> f32 {
    let q = (
        (p.0 - center.0).abs() - (half.0 - radius),
        (p.1 - center.1).abs() - (half.1 - radius),
    );
    let outside = (q.0.max(0.0).powi(2) + q.1.max(0.0).powi(2)).sqrt();
    outside + q.0.max(q.1).min(0.0) - radius
}

#[cfg(test)]
mod tests {
    use super::*;

    const SIZE: u32 = 32;

    /// A plain opaque icon: every pixel the same gray.
    fn icon() -> Vec<u8> {
        [0x80, 0x80, 0x80, 0xff].repeat((SIZE * SIZE) as usize)
    }

    fn pixel(rgba: &[u8], x: u32, y: u32) -> [u8; 4] {
        let i = ((y * SIZE + x) * 4) as usize;
        rgba[i..i + 4].try_into().unwrap()
    }

    #[test]
    fn the_label() {
        assert_eq!(label(0), None);
        assert_eq!(label(1).as_deref(), Some("1"));
        assert_eq!(label(9).as_deref(), Some("9"));
        assert_eq!(label(10).as_deref(), Some("9+"));
        assert_eq!(label(1234).as_deref(), Some("9+"));
    }

    #[test]
    fn a_badge_in_the_lower_right_corner_and_the_rest_untouched() {
        let base = icon();
        let one = draw(&base, SIZE, "1");
        assert_eq!(one.len(), base.len());
        // The upper left stays the icon's.
        assert_eq!(pixel(&one, 4, 4), [0x80, 0x80, 0x80, 0xff]);
        assert_eq!(pixel(&one, 10, 10), [0x80, 0x80, 0x80, 0xff]);
        // Amber inside the circle, beside the figure.
        assert_eq!(pixel(&one, 18, 24), [0xff, 0xb9, 0x1f, 0xff]);
        // A clear ring between the icon and the badge.
        assert_eq!(pixel(&one, 13, 23)[3], 0);
        // Navy figures: the "1" has its foot across the bottom row.
        let navy = [0x07, 0x1a, 0x33, 0xff];
        let feet = (0..SIZE).filter(|&x| pixel(&one, x, 27) == navy).count();
        assert!(
            feet >= 6,
            "{feet} navy pixels in the bottom row of the figure"
        );
    }

    #[test]
    fn two_figures_make_a_wider_pill() {
        let base = icon();
        let one = draw(&base, SIZE, "1");
        let many = draw(&base, SIZE, "9+");
        // The pill reaches further left than the circle.
        assert_eq!(pixel(&one, 9, 23), [0x80, 0x80, 0x80, 0xff]);
        assert_eq!(pixel(&many, 9, 23), [0xff, 0xb9, 0x1f, 0xff]);
        assert_ne!(one, many);
    }

    #[test]
    fn a_transparent_corner_gets_an_opaque_badge() {
        let clear = vec![0u8; (SIZE * SIZE * 4) as usize];
        let one = draw(&clear, SIZE, "1");
        assert_eq!(pixel(&one, 18, 24), [0xff, 0xb9, 0x1f, 0xff]);
        assert_eq!(pixel(&one, 2, 2), [0, 0, 0, 0]);
    }
}
