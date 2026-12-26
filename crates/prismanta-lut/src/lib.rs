//! LUT parsing (.cube), 3D LUT trilinear interpolation, 9x9x9 camera table conversion,
//! and Film Simulation preview math for Prismanta Studio.

pub mod catalog;
pub mod import;
pub mod library;
use std::fmt;

pub const CAMERA_LUT_GRID_SIZE: usize = 9;
pub const CAMERA_LUT_ENTRY_COUNT: usize =
    CAMERA_LUT_GRID_SIZE * CAMERA_LUT_GRID_SIZE * CAMERA_LUT_GRID_SIZE;
pub const NLUT_RECORD_SIZE: usize = 2212;
pub const NLUT_TABLE_OFFSET: usize = 24;
pub const NLUT_TABLE_BYTES: usize = CAMERA_LUT_ENTRY_COUNT * 3; // 2187

/// Curated built-in 9×9×9 camera film tables in NLUT format.
/// Includes t3mujinpack, NOVA, the ColorReps GR Positive/Negative conversions
/// and Prismanta's GR monochrome curve. See README for source credits.
pub const BUILTIN_FILMS_NLUT: &[u8] = include_bytes!("../assets/builtin_films.nlut");

/// Full 326-record built-in LUT pack in NLUT format.
/// Derived from t3mujinpack (MIT) and NOVA (frxncyyy/nova, MIT + Commons Clause).
pub const BUILTIN_LUTS_NLUT: &[u8] = include_bytes!("../assets/builtin_luts.nlut");

#[derive(Debug, Clone)]
pub struct NlutRecord {
    pub name: String,
    pub group: u8,
    /// 729 × 3 bytes {Y, Cb, Cr}, each in 0..=63 (6-bit).
    /// Index = (iy * 9 + icb) * 9 + icr.
    pub table_ycbcr6: Vec<u8>,
}

#[inline]
fn lut9_cell(q8: i32) -> (usize, i32) {
    if q8 <= 0 {
        return (0, 0);
    }
    if q8 >= (255 << 8) {
        return (7, 256);
    }
    if q8 >= (224 << 8) {
        let f2 = (q8 - (224 << 8)) / 31;
        return (7, f2.min(256));
    }
    let f = (q8 & ((32 << 8) - 1)) >> 5;
    ((q8 >> 13) as usize, f)
}

#[inline]
fn lut9_q8_to_u8(q8v: i32) -> i32 {
    let c = if q8v <= (56 << 8) {
        (q8v * 4 + 128) >> 8
    } else {
        224 + ((q8v - (56 << 8)) * 31 / 7 + 128) / 256
    };
    c.clamp(0, 255)
}

impl NlutRecord {
    /// Exact camera-matched 9×9×9 YCbCr 6-bit trilinear lookup, returning sRGB `[0..255]`.
    pub fn sample_rgb(&self, rgb: [u8; 3]) -> [f32; 3] {
        let r = rgb[0] as i32;
        let g = rgb[1] as i32;
        let b = rgb[2] as i32;

        // Exact BT.601 full-range RGB -> YCbCr [0..255] matching camera ISP
        let y_in = ((19595 * r + 38470 * g + 7471 * b + 32768) >> 16).clamp(0, 255);
        let cb_in = (128 + ((-11059 * r - 21709 * g + 32768 * b) >> 16)).clamp(0, 255);
        let cr_in = (128 + ((32768 * r - 27439 * g - 5329 * b) >> 16)).clamp(0, 255);

        let (ky, fy) = lut9_cell(y_in << 8);
        let (kb, fb) = lut9_cell(cb_in << 8);
        let (kr, fr) = lut9_cell(cr_in << 8);

        let t = &self.table_ycbcr6;
        let mut out_q8 = [0i32; 3];
        for c in 0..3 {
            let mut acc = 0i32;
            for a in 0..2 {
                let wy = if a != 0 { fy } else { 256 - fy };
                for b_i in 0..2 {
                    let wb = wy * if b_i != 0 { fb } else { 256 - fb };
                    for d in 0..2 {
                        let w = wb * if d != 0 { fr } else { 256 - fr };
                        if w != 0 {
                            let idx = (((ky + a) * 9 + (kb + b_i)) * 9 + (kr + d)) * 3 + c;
                            acc += w * (t[idx] as i32);
                        }
                    }
                }
            }
            out_q8[c] = (acc + (1 << 15)) >> 16;
        }

        let y_out = lut9_q8_to_u8(out_q8[0]);
        let cb_out = lut9_q8_to_u8(out_q8[1]) - 128;
        let cr_out = lut9_q8_to_u8(out_q8[2]) - 128;

        let ro = (y_out + ((91881 * cr_out) >> 16)).clamp(0, 255) as f32;
        let go = (y_out - ((22554 * cb_out + 46802 * cr_out) >> 16)).clamp(0, 255) as f32;
        let bo = (y_out + ((116130 * cb_out) >> 16)).clamp(0, 255) as f32;
        [ro, go, bo]
    }
}

#[derive(Debug, Clone)]
pub struct NlutPack {
    pub records: Vec<NlutRecord>,
}

#[inline]
fn u8_to_lut9_6bit(v: i32) -> u8 {
    let v = v.clamp(0, 255);
    if v <= 224 {
        ((v + 2) / 4).clamp(0, 56) as u8
    } else {
        (56 + ((v - 224) * 7 + 15) / 31).clamp(56, 63) as u8
    }
}

