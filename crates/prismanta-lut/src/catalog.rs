//! Catalog order is stable: a film's alternate scans share its slot, tuning and icon.
//! Indices address the checked-in NLUT pack. Append scans to preserve saved choices.
pub const ORIGINAL: usize = 24;
pub const FEATURED: [usize; 16] = [0, 2, 13, 18, 1, 5, 10, 14, 21, 22, 23, 4, 7, 19, 83, 88];

// The first 24 films have a separate source pack. UI categories are also
// the on-card index codes. Keep processing defaults independent of browsing.
const ORIGINAL_GROUPS: [u8; ORIGINAL] = [
    6, 6, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 3, 3, 3, 3, 3, 4, 4, 4, 6, 6, 6,
];

pub fn film_category(index: usize) -> u8 {
    if index < ORIGINAL {
        return ORIGINAL_GROUPS[index];
    }
    let (pack, process, ..) = STOCKS[index - ORIGINAL];
    match pack {
        281 | 277 | 284 => 6,                       // X-T3 ProNeg, Mono and Sepia
        27 | 120 | 22 | 133 | 299 | 307 | 320 => 7, // Redscale, cross-process and infrared
        _ => process,
    }
}

// (pack index, process group, brand, stock, ISO, alternate pack indices)
pub const STOCKS: &[(usize, u8, &str, &str, &str, &[usize])] = &[
    (
        25,
        1,
        "KODAK",
        "Kodak Portra 160 NC",
        "160",
        &[91, 92, 93, 94],
    ),
    (
        26,
        1,
        "KODAK",
        "Kodak Portra 160 VC",
        "160",
        &[95, 96, 97, 98],
    ),
    (
        99,
        1,
        "KODAK",
        "Kodak Portra 400 NC",
        "400",
        &[100, 101, 102],
    ),
    (
        107,
        1,
        "KODAK",
        "Kodak Portra 400 VC",
        "400",
        &[108, 109, 110],
    ),
    (
        103,
        1,
        "KODAK",
        "Kodak Portra 400 UC",
        "400",
        &[104, 105, 106],
    ),
    (52, 1, "KODAK", "Kodak Portra 800", "800", &[53, 54, 55, 56]),
    (23, 1, "KODAK", "Elite Color 200", "200", &[]),
    (24, 1, "KODAK", "Elite Color 400", "400", &[]),
    (28, 1, "FUJIFILM", "Fuji 160C", "160", &[29, 30, 31]),
    (36, 1, "FUJIFILM", "Fuji 800Z", "800", &[37, 38, 39]),
    (19, 1, "FUJIFILM", "Fuji Reala 100", "100", &[]),
    (71, 1, "FUJIFILM", "Fuji Superia 100", "100", &[72, 73, 74]),
    (17, 1, "FUJIFILM", "Fuji Superia 200", "200", &[]),
    (83, 1, "FUJIFILM", "Fuji Superia 800", "800", &[84, 85, 86]),
    (
        18,
        1,
        "FUJIFILM",
        "Superia HG 1600",
        "1600",
        &[75, 76, 77, 78],
    ),
    (20, 1, "FUJIFILM", "Superia X-TRA 800", "800", &[]),
    (15, 1, "AGFA", "Agfa Ultra 100", "100", &[]),
    (27, 1, "LOMO", "Lomo Redscale 100", "100", &[]),
    (281, 1, "FUJIFILM", "X-T3 ProNeg Hi", "", &[282]),
    (121, 2, "FUJIFILM", "Fuji Velvia 100 Gen", "100", &[324]),
    (117, 2, "FUJIFILM", "Fuji Provia 400F", "400", &[]),
    (118, 2, "FUJIFILM", "Fuji Provia 400X", "400", &[]),
    (113, 2, "FUJIFILM", "Fuji Astia 100F", "100", &[112, 275]),
    (119, 2, "FUJIFILM", "Fuji Sensia 100", "100", &[]),
    (120, 2, "FUJIFILM", "Superia 200 X-Pro", "200", &[]),
    (130, 2, "KODAK", "Kodak Kodachrome 25", "25", &[]),
    (129, 2, "KODAK", "Kodachrome 200", "200", &[]),
    (123, 2, "KODAK", "Kodak E100GX", "100", &[]),
    (124, 2, "KODAK", "Kodak E100VS", "100", &[125]),
    (126, 2, "KODAK", "Elite Chrome 200", "200", &[]),
    (127, 2, "KODAK", "Elite Chrome 400", "400", &[]),
    (128, 2, "KODAK", "ExtraColor 100", "100", &[]),
    (22, 2, "KODAK", "Elite 100 X-Pro", "100", &[]),
    (111, 2, "AGFA", "Agfa Precisa 100", "100", &[325]),
    (133, 2, "LOMO", "X-Pro Slide 200", "200", &[]),
    (317, 3, "KODAK", "Vision3 500T", "500", &[]),
    (147, 3, "KODAK", "Kodak 2393 CL-map", "", &[146, 148]),
    (138, 3, "FUJIFILM", "Fuji 3510 CL-map", "", &[137, 139]),
    (141, 3, "FUJIFILM", "Fuji 3513 CL-map", "", &[140, 142]),
    (300, 4, "KODAK", "Kodak T-Max 100", "100", &[]),
    (302, 4, "KODAK", "Kodak T-Max 400", "400", &[]),
    (
        301,
        4,
        "KODAK",
        "Kodak T-Max 3200 B",
        "3200",
        &[57, 58, 59, 60, 61],
    ),
    (298, 4, "KODAK", "Kodak BW400CN", "400", &[]),
    (299, 4, "KODAK", "Kodak HIE Infrared", "", &[]),
    (290, 4, "ILFORD", "Ilford Delta 100", "100", &[]),
    (292, 4, "ILFORD", "Ilford Delta 400", "400", &[]),
    (
        291,
        4,
        "ILFORD",
        "Ilford Delta 3200 B",
        "3200",
        &[87, 88, 89, 90],
    ),
    (293, 4, "ILFORD", "Ilford FP4 Plus 125", "125", &[]),
    (296, 4, "ILFORD", "Pan F Plus 50", "50", &[]),
    (295, 4, "ILFORD", "Ilford HPS 800", "800", &[]),
    (297, 4, "ILFORD", "Ilford XP2", "400", &[]),
    (
        288,
        4,
        "FUJIFILM",
        "Fuji Neopan 1600 B",
        "1600",
        &[67, 68, 69, 70],
    ),
    (277, 4, "FUJIFILM", "X-T3 Mono", "", &[278, 279, 280]),
    (287, 4, "AGFA", "Agfa APX 25", "25", &[]),
    (286, 4, "AGFA", "Agfa APX 100", "100", &[]),
    (310, 4, "ROLLEI", "Rollei Retro 80S", "80", &[]),
    (309, 4, "ROLLEI", "Retro 100 Tonal", "100", &[]),
    (308, 4, "ROLLEI", "Rollei Ortho 25", "25", &[]),
    (307, 4, "ROLLEI", "Rollei IR 400", "400", &[]),
    (
        114,
        5,
        "FUJIFILM",
        "Fuji FP-100C",
        "",
        &[
            149, 150, 151, 152, 153, 154, 155, 156, 157, 158, 159, 160, 161, 162, 163, 164, 165,
            166, 167, 168,
        ],
    ),
    (
        169,
        5,
        "FUJIFILM",
        "Fuji FP-3000B",
        "",
        &[
            170, 171, 172, 173, 174, 175, 176, 177, 178, 179, 180, 181, 182,
        ],
    ),
    (304, 5, "POLAROID", "Polaroid 664", "", &[]),
    (
        183,
        5,
        "POLAROID",
        "Polaroid 665",
        "",
        &[184, 185, 186, 187, 188, 189, 190, 191],
    ),
    (305, 5, "POLAROID", "Polaroid 667", "", &[]),
    (
        134,
        5,
        "POLAROID",
        "Polaroid 669",
        "",
        &[192, 193, 194, 195, 196, 197, 198, 199, 200, 201],
    ),
    (306, 5, "POLAROID", "Polaroid 672", "", &[]),
    (
        135,
        5,
        "POLAROID",
        "Polaroid 690",
        "",
        &[
            202, 203, 204, 205, 206, 207, 208, 209, 210, 211, 212, 213, 214, 215, 216,
        ],
    ),
    (136, 5, "POLAROID", "Polaroid Polachrome", "", &[]),
    (
        217,
        5,
        "POLAROID",
        "PX-100UV+ Cold",
        "",
        &[218, 219, 220, 221, 222, 223, 224, 225, 226, 227, 228],
    ),
    (
        229,
        5,
        "POLAROID",
        "Polaroid PX-680",
        "",
        &[
            230, 231, 232, 233, 234, 235, 236, 237, 238, 239, 240, 241, 242, 243, 244,
        ],
    ),
    (
        245,
        5,
        "POLAROID",
        "Polaroid PX-70",
        "",
        &[
            246, 247, 248, 249, 250, 251, 252, 253, 254, 255, 256, 257, 258, 259, 260,
        ],
    ),
    (
        261,
        5,
        "POLAROID",
        "TimeZero Exp",
        "",
        &[262, 263, 264, 265, 266, 267, 268, 269, 270],
    ),
    (320, 6, "KODAK", "Aerochrome IR", "", &[]),
    (284, 6, "FUJIFILM", "X-T3 Sepia", "", &[]),
];

