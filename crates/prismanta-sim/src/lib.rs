//! Safe Rust wrapper around the camera simulator C ABI DLL (960x640 RGBA framebuffer).
//!
//! All `unsafe` FFI calls are strictly isolated inside this module.

use std::ffi::{CString, c_char, c_int};
use std::fmt;
use std::io::Read;
use std::path::{Path, PathBuf};

use libloading::Library;
pub mod card;
pub mod ui;

pub const SIM_WIDTH: usize = 960;
pub const SIM_HEIGHT: usize = 640;
pub const SIM_RGBA_BYTES: usize = SIM_WIDTH * SIM_HEIGHT * 4;
const BUILTIN_FILMS: &[u8] = include_bytes!("../../prismanta-lut/assets/builtin_films.nlut");
const MAX_PACK_BYTES: u64 = 4 * 1024 * 1024;

/// Preview JPEG diffusion and halation using the firmware's highlight mask.
pub fn preview_texture(bgra: &mut [u8], w: u32, h: u32, tune: prismanta_lut::PhotoTune) {
    if (tune.diffusion | tune.halation) == 0
        || w == 0
        || h == 0
        || w > 6144
        || h > 4608
        || bgra.len() != (w * h * 4) as usize
    {
        return;
    }
    unsafe extern "C" {
        fn pm_preview_texture(
            bgra: *mut u8,
            width: u32,
            height: u32,
            diffusion: u32,
            halation: u32,
            scratch: *mut u8,
            bytes: usize,
        );
    }
    let area = (w.next_multiple_of(2) * h.next_multiple_of(2)) as usize;
    let mut scratch = vec![0u8; 2 * area + 96 * 65];
    // SAFETY: exact BGRA extent above. C checks the available scratch space
    // before using it for two rounded planes and the fixed-size grid.
    unsafe {
        pm_preview_texture(
            bgra.as_mut_ptr(),
            w,
            h,
            tune.diffusion.into(),
            tune.halation.into(),
            scratch.as_mut_ptr(),
            scratch.len(),
        );
    }
}

pub const CANISTER_WIDTH: u32 = 172;
pub const CANISTER_HEIGHT: u32 = 196;

unsafe extern "C" {
    fn pm_film_draw(
        record: *const c_char,
        rgba: *mut u8,
        width: c_int,
        height: c_int,
        x: c_int,
        y: c_int,
        large: c_int,
    ) -> c_int;
}

/// Render the original film label by NLUT name. No DLL or camera is needed.
fn render_canister(record: &str) -> Option<Vec<u8>> {
    static RENDERER: std::sync::Mutex<()> = std::sync::Mutex::new(());
    let name = CString::new(record).ok()?;
    let mut pixels = vec![0u8; (CANISTER_WIDTH * CANISTER_HEIGHT * 4) as usize];
    let result = {
        let _guard = RENDERER.lock().ok()?;
        // SAFETY: serialized access to the C renderer's fixed workspace. The name
        // and full-size output are live throughout the call and are not retained.
        unsafe {
            pm_film_draw(
                name.as_ptr(),
                pixels.as_mut_ptr(),
                CANISTER_WIDTH as c_int,
                CANISTER_HEIGHT as c_int,
                0,
                0,
                1,
            )
        }
    };
    if result != 1 {
        return None;
    }
    Some(pixels)
}

/// Preserve the original lettering for large home previews.
pub fn render_canister_full(record: &str) -> Option<image::RgbaImage> {
    let mut pixels = render_canister(record)?;
    to_straight_bgra(&mut pixels);
    image::RgbaImage::from_raw(CANISTER_WIDTH, CANISTER_HEIGHT, pixels)
}

/// Prefilter in premultiplied space before the GPU samples small card/rail icons.
/// Each cached size keeps about 1.5 pixels per logical pixel for scaled displays.
pub fn render_canister_icon(record: &str, small: bool) -> Option<image::RgbaImage> {
    let pixels = render_canister(record)?;
    let source = image::RgbaImage::from_raw(CANISTER_WIDTH, CANISTER_HEIGHT, pixels)?;
    let divisor = if small { 4 } else { 2 };
    let mut icon =
        image::imageops::thumbnail(&source, CANISTER_WIDTH / divisor, CANISTER_HEIGHT / divisor);
    to_straight_bgra(icon.as_mut());
    Some(icon)
}