#[inline]
fn sanitize_nlut_name(name: &str, out: &mut [u8]) {
    // Keep up to out.len() - 1 printable ASCII bytes so C readers always see a NUL terminator.
    let max_len = out.len().saturating_sub(1);
    let mut written = 0;
    for b in name.bytes() {
        if written >= max_len {
            break;
        }
        if (0x20..=0x7E).contains(&b) {
            out[written] = b;
            written += 1;
        }
    }
}

impl NlutPack {
    /// Encodes `records` into a binary `NOVALUTS.BIN` / `.nlut` pack (`NLUT` header + 2212-byte records).
    pub fn encode(records: &[NlutRecord]) -> Vec<u8> {
        let count = records.len().min(u16::MAX as usize);
        let mut out = Vec::with_capacity(8 + count * NLUT_RECORD_SIZE);
        out.extend_from_slice(b"NLUT");
        out.extend_from_slice(&(count as u16).to_le_bytes());
        out.extend_from_slice(&(NLUT_RECORD_SIZE as u16).to_le_bytes());

        for rec in &records[..count] {
            let start = out.len();
            out.resize(start + NLUT_RECORD_SIZE, 0);
            let slot = &mut out[start..start + NLUT_RECORD_SIZE];
            sanitize_nlut_name(&rec.name, &mut slot[0..20]);
            slot[20] = rec.group;
            let copy_len = rec.table_ycbcr6.len().min(NLUT_TABLE_BYTES);
            for i in 0..copy_len {
                slot[NLUT_TABLE_OFFSET + i] = rec.table_ycbcr6[i].min(63);
            }
        }
        out
    }

    /// Parses a binary `NOVALUTS.BIN` / `.nlut` pack (`NLUT` header + 2212-byte records).
    pub fn parse(bytes: &[u8]) -> Result<Self, LutError> {
        if bytes.len() < 8 || &bytes[0..4] != b"NLUT" {
            return Err(LutError::InvalidLine {
                line: 0,
                detail: "无效的 NLUT 文件头".to_string(),
            });
        }
        let count = u16::from_le_bytes([bytes[4], bytes[5]]) as usize;
        let rec_size = u16::from_le_bytes([bytes[6], bytes[7]]) as usize;
        if rec_size != NLUT_RECORD_SIZE {
            return Err(LutError::InvalidSize(rec_size));
        }

        let mut records = Vec::with_capacity(count);
        for i in 0..count {
            let off = 8 + i * rec_size;
            if off + rec_size > bytes.len() {
                break;
            }
            let rec = &bytes[off..off + rec_size];
            let name_end = rec[0..20].iter().position(|&b| b == 0).unwrap_or(20);
            let name = String::from_utf8_lossy(&rec[0..name_end])
                .trim()
                .to_string();
            let group = rec[20];
            let table_ycbcr6 =
                rec[NLUT_TABLE_OFFSET..NLUT_TABLE_OFFSET + NLUT_TABLE_BYTES].to_vec();
            records.push(NlutRecord {
                name,
                group,
                table_ycbcr6,
            });
        }
        Ok(Self { records })
    }

    pub fn builtin_films() -> Self {
        Self::parse(BUILTIN_FILMS_NLUT).expect("embedded builtin_films.nlut is valid")
    }

    pub fn builtin_luts() -> Self {
        Self::parse(BUILTIN_LUTS_NLUT).expect("embedded builtin_luts.nlut is valid")
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum LutError {
    MissingSize,
    InvalidSize(usize),
    InvalidLine { line: usize, detail: String },
    EntryCountMismatch { expected: usize, actual: usize },
}

impl fmt::Display for LutError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::MissingSize => write!(f, "缺少 LUT_3D_SIZE 声明"),
            Self::InvalidSize(n) => write!(f, "不支持的 3D LUT 网格尺寸: {n}"),
            Self::InvalidLine { line, detail } => write!(f, "第 {line} 行格式错误: {detail}"),
            Self::EntryCountMismatch { expected, actual } => {
                write!(f, "LUT 数据点数不匹配: 期望 {expected}，实际 {actual}")
            }
        }
    }
}

impl std::error::Error for LutError {}

/// Input color space base for Live LUT on LUMIX G100D.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum LutInputBase {
    Standard,
    VLogL,
}

// Standard picture styles are approximated as sRGB. The V-Log transfer
// follows Panasonic's V-Log/V-Gamut reference, without a gamut conversion.
fn vlog_code(c: u8) -> u8 {
    const CURVE: [u16; 33] = [
        32, 35, 39, 45, 52, 59, 65, 71, 77, 83, 88, 93, 97, 101, 105, 109, 113, 116, 119, 122, 125,
        128, 131, 133, 136, 138, 141, 143, 145, 147, 149, 151, 153,
    ];
    let i = usize::from(c >> 3);
    let t = u16::from(c & 7);
    ((CURVE[i] * (8 - t) + CURVE[i + 1] * t + 4) >> 3) as u8
}

impl LutInputBase {
    fn preview_input(self, rgb: [f32; 3]) -> [f32; 3] {
        match self {
            Self::Standard => rgb,
            Self::VLogL => rgb.map(|v| f32::from(vlog_code((v * 255.).round() as u8)) / 255.),
        }
    }

    pub fn label(self) -> &'static str {
        match self {
            Self::Standard => "标准 (Rec.709 / STD)",
            Self::VLogL => "V-Log L",
        }
    }

    pub fn short_label(self) -> &'static str {
        match self {
            Self::Standard => "标准",
            Self::VLogL => "V-Log L",
        }
    }
}