/// Subtle starting biases in the camera's temperature/tint steps. Users
/// can zero either axis independently. Neutral and B&W stocks stay at zero.
pub fn film_wb(index: usize) -> (i8, i8) {
    const BASE: [(i8, i8); ORIGINAL] = [
        (1, -1),
        (-1, 0),
        (2, -1),
        (1, -1),
        (1, 0),
        (3, 0),
        (2, 0),
        (-1, 1),
        (-1, 1),
        (1, 0),
        (0, -1),
        (0, 0),
        (2, -1),
        (1, 0),
        (-3, -1),
        (1, 0),
        (1, 0),
        (-1, 0),
        (0, 0),
        (0, 0),
        (0, 0),
        (1, 0),
        (1, -1),
        (0, 0),
    ];
    if index < ORIGINAL {
        return BASE[index];
    }
    let Some(&(_, category, brand, name, _, _)) = STOCKS.get(index - ORIGINAL) else {
        return (0, 0);
    };
    if category == 4 || category == 6 {
        return (0, 0);
    }
    if name.contains("Portra") {
        return (2, -1);
    }
    if name.contains("Tungsten") || name.ends_with('T') {
        return (-2, 0);
    }
    if name.contains("Kodachrome") {
        return (2, -1);
    }
    match (brand, category) {
        ("FUJIFILM", 1) => (-1, 1),
        ("KODAK", 1 | 3) => (1, 0),
        ("AGFA", 1) => (1, -1),
        _ => (0, 0),
    }
}