fn to_straight_bgra(pixels: &mut [u8]) {
    // NOVA blends premultiplied RGBA. GPUI samples straight BGRA and
    // applies alpha during compositing, including at the canister edges.
    for px in pixels.chunks_exact_mut(4) {
        let alpha = u32::from(px[3]);
        if (1..255).contains(&alpha) {
            for component in &mut px[..3] {
                *component = ((u32::from(*component) * 255 + alpha / 2) / alpha).min(255) as u8;
            }
        }
        px.swap(0, 2);
    }
}

#[repr(i32)]
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SimKey {
    Up = 1,
    Down = 2,
    Left = 3,
    Right = 4,
    Set = 5,
    Disp = 6,
    Back = 7,
    Play = 8,
    Fn1 = 9,
    Fn2 = 10,
    FrontPrev = 11,
    FrontNext = 12,
    RearPrev = 13,
    RearNext = 14,
    Manage = 17,
    Fn3 = 18,
    HalfPress = 20,
}

#[repr(i32)]
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TouchPhase {
    Down = 1,
    Up = 2,
    Move = 3,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SimLang {
    Chinese = 0,
    English = 1,
}

impl SimLang {
    pub fn system() -> Self {
        Self::from_locale(sys_locale::get_locale().as_deref().unwrap_or_default())
    }

    fn from_locale(locale: &str) -> Self {
        if locale
            .split(['-', '_', '.'])
            .next()
            .is_some_and(|s| s.eq_ignore_ascii_case("zh"))
        {
            Self::Chinese
        } else {
            Self::English
        }
    }

    pub fn from_wire(language: u8) -> Self {
        if language & 1 == 1 {
            Self::English
        } else {
            Self::Chinese
        }
    }
}

#[test]
fn system_language_uses_the_primary_locale_subtag() {
    for locale in ["zh", "zh-Hans-CN", "zh-TW", "ZH_CN.UTF-8"] {
        assert_eq!(SimLang::from_locale(locale), SimLang::Chinese);
    }
    for locale in ["en-US", "ja-JP", "zhx", ""] {
        assert_eq!(SimLang::from_locale(locale), SimLang::English);
    }
}

#[derive(Debug)]
pub enum SimError {
    LoadLibrary(String),
    MissingSymbol(&'static str),
    Initialization(i32),
    BufferTooSmall { expected: usize, actual: usize },
    Io(String),
}

impl fmt::Display for SimError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::LoadLibrary(msg) => write!(f, "加载模拟器 DLL 失败: {msg}"),
            Self::MissingSymbol(sym) => write!(f, "模拟器 DLL 缺少导出符号: {sym}"),
            Self::Initialization(code) => {
                write!(f, "模拟器初始化失败，请检查 LUT 包是否完整（{code}）")
            }
            Self::BufferTooSmall { expected, actual } => {
                write!(
                    f,
                    "帧缓冲大小不足: 期望 {expected} 字节，实际 {actual} 字节"
                )
            }
            Self::Io(msg) => write!(f, "IO 错误: {msg}"),
        }
    }
}

impl std::error::Error for SimError {}