/// 3D LUT stored in standard Adobe .cube order (Red varies fastest).
#[derive(Debug, Clone)]
pub struct Lut3D {
    pub title: String,
    pub size: usize,
    pub domain_min: [f32; 3],
    pub domain_max: [f32; 3],
    pub data: Vec<[f32; 3]>,
}

impl Lut3D {
    pub fn identity(size: usize) -> Self {
        let size = size.clamp(2, 65);
        let mut data = Vec::with_capacity(size * size * size);
        let denom = (size - 1) as f32;
        for b in 0..size {
            for g in 0..size {
                for r in 0..size {
                    data.push([r as f32 / denom, g as f32 / denom, b as f32 / denom]);
                }
            }
        }
        Self {
            title: format!("Identity {size}³"),
            size,
            domain_min: [0.0, 0.0, 0.0],
            domain_max: [1.0, 1.0, 1.0],
            data,
        }
    }

    /// Creates a synthetic demo 3D LUT (useful for built-in sample LUTs before user imports .cube).
    pub fn from_transform(
        title: impl Into<String>,
        size: usize,
        mut f: impl FnMut([f32; 3]) -> [f32; 3],
    ) -> Self {
        let size = size.clamp(2, 65);
        let mut data = Vec::with_capacity(size * size * size);
        let denom = (size - 1) as f32;
        for b in 0..size {
            for g in 0..size {
                for r in 0..size {
                    let out = f([r as f32 / denom, g as f32 / denom, b as f32 / denom]);
                    data.push([
                        out[0].clamp(0.0, 1.0),
                        out[1].clamp(0.0, 1.0),
                        out[2].clamp(0.0, 1.0),
                    ]);
                }
            }
        }
        Self {
            title: title.into(),
            size,
            domain_min: [0.0, 0.0, 0.0],
            domain_max: [1.0, 1.0, 1.0],
            data,
        }
    }

    /// Parses an Adobe `.cube` 3D LUT file.
    pub fn parse_cube(input: &str) -> Result<Self, LutError> {
        let mut title = String::new();
        let mut size: Option<usize> = None;
        let mut domain_min = [0.0_f32; 3];
        let mut domain_max = [1.0_f32; 3];
        let mut data: Vec<[f32; 3]> = Vec::new();

        for (idx, raw_line) in input.trim_start_matches('\u{feff}').lines().enumerate() {
            let line_no = idx + 1;
            let line = raw_line.split('#').next().unwrap_or("").trim();
            if line.is_empty() {
                continue;
            }

            if let Some(rest) = line.strip_prefix("TITLE") {
                title = rest.trim().trim_matches('"').to_string();
                continue;
            }
            if let Some(rest) = line.strip_prefix("LUT_3D_SIZE") {
                let parsed: usize = rest.trim().parse().map_err(|_| LutError::InvalidLine {
                    line: line_no,
                    detail: "无法解析 LUT_3D_SIZE".to_string(),
                })?;
                if !(2..=129).contains(&parsed) {
                    return Err(LutError::InvalidSize(parsed));
                }
                size = Some(parsed);
                // Grow with actual rows, not an untrusted size declaration.
                continue;
            }
            if let Some(rest) = line.strip_prefix("DOMAIN_MIN") {
                domain_min = parse_triple(rest, line_no)?;
                continue;
            }
            if let Some(rest) = line.strip_prefix("DOMAIN_MAX") {
                domain_max = parse_triple(rest, line_no)?;
                continue;
            }
            // Ignore known non-3D metadata keys cleanly.
            if line.starts_with("LUT_1D_SIZE")
                || line.starts_with("LUT_1D_INPUT_RANGE")
                || line.starts_with("LUT_3D_INPUT_RANGE")
            {
                continue;
            }

            if data.len() >= 129 * 129 * 129 {
                return Err(LutError::InvalidLine {
                    line: line_no,
                    detail: "色表数据超出上限".into(),
                });
            }
            data.push(parse_triple(line, line_no)?);
        }

        let size = size.ok_or(LutError::MissingSize)?;
        let expected = size * size * size;
        if data.len() != expected {
            return Err(LutError::EntryCountMismatch {
                expected,
                actual: data.len(),
            });
        }

        Ok(Self {
            title: if title.is_empty() {
                format!("Custom {size}³")
            } else {
                title
            },
            size,
            domain_min,
            domain_max,
            data,
        })
    }

    #[inline]
    fn at(&self, r: usize, g: usize, b: usize) -> [f32; 3] {
        self.data[r + self.size * (g + self.size * b)]
    }