pub fn scans(index: usize) -> &'static [usize] {
    match index {
        2 => &[49, 50, 51],
        3 => &[45, 46, 47],
        4 => &[323],
        7 => &[33, 34, 35],
        8 => &[80, 81, 82],
        10 => &[285],
        11 => &[115, 283],
        12 => &[132],
        13 => &[143, 145],
        18 => &[271, 272, 273, 274],
        19 => &[303, 63, 64, 65, 66],
        20 => &[40, 41, 42, 43],
        i if i >= ORIGINAL => STOCKS[i - ORIGINAL].5,
        _ => &[],
    }
}

// Grading effects and conversion tables only. Exposure aids and tests aren't looks.
pub const LUTS: &[usize] = &[3, 4, 5, 6, 7, 8, 9, 14, 319, 321, 322];
pub const FEATURED_LUTS: usize = 6;

// Index metadata only. The NLUT group is part of the resource ID.
pub const CUSTOM: u8 = 11;
pub const CONVERSION: u8 = 12;
pub const DAILY: u8 = 13;
pub const CINEMATIC: u8 = 14;
pub const NIGHT: u8 = 15;
pub const CREATIVE: u8 = 16;

pub fn lut_category(pack_index: usize) -> u8 {
    match pack_index {
        5 | 6 => DAILY,
        3 | 4 | 319 => CINEMATIC,
        8 | 322 => NIGHT,
        7 | 9 => CREATIVE,
        14 | 321 => CONVERSION,
        _ => CUSTOM,
    }
}

pub const fn order() -> [usize; ORIGINAL + STOCKS.len()] {
    let mut order = [0; ORIGINAL + STOCKS.len()];
    let mut i = 0;
    while i < FEATURED.len() {
        order[i] = FEATURED[i];
        i += 1;
    }
    let mut candidate = 0;
    while i < order.len() {
        let mut j = 0;
        while j < FEATURED.len() && FEATURED[j] != candidate {
            j += 1;
        }
        if j == FEATURED.len() {
            order[i] = candidate;
            i += 1;
        }
        candidate += 1;
    }
    order
}