type FnInitPack = unsafe extern "C" fn(*const u8, usize) -> c_int;
type FnSelect = unsafe extern "C" fn(i32, i32, i32, i32, i32, i32, i32) -> i32;
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Selection {
    pub index: usize,
    pub lut_tab: bool,
    pub strength: u8,
    pub warm: i8,
    pub tint: i8,
    pub contrast: i8,
    pub grain: u8,
}
type FnOpen = unsafe extern "C" fn();
type FnIsOpen = unsafe extern "C" fn() -> c_int;
type FnSetLang = unsafe extern "C" fn(c_int);
type FnKey = unsafe extern "C" fn(c_int);
type FnTouch = unsafe extern "C" fn(c_int, c_int, c_int);
type FnRender = unsafe extern "C" fn(u32, *mut u8);
type FnReady = unsafe extern "C" fn(*mut u8, usize) -> u32;
type FnLcd = unsafe extern "C" fn(*mut u8, usize, u32, u32) -> u32;
type FnLutActive = unsafe extern "C" fn() -> c_int;
type FnSetHudDemo = unsafe extern "C" fn(c_int, c_int, c_int);
type FnSetBgRgb = unsafe extern "C" fn(*const u8, c_int, c_int);

struct SimSymbols {
    init_pack: FnInitPack,
    select: FnSelect,
    card: card::Mount,
    idle: unsafe extern "C" fn(),
    open: FnOpen,
    is_open: FnIsOpen,
    set_lang: FnSetLang,
    key: FnKey,
    touch: FnTouch,
    render: FnRender,
    ready: FnReady,
    lcd: FnLcd,
    lut_active: FnLutActive,
    set_hud_demo: FnSetHudDemo,
    set_bg_rgb: FnSetBgRgb,
}

/// Safe handle to a loaded camera simulator shared library.
pub struct SimEngine {
    _lib: Library,
    syms: SimSymbols,
    dll_path: PathBuf,
    lut_pack_path: Option<PathBuf>,
    // The DLL owns one global camera state. Keep its handle on the GUI thread.
    _thread: std::marker::PhantomData<std::rc::Rc<()>>,
}

impl SimEngine {
    /// Loads a simulator DLL and initializes it with an optional LUT pack.
    pub fn load(dll_path: &Path, lut_pack_path: Option<&Path>) -> Result<Self, SimError> {
        Self::load_impl(dll_path, lut_pack_path, false)
    }

    /// Use the packaged films in the standalone preview when no custom pack is selected.
    pub fn load_preview(dll_path: &Path, lut_pack_path: Option<&Path>) -> Result<Self, SimError> {
        Self::load_impl(dll_path, lut_pack_path, true)
    }

    fn load_impl(
        dll_path: &Path,
        lut_pack_path: Option<&Path>,
        preview: bool,
    ) -> Result<Self, SimError> {
        // SAFETY: Loading a user/developer-selected native simulator DLL; symbol signatures
        // match the documented `prismanta_sim_*` C ABI contract.
        let lib = unsafe { Library::new(dll_path) }
            .map_err(|e| SimError::LoadLibrary(format!("{} ({e})", dll_path.display())))?;

        macro_rules! symbol {
            ($suffix:literal) => {{
                const NAME: &str = concat!("prismanta_sim_", $suffix);
                // SAFETY: Each field has the matching C export's type and the
                // engine retains the library for the lifetime of these pointers.
                unsafe {
                    *lib.get(NAME.as_bytes())
                        .map_err(|_| SimError::MissingSymbol(NAME))?
                }
            }};
        }
        let syms = SimSymbols {
            init_pack: symbol!("init_pack"),
            select: symbol!("select"),
            card: symbol!("card"),
            idle: symbol!("idle"),
            open: symbol!("open"),
            is_open: symbol!("is_open"),
            set_lang: symbol!("set_lang"),
            key: symbol!("key"),
            touch: symbol!("touch"),
            render: symbol!("render"),
            lcd: symbol!("lcd"),
            ready: symbol!("ready"),
            lut_active: symbol!("lut_active"),
            set_hud_demo: symbol!("set_hud_demo"),
            set_bg_rgb: symbol!("set_bg_rgb"),
        };

        // The native simulator copies the complete slice before returning.
        let mut bytes = Vec::new();
        let pack: &[u8] = if let Some(path) = lut_pack_path {
            std::fs::File::open(path)
                .and_then(|file| file.take(MAX_PACK_BYTES + 1).read_to_end(&mut bytes))
                .map_err(|e| SimError::Io(format!("{}: {e}", path.display())))?;
            if bytes.is_empty() || bytes.len() as u64 > MAX_PACK_BYTES {
                return Err(SimError::Io("LUT 包为空或超过 4 MiB".into()));
            }
            &bytes
        } else if preview {
            BUILTIN_FILMS
        } else {
            &[]
        };
        let result = unsafe { (syms.init_pack)(pack.as_ptr(), pack.len()) };
        if result != 0 {
            return Err(SimError::Initialization(result));
        }

        Ok(Self {
            _lib: lib,
            syms,
            dll_path: dll_path.to_path_buf(),
            lut_pack_path: lut_pack_path.map(Path::to_path_buf),
            _thread: std::marker::PhantomData,
        })
    }