    /// Trilinear interpolation in `[0.0, 1.0]^3`.
    pub fn sample_trilinear(&self, rgb: [f32; 3]) -> [f32; 3] {
        let n = self.size;
        let max_idx = (n - 1) as f32;

        let norm = |v: f32, lo: f32, hi: f32| -> f32 {
            let span = (hi - lo).max(1e-6);
            ((v - lo) / span).clamp(0.0, 1.0) * max_idx
        };

        let rx = norm(rgb[0], self.domain_min[0], self.domain_max[0]);
        let gx = norm(rgb[1], self.domain_min[1], self.domain_max[1]);
        let bx = norm(rgb[2], self.domain_min[2], self.domain_max[2]);

        let r0 = (rx.floor() as usize).min(n - 1);
        let g0 = (gx.floor() as usize).min(n - 1);
        let b0 = (bx.floor() as usize).min(n - 1);
        let r1 = (r0 + 1).min(n - 1);
        let g1 = (g0 + 1).min(n - 1);
        let b1 = (b0 + 1).min(n - 1);

        let dr = rx - r0 as f32;
        let dg = gx - g0 as f32;
        let db = bx - b0 as f32;

        let c000 = self.at(r0, g0, b0);
        let c100 = self.at(r1, g0, b0);
        let c010 = self.at(r0, g1, b0);
        let c110 = self.at(r1, g1, b0);
        let c001 = self.at(r0, g0, b1);
        let c101 = self.at(r1, g0, b1);
        let c011 = self.at(r0, g1, b1);
        let c111 = self.at(r1, g1, b1);

        let mut out = [0.0_f32; 3];
        for ch in 0..3 {
            let c00 = c000[ch] + (c100[ch] - c000[ch]) * dr;
            let c10 = c010[ch] + (c110[ch] - c010[ch]) * dr;
            let c01 = c001[ch] + (c101[ch] - c001[ch]) * dr;
            let c11 = c011[ch] + (c111[ch] - c011[ch]) * dr;

            let c0 = c00 + (c10 - c00) * dg;
            let c1 = c01 + (c11 - c01) * dg;
            out[ch] = (c0 + (c1 - c0) * db).clamp(0.0, 1.0);
        }
        out
    }

    /// Interpolate along a tetrahedron's four vertices when sampling a
    /// source .cube for the camera. Equal RGB fractions follow the neutral
    /// diagonal without contributions from the six off-axis corners.
    fn sample_tetrahedral(&self, rgb: [f32; 3]) -> [f32; 3] {
        let last = self.size - 1;
        let mut pos = [0; 3];
        let mut frac = [0.; 3];
        for i in 0..3 {
            let span = (self.domain_max[i] - self.domain_min[i]).max(1e-6);
            let x = ((rgb[i] - self.domain_min[i]) / span).clamp(0., 1.) * last as f32;
            pos[i] = (x as usize).min(last);
            frac[i] = x - pos[i] as f32;
        }
        let mut axes = [0, 1, 2];
        axes.sort_unstable_by(|&a, &b| frac[b].total_cmp(&frac[a]));
        let mut prev = self.at(pos[0], pos[1], pos[2]);
        let mut out = prev;
        for i in axes {
            pos[i] = (pos[i] + 1).min(last);
            let next = self.at(pos[0], pos[1], pos[2]);
            for ch in 0..3 {
                out[ch] += frac[i] * (next[ch] - prev[ch]);
            }
            prev = next;
        }
        out.map(|v| v.clamp(0., 1.))
    }

    /// Resamples this 3D LUT to another cube size (e.g., `CAMERA_LUT_GRID_SIZE` = 9).
    pub fn resample(&self, new_size: usize) -> Self {
        Self::from_transform(self.title.clone(), new_size, |rgb| {
            self.sample_trilinear(rgb)
        })
    }

    /// Converts this RGB 3D LUT into a camera-native 9×9×9 YCbCr 6-bit [`NlutRecord`].
    pub fn to_nlut_record(&self, name: &str, group: u8) -> NlutRecord {
        self.to_nlut_record_with_base(name, group, LutInputBase::Standard)
    }

    pub fn to_nlut_record_with_base(
        &self,
        name: &str,
        group: u8,
        base: LutInputBase,
    ) -> NlutRecord {
        self.to_nlut_with_strength(name, group, base, 100.0)
    }

    pub fn to_nlut_with_strength(
        &self,
        name: &str,
        group: u8,
        base: LutInputBase,
        strength: f32,
    ) -> NlutRecord {
        let k = strength.clamp(0., 100.) / 100.;
        Self::sample_nlut_grid(name, group, |rgb| {
            let out = self.sample_tetrahedral(base.preview_input(rgb));
            if k == 1. {
                return out;
            }
            std::array::from_fn(|i| rgb[i] + (out[i] - rgb[i]) * k)
        })
    }

    fn sample_nlut_grid(name: &str, group: u8, grade: impl Fn([f32; 3]) -> [f32; 3]) -> NlutRecord {
        const NODES: [i32; CAMERA_LUT_GRID_SIZE] = [0, 32, 64, 96, 128, 160, 192, 224, 255];
        let mut table_ycbcr6 = Vec::with_capacity(NLUT_TABLE_BYTES);

        for &y in &NODES {
            for &cb_u8 in &NODES {
                let cb = cb_u8 - 128;
                for &cr_u8 in &NODES {
                    let cr = cr_u8 - 128;

                    // BT.601 full-range YCbCr -> RGB [0.0..1.0]
                    let r_in = (y + ((91881 * cr) >> 16)).clamp(0, 255) as f32 / 255.0;
                    let g_in = (y - ((22554 * cb + 46802 * cr) >> 16)).clamp(0, 255) as f32 / 255.0;
                    let b_in = (y + ((116130 * cb) >> 16)).clamp(0, 255) as f32 / 255.0;

                    let out = grade([r_in, g_in, b_in]);
                    let ro = (out[0].clamp(0.0, 1.0) * 255.0).round() as i32;
                    let go = (out[1].clamp(0.0, 1.0) * 255.0).round() as i32;
                    let bo = (out[2].clamp(0.0, 1.0) * 255.0).round() as i32;

                    // Exact BT.601 full-range RGB -> YCbCr [0..255] matching camera ISP
                    let y_out = ((19595 * ro + 38470 * go + 7471 * bo + 32768) >> 16).clamp(0, 255);
                    let cb_out =
                        (128 + ((-11059 * ro - 21709 * go + 32768 * bo) >> 16)).clamp(0, 255);
                    let cr_out =
                        (128 + ((32768 * ro - 27439 * go - 5329 * bo) >> 16)).clamp(0, 255);

                    table_ycbcr6.push(u8_to_lut9_6bit(y_out));
                    table_ycbcr6.push(u8_to_lut9_6bit(cb_out));
                    table_ycbcr6.push(u8_to_lut9_6bit(cr_out));
                }
            }
        }

        NlutRecord {
            name: name.to_string(),
            group,
            table_ycbcr6,
        }
    }

    /// Packs this LUT into a `9×9×9` RGB8 buffer (`2,187` bytes) for G100D hardware tables.
    pub fn to_packed_9x9x9_rgb8(&self) -> Vec<u8> {
        let lut9 = if self.size == CAMERA_LUT_GRID_SIZE {
            self.clone()
        } else {
            self.resample(CAMERA_LUT_GRID_SIZE)
        };
        let mut out = Vec::with_capacity(CAMERA_LUT_ENTRY_COUNT * 3);
        for rgb in lut9.data {
            out.push((rgb[0].clamp(0.0, 1.0) * 255.0).round() as u8);
            out.push((rgb[1].clamp(0.0, 1.0) * 255.0).round() as u8);
            out.push((rgb[2].clamp(0.0, 1.0) * 255.0).round() as u8);
        }
        out
    }
}

fn parse_triple(s: &str, line: usize) -> Result<[f32; 3], LutError> {
    let mut parts = s.split_whitespace();
    let mut vals = [0.0_f32; 3];
    for v in &mut vals {
        let tok = parts.next().ok_or_else(|| LutError::InvalidLine {
            line,
            detail: "RGB 三元组不足 3 个数值".to_string(),
        })?;
        *v = tok.parse().map_err(|_| LutError::InvalidLine {
            line,
            detail: format!("无效浮点数: {tok}"),
        })?;
    }
    Ok(vals)
}

/// Discrete JPEG grain levels supported on LUMIX G100D.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum GrainLevel {
    Off,
    Low,
    Standard,
    High,
}

impl GrainLevel {
    pub const ALL: [Self; 4] = [Self::Off, Self::Low, Self::Standard, Self::High];

    pub fn index(self) -> usize {
        match self {
            Self::Off => 0,
            Self::Low => 1,
            Self::Standard => 2,
            Self::High => 3,
        }
    }

    pub fn from_index(idx: usize) -> Self {
        Self::ALL.get(idx).copied().unwrap_or(Self::Off)
    }

    pub fn label(self) -> &'static str {
        match self {
            Self::Off => "关闭",
            Self::Low => "低",
            Self::Standard => "标准",
            Self::High => "强",
        }
    }
}

/// Color science parameters for a built-in camera Film Simulation.
#[derive(Debug, Clone, Copy)]
pub struct FilmColorProfile {
    pub lift: [f32; 3],
    pub gain: [f32; 3],
    pub saturation: f32,
    pub contrast: f32,
    pub warmth: f32,
    pub tint: f32,
    pub monochrome: bool,
}

/// Two signed 3-bit tones and two 2-bit still effects. Zero is neutral.
#[derive(Debug, Default, Clone, Copy, PartialEq, Eq)]
pub struct PhotoTune {
    pub shadows: i8,
    pub highlights: i8,
    pub diffusion: u8,
    pub halation: u8,
}

impl PhotoTune {
    pub fn pack(self) -> u16 {
        let tone = |v: i8| u16::from(v.clamp(-3, 3) as u8 & 7);
        tone(self.shadows)
            | (tone(self.highlights) << 3)
            | (u16::from(self.diffusion.min(3)) << 6)
            | (u16::from(self.halation.min(3)) << 8)
    }
    pub fn unpack(bits: u16) -> Option<Self> {
        let tone = |v: u16| ((v as u8 & 7) as i8 ^ 4) - 4;
        let shadows = tone(bits);
        let highlights = tone(bits >> 3);
        (bits < 1024 && shadows != -4 && highlights != -4).then_some(Self {
            shadows,
            highlights,
            diffusion: ((bits >> 6) & 3) as u8,
            halation: (bits >> 8) as u8,
        })
    }

    fn tone(self, rgb: [i32; 3]) -> [i32; 3] {
        let y = (77 * rgb[0] + 150 * rgb[1] + 29 * rgb[2] + 128) >> 8;
        let distance = (y - 128).abs();
        let amount = if y < 128 {
            self.shadows
        } else {
            self.highlights
        };
        let delta = i32::from(amount) * distance * (128 - distance) / 512;
        rgb.map(|c| (c + delta).clamp(0, 255))
    }
}

/// NLUT group 11 with the high bit set stores a custom LUT in its native log domain.
pub const LOG_CUSTOM: u8 = 0x8b;

/// Optional per-slot fine-tuning parameters matching LUMIX G100D hardware controls.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct FilmTuneParams {
    /// 0..=100 in 5% steps on camera.
    pub strength: f32,
    /// Warm/Cool WB bias: -12..=+12.
    pub wb_warm: f32,
    /// Green/Magenta WB bias: -12..=+12.
    pub wb_tint: f32,
    /// Contrast tweak: -20..=+20.
    pub contrast: f32,
    /// Applied only by the camera’s still JPEG processor.
    pub grain: GrainLevel,
    pub photo: PhotoTune,
}

impl Default for FilmTuneParams {
    fn default() -> Self {
        Self {
            strength: 90.0,
            wb_warm: 0.0,
            wb_tint: 0.0,
            contrast: 0.0,
            grain: GrainLevel::Low,
            photo: PhotoTune::default(),
        }
    }
}