    pub fn dll_path(&self) -> &Path {
        &self.dll_path
    }

    /// The DLL copies the pack synchronously and rejects incomplete records.
    pub fn replace_pack(&mut self, bytes: &[u8]) -> Result<(), SimError> {
        let init = self.syms.init_pack;
        if bytes.is_empty() || bytes.len() as u64 > MAX_PACK_BYTES {
            return Err(SimError::Io("LUT 包为空或超过 4 MiB".into()));
        }
        let code = unsafe { init(bytes.as_ptr(), bytes.len()) };
        if code != 0 {
            return Err(SimError::Initialization(code));
        }
        self.lut_pack_path = None;
        Ok(())
    }

    pub fn show_original(&mut self) -> Result<(), SimError> {
        let select = self.syms.select;
        // The original view ignores the grading fields.
        let code = unsafe { select(-1, 0, 0, 0, 0, 0, 0) };
        if code != 0 {
            return Err(SimError::Initialization(code));
        }
        Ok(())
    }

    pub fn select(&mut self, s: Selection) -> Result<(), SimError> {
        let select = self.syms.select;
        let index = i32::try_from(s.index).map_err(|_| SimError::Initialization(-1))?;
        let code = unsafe {
            select(
                index,
                s.lut_tab.into(),
                s.strength.into(),
                s.warm.into(),
                s.tint.into(),
                s.contrast.into(),
                s.grain.into(),
            )
        };
        if code != 0 {
            return Err(SimError::Initialization(code));
        }
        Ok(())
    }

    pub fn lut_pack_path(&self) -> Option<&Path> {
        self.lut_pack_path.as_deref()
    }

    pub fn open_menu(&mut self) {
        unsafe { (self.syms.open)() }
    }

    pub fn is_menu_open(&self) -> bool {
        unsafe { (self.syms.is_open)() != 0 }
    }

    pub fn is_lut_active(&self) -> bool {
        unsafe { (self.syms.lut_active)() != 0 }
    }

    pub fn set_lang(&mut self, lang: SimLang) {
        unsafe { (self.syms.set_lang)(lang as c_int) }
    }

    pub fn send_key(&mut self, key: SimKey) {
        unsafe { (self.syms.key)(key as c_int) }
    }

    pub fn send_touch(&mut self, x: i32, y: i32, phase: TouchPhase) {
        let cx = x.clamp(0, (SIM_WIDTH - 1) as i32);
        let cy = y.clamp(0, (SIM_HEIGHT - 1) as i32);
        unsafe { (self.syms.touch)(cx, cy, phase as c_int) }
    }

    pub fn set_hud_demo(&mut self, guides: i32, dim: i32, safe: i32) {
        unsafe { (self.syms.set_hud_demo)(guides, dim, safe) }
    }

    /// Streams a caller-provided RGB8 image into the simulator Live View background buffer.
    /// Returns `false` if the dimensions or buffer bounds are invalid.
    pub fn set_live_bg_rgb(&mut self, rgb: &[u8], w: u32, h: u32) -> bool {
        let f = self.syms.set_bg_rgb;
        if w == 0 || h == 0 || w > i32::MAX as u32 || h > i32::MAX as u32 {
            return false;
        }
        let Some(expected) = (w as usize)
            .checked_mul(h as usize)
            .and_then(|n| n.checked_mul(3))
        else {
            return false;
        };
        if rgb.len() < expected {
            return false;
        }
        unsafe { f(rgb.as_ptr(), w as c_int, h as c_int) };
        true
    }