impl NlutRecord {
    /// Mirror prismanta_output_table. The camera adjusts the 729 nodes before
    /// interpolation. JPEG grain is spatial and never baked into this table.
    pub fn with_tuning(&self, params: FilmTuneParams) -> Self {
        let strength = params.strength.round().clamp(0., 100.) as i32;
        let warm = params.wb_warm.round().clamp(-12., 12.) as i32;
        let tint = params.wb_tint.round().clamp(-12., 12.) as i32;
        let contrast = params.contrast.round().clamp(-20., 20.) as i32;
        let log = self.group == LOG_CUSTOM;
        if strength == 100
            && warm == 0
            && tint == 0
            && contrast == 0
            && params.photo.shadows == 0
            && params.photo.highlights == 0
            && !log
        {
            return self.clone();
        }
        Lut3D::sample_nlut_grid(&self.name, self.group, |rgb| {
            if strength == 0 {
                return rgb;
            }
            let input = rgb.map(|v| (v * 255.).round() as i32);
            let [r, g, b] = input;
            let balanced = [
                (r * 2 + 3 * warm) / 2,
                (g * 100 + 77 * tint) / 100,
                (b * 40 - 51 * warm) / 40,
            ]
            .map(|v| v.clamp(0, 255) as u8);
            let graded = self.sample_rgb(if log {
                balanced.map(|c| vlog_code(c))
            } else {
                balanced
            });
            let adjusted = std::array::from_fn(|i| {
                let mixed = (input[i] - 128) * 100 + (graded[i] as i32 - input[i]) * strength;
                let adjusted = (mixed * (50 + contrast) + 128 * 5000 + 2500) / 5000;
                adjusted.clamp(0, 255)
            });
            params.photo.tone(adjusted).map(|c| c as f32 / 255.)
        })
    }
}

/// Converts an RGB8 buffer directly to BGRA8 (GPUI `RenderImage` format).
pub fn rgb_to_bgra(src_rgb: &[u8], dst_bgra: &mut [u8]) {
    let pixel_count = (src_rgb.len() / 3).min(dst_bgra.len() / 4);
    for i in 0..pixel_count {
        let s = i * 3;
        let d = i * 4;
        dst_bgra[d] = src_rgb[s + 2];
        dst_bgra[d + 1] = src_rgb[s + 1];
        dst_bgra[d + 2] = src_rgb[s];
        dst_bgra[d + 3] = 255;
    }
}

/// Applies a real camera 9×9×9 YCbCr NLUT record + optional fine-tune parameters onto BGRA8.
/// If `split_ratio` is `Some(r)` (`0.0..=1.0`), columns left of `r * width` remain original.
pub fn apply_nlut_film_to_bgra(
    src_rgb: &[u8],
    width: u32,
    record: &NlutRecord,
    params: &FilmTuneParams,
    split_ratio: Option<f32>,
    dst_bgra: &mut [u8],
) {
    let w = width.max(1) as usize;
    let pixel_count = (src_rgb.len() / 3).min(dst_bgra.len() / 4);
    let split_x = split_ratio.map(|r| (r.clamp(0.0, 1.0) * w as f32).round() as usize);
    // Strength zero bypasses the ISP stage, including contrast and white balance.
    if params.strength.round() <= 0. {
        rgb_to_bgra(src_rgb, dst_bgra);
        return;
    }
    let tuned = record.with_tuning(*params);

    for i in 0..pixel_count {
        let s = i * 3;
        let d = i * 4;
        if let Some(sx) = split_x {
            let x = i % w;
            if x < sx {
                dst_bgra[d] = src_rgb[s + 2];
                dst_bgra[d + 1] = src_rgb[s + 1];
                dst_bgra[d + 2] = src_rgb[s];
                dst_bgra[d + 3] = 255;
                continue;
            }
        }
        let [r, g, b] = tuned.sample_rgb([src_rgb[s], src_rgb[s + 1], src_rgb[s + 2]]);
        dst_bgra[d] = b as u8;
        dst_bgra[d + 1] = g as u8;
        dst_bgra[d + 2] = r as u8;
        dst_bgra[d + 3] = 255;
    }
}

/// Applies a camera Film Simulation + optional fine-tune parameters onto a BGRA8 buffer.
pub fn apply_film_to_bgra(
    src_rgb: &[u8],
    width: u32,
    height: u32,
    profile: &FilmColorProfile,
    params: &FilmTuneParams,
    dst_bgra: &mut [u8],
) {
    let w = width as usize;
    let h = height as usize;
    let pixel_count = (w * h).min(src_rgb.len() / 3).min(dst_bgra.len() / 4);

    let k = (params.strength / 100.0).clamp(0.0, 1.0);
    let contrast_k = (profile.contrast + params.contrast / 50.0).max(0.4);
    let warm = profile.warmth + params.wb_warm * 1.5;
    let tint = profile.tint + params.wb_tint * 1.1;

    for i in 0..pixel_count {
        let s = i * 3;
        let d = i * 4;
        let or = src_rgb[s] as f32;
        let og = src_rgb[s + 1] as f32;
        let ob = src_rgb[s + 2] as f32;

        let mut r = or * profile.gain[0] + profile.lift[0] + warm;
        let mut g = og * profile.gain[1] + profile.lift[1] + tint * 0.7;
        let mut b = ob * profile.gain[2] + profile.lift[2] - warm * 0.85;

        let lum = 0.299 * r + 0.587 * g + 0.114 * b;
        let sat = if profile.monochrome {
            0.0
        } else {
            profile.saturation
        };
        r = lum + (r - lum) * sat;
        g = lum + (g - lum) * sat;
        b = lum + (b - lum) * sat;

        r = (r - 128.0) * contrast_k + 128.0;
        g = (g - 128.0) * contrast_k + 128.0;
        b = (b - 128.0) * contrast_k + 128.0;

        r = or + (r - or) * k;
        g = og + (g - og) * k;
        b = ob + (b - ob) * k;

        dst_bgra[d] = b.round().clamp(0.0, 255.0) as u8;
        dst_bgra[d + 1] = g.round().clamp(0.0, 255.0) as u8;
        dst_bgra[d + 2] = r.round().clamp(0.0, 255.0) as u8;
        dst_bgra[d + 3] = 255;
    }
}

/// Applies a 3D `.cube` LUT onto an RGB8 photo and outputs BGRA8 for GPUI `RenderImage`.
pub fn apply_lut_to_bgra(
    src_rgb: &[u8],
    width: u32,
    lut: &Lut3D,
    strength: f32,
    input_base: LutInputBase,
    simulate_9x9: bool,
    split_ratio: Option<f32>,
    dst_bgra: &mut [u8],
) {
    let lut_ref;
    let active_lut = if simulate_9x9 && lut.size != CAMERA_LUT_GRID_SIZE {
        lut_ref = lut.resample(CAMERA_LUT_GRID_SIZE);
        &lut_ref
    } else {
        lut
    };

    let w = width.max(1) as usize;
    let split_x = split_ratio.map(|r| (r.clamp(0.0, 1.0) * w as f32).round() as usize);
    let k = (strength / 100.0).clamp(0.0, 1.0);
    let pixel_count = (src_rgb.len() / 3).min(dst_bgra.len() / 4);

    for i in 0..pixel_count {
        let s = i * 3;
        let d = i * 4;
        if let Some(sx) = split_x {
            let x = i % w;
            if x < sx {
                dst_bgra[d] = src_rgb[s + 2];
                dst_bgra[d + 1] = src_rgb[s + 1];
                dst_bgra[d + 2] = src_rgb[s];
                dst_bgra[d + 3] = 255;
                continue;
            }
        }
        let or = src_rgb[s] as f32 / 255.0;
        let og = src_rgb[s + 1] as f32 / 255.0;
        let ob = src_rgb[s + 2] as f32 / 255.0;

        // Match the camera input transform.
        let sample_in = input_base.preview_input([or, og, ob]);

        let graded = active_lut.sample_trilinear(sample_in);
        let r = (or + (graded[0] - or) * k).clamp(0.0, 1.0);
        let g = (og + (graded[1] - og) * k).clamp(0.0, 1.0);
        let b = (ob + (graded[2] - ob) * k).clamp(0.0, 1.0);

        dst_bgra[d] = (b * 255.0).round() as u8;
        dst_bgra[d + 1] = (g * 255.0).round() as u8;
        dst_bgra[d + 2] = (r * 255.0).round() as u8;
        dst_bgra[d + 3] = 255;
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn photo_tone_preserves_endpoints_and_midpoint() {
        let tune = PhotoTune {
            shadows: 3,
            highlights: -3,
            ..Default::default()
        };
        assert_eq!(tune.tone([0; 3]), [0; 3]);
        assert_eq!(tune.tone([64; 3]), [88; 3]);
        assert_eq!(tune.tone([128; 3]), [128; 3]);
        assert_eq!(tune.tone([192; 3]), [168; 3]);
        assert_eq!(tune.tone([255; 3]), [255; 3]);
        for bits in 0..1024 {
            let valid = bits & 7 != 4 && bits >> 3 & 7 != 4;
            assert_eq!(
                PhotoTune::unpack(bits).map(PhotoTune::pack),
                valid.then_some(bits)
            );
        }
        assert_eq!(PhotoTune::unpack(1024), None);
    }

    #[test]
    fn source_sampling_preserves_neutrals_and_honours_domains() {
        let lut = Lut3D::from_transform("cross", 2, |[r, g, b]| [r * g, g * b, b * r]);
        assert_eq!(lut.sample_tetrahedral([0.5; 3]), [0.5; 3]);
        let mut identity = Lut3D::identity(4);
        identity.domain_min = [-1.; 3];
        for input in [[-1., 0., 1.], [1., -1., 0.], [0., 1., -1.]] {
            assert_eq!(
                identity.sample_tetrahedral(input),
                input.map(|v| (v + 1.) * 0.5)
            );
        }
    }

    #[test]
    fn custom_log_input_uses_the_camera_curve() {
        let record = Lut3D::identity(9).to_nlut_record("Log", LOG_CUSTOM);
        let tuned = record.with_tuning(FilmTuneParams {
            strength: 100.,
            ..Default::default()
        });
        for v in [0, 64, 128, 192, 255] {
            let rgb = tuned.sample_rgb([v; 3]);
            assert!(
                rgb.iter()
                    .all(|&c| (c as i32 - i32::from(vlog_code(v))).abs() < 10)
            );
        }
        assert!(vlog_code(0) == 32 && vlog_code(255) == 153);
    }

    #[test]
    fn camera_jpeg_grain_does_not_change_live_preview() {
        let film = NlutPack::builtin_films().records.remove(0);
        let mut pixel = [0; 4];
        let render = |grain, dst: &mut [u8]| {
            apply_nlut_film_to_bgra(
                &[110, 148, 170],
                1,
                &film,
                &FilmTuneParams {
                    grain,
                    ..Default::default()
                },
                None,
                dst,
            )
        };
        render(GrainLevel::Off, &mut pixel);
        for level in GrainLevel::ALL {
            let mut preview = [0; 4];
            render(level, &mut preview);
            assert_eq!(pixel, preview);
        }
    }

    #[test]
    fn identity_lut_roundtrip() {
        let lut = Lut3D::identity(17);
        let sample = lut.sample_trilinear([0.25, 0.5, 0.75]);
        assert!((sample[0] - 0.25).abs() < 1e-4);
        assert!((sample[1] - 0.5).abs() < 1e-4);
        assert!((sample[2] - 0.75).abs() < 1e-4);
    }

    #[test]
    fn parse_cube_2x2x2_and_resample_to_9x9x9() {
        let cube = "\
# Sample cube
TITLE \"Warm Test\"
LUT_3D_SIZE 2
DOMAIN_MIN 0.0 0.0 0.0
DOMAIN_MAX 1.0 1.0 1.0
0.0 0.0 0.0
1.0 0.0 0.0
0.0 1.0 0.0
1.0 1.0 0.0
0.0 0.0 1.0
1.0 0.0 1.0
0.0 1.0 1.0
1.0 1.0 1.0
";
        let lut = Lut3D::parse_cube(cube).expect("valid cube");
        assert_eq!(lut.title, "Warm Test");
        assert_eq!(lut.size, 2);

        let packed = lut.to_packed_9x9x9_rgb8();
        assert_eq!(packed.len(), CAMERA_LUT_ENTRY_COUNT * 3);
        assert_eq!(&packed[0..3], &[0, 0, 0]);
        assert_eq!(&packed[packed.len() - 3..], &[255, 255, 255]);
    }

    #[test]
    fn apply_lut_outputs_bgra_channel_order() {
        let lut = Lut3D::identity(9);
        let src = [200u8, 100u8, 40u8];
        let mut dst = [0u8; 4];
        apply_lut_to_bgra(
            &src,
            1,
            &lut,
            100.0,
            LutInputBase::Standard,
            false,
            None,
            &mut dst,
        );
        assert_eq!(dst, [40, 100, 200, 255]);
    }

    #[test]
    fn builtin_nlut_pack_identity_is_exact() {
        let luts = NlutPack::builtin_luts();
        assert_eq!(luts.records.len(), 326);
        // Record 0 is "Identity (test)": must map neutral & colors back to themselves!
        let id = &luts.records[0];
        assert!(id.name.starts_with("Identity"));
        let gray = id.sample_rgb([128, 128, 128]);
        assert!((gray[0] - 128.0).abs() <= 2.0, "gray={gray:?}");
        assert!((gray[1] - 128.0).abs() <= 2.0, "gray={gray:?}");
        assert!((gray[2] - 128.0).abs() <= 2.0, "gray={gray:?}");
        let warm = id.sample_rgb([210, 140, 80]);
        assert!((warm[0] - 210.0).abs() <= 3.0, "warm={warm:?}");
        assert!((warm[1] - 140.0).abs() <= 3.0, "warm={warm:?}");
        assert!((warm[2] - 80.0).abs() <= 3.0, "warm={warm:?}");

        let films = NlutPack::builtin_films();
        assert_eq!(films.records.len(), catalog::ORIGINAL);
        assert_eq!(films.records[0].name, "Classic Neg");
    }

    #[test]
    fn cube_to_nlut_record_and_encode_roundtrip() {
        let id_lut = Lut3D::identity(17);
        let rec = id_lut.to_nlut_record("Custom Identity Name Too Long", 11);
        assert_eq!(rec.table_ycbcr6.len(), NLUT_TABLE_BYTES);
        assert!(rec.table_ycbcr6.iter().all(|&v| v <= 63));

        let gray = rec.sample_rgb([128, 128, 128]);
        assert!((gray[0] - 128.0).abs() <= 2.0, "gray={gray:?}");
        assert!((gray[1] - 128.0).abs() <= 2.0, "gray={gray:?}");
        assert!((gray[2] - 128.0).abs() <= 2.0, "gray={gray:?}");

        let color = rec.sample_rgb([200, 120, 70]);
        assert!((color[0] - 200.0).abs() <= 4.0, "color={color:?}");
        assert!((color[1] - 120.0).abs() <= 4.0, "color={color:?}");
        assert!((color[2] - 70.0).abs() <= 4.0, "color={color:?}");

        let encoded = NlutPack::encode(&[rec.clone()]);
        assert_eq!(encoded.len(), 8 + NLUT_RECORD_SIZE);
        assert_eq!(&encoded[0..4], b"NLUT");
        assert_eq!(u16::from_le_bytes([encoded[4], encoded[5]]), 1);
        assert_eq!(
            u16::from_le_bytes([encoded[6], encoded[7]]),
            NLUT_RECORD_SIZE as u16
        );
        // Byte 21..24 and trailing byte 2211 must be zero.
        assert_eq!(&encoded[8 + 21..8 + 24], &[0, 0, 0]);
        assert_eq!(encoded[8 + 2211], 0);
        // Byte 19 of name field is NUL terminator.
        assert_eq!(encoded[8 + 19], 0);

        let parsed = NlutPack::parse(&encoded).expect("valid encoded pack");
        assert_eq!(parsed.records.len(), 1);
        assert_eq!(parsed.records[0].name, "Custom Identity Nam");
        assert_eq!(parsed.records[0].group, 11);
        assert_eq!(parsed.records[0].table_ycbcr6, rec.table_ycbcr6);
    }
}