    /// Advances simulation by `dt_ms` and writes `960x640` RGBA8 pixels into `out_rgba`.
    pub fn render_rgba(&mut self, dt_ms: u32, out_rgba: &mut [u8]) -> Result<(), SimError> {
        if out_rgba.len() < SIM_RGBA_BYTES {
            return Err(SimError::BufferTooSmall {
                expected: SIM_RGBA_BYTES,
                actual: out_rgba.len(),
            });
        }
        unsafe {
            (self.syms.render)(dt_ms, out_rgba.as_mut_ptr());
        }
        Ok(())
    }

    /// Advances simulation by `dt_ms` and outputs `960x640` BGRA8 (GPUI `RenderImage` format).
    pub fn render_bgra(&mut self, dt_ms: u32, out_bgra: &mut [u8]) -> Result<(), SimError> {
        self.render_frame(dt_ms, out_bgra, false).map(|_| ())
    }

    /// Submit at elapsed zero, then poll for the remaining number of LCD publications.
    pub fn render_lcd_bgra(
        &mut self,
        out: &mut [u8],
        budget: u32,
        elapsed: u32,
    ) -> Result<u32, SimError> {
        let lcd = self.syms.lcd;
        if out.len() < SIM_RGBA_BYTES {
            return Err(SimError::BufferTooSmall {
                expected: SIM_RGBA_BYTES,
                actual: out.len(),
            });
        }
        // The DLL writes exactly one BGRA frame and retains no Rust pointers.
        Ok(unsafe { lcd(out.as_mut_ptr(), SIM_RGBA_BYTES, budget, elapsed) })
    }

    /// The standalone simulator can preview the camera notice without changing menu state.
    pub fn render_startup_bgra(&mut self, out: &mut [u8]) -> Result<u32, SimError> {
        self.render_frame(0, out, true)
    }

    fn render_frame(&mut self, dt_ms: u32, out: &mut [u8], startup: bool) -> Result<u32, SimError> {
        self.render_rgba(dt_ms, out)?;
        let duration = if startup {
            // render_rgba checked the complete frame, and the DLL is owned by self.
            unsafe { (self.syms.ready)(out.as_mut_ptr(), SIM_RGBA_BYTES) }
        } else {
            0
        };
        for pixel in out[..SIM_RGBA_BYTES].chunks_exact_mut(4) {
            pixel.swap(0, 2);
        }
        Ok(duration)
    }

    /// Captures the latest rendered frame as a PNG file.
    pub fn save_screenshot_png(&mut self, dt_ms: u32, out_path: &Path) -> Result<(), SimError> {
        let mut rgba = vec![0u8; SIM_RGBA_BYTES];
        self.render_rgba(dt_ms, &mut rgba)?;
        let img = image::RgbaImage::from_raw(SIM_WIDTH as u32, SIM_HEIGHT as u32, rgba)
            .ok_or_else(|| SimError::Io("构建图像缓冲失败".to_string()))?;
        if let Some(parent) = out_path.parent() {
            std::fs::create_dir_all(parent).map_err(|e| SimError::Io(e.to_string()))?;
        }
        img.save(out_path)
            .map_err(|e| SimError::Io(format!("保存 PNG 失败: {e}")))
    }
}

/// Explicit selections take precedence. Never search the process working directory.
pub fn resolve_dll_path(explicit: Option<&Path>) -> Option<PathBuf> {
    if let Some(p) = explicit {
        return Some(p.to_owned());
    }
    if let Some(path) = std::env::var_os("PRISMANTA_SIM_DLL") {
        return Some(path.into());
    }
    let filename = format!(
        "{}prismanta_sim{}",
        std::env::consts::DLL_PREFIX,
        std::env::consts::DLL_SUFFIX
    );
    let path = std::env::current_exe().ok()?.with_file_name(filename);
    path.is_file().then_some(path)
}
