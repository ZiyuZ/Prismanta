use std::path::PathBuf;
use std::sync::Arc;
use std::time::{Duration, Instant};

use crate::{
    SIM_HEIGHT, SIM_RGBA_BYTES, SIM_WIDTH, SimEngine, SimKey, SimLang, TouchPhase, resolve_dll_path,
};
use gpui_kit::component::{
    ActiveTheme, Icon, IconName, Sizable, Theme, TitleBar,
    button::{Button, ButtonVariants},
    h_flex, v_flex,
};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use image::{Frame, RgbaImage};

const SIM_ICON: &[u8] = include_bytes!(concat!(env!("OUT_DIR"), "/app.png"));

fn simulator_icon() -> Arc<RenderImage> {
    let mut pixels = image::load_from_memory(SIM_ICON)
        .expect("built-in simulator icon")
        .into_rgba8();
    for pixel in pixels.pixels_mut() {
        pixel.0.swap(0, 2);
    }
    Arc::new(RenderImage::new(vec![Frame::new(pixels)]))
}

const SAMPLE_STREET_JPG: &[u8] = include_bytes!("../../prismanta-studio/assets/samples/street.jpg");
const SAMPLE_PORTRAIT_JPG: &[u8] =
    include_bytes!("../../prismanta-studio/assets/samples/portrait.jpg");
const SAMPLE_LANDSCAPE_JPG: &[u8] =
    include_bytes!("../../prismanta-studio/assets/samples/landscape.jpg");

const BUILTIN_SAMPLES: [(&str, &[u8]); 3] = [
    ("建筑", SAMPLE_STREET_JPG),
    ("人像", SAMPLE_PORTRAIT_JPG),
    ("风光", SAMPLE_LANDSCAPE_JPG),
];

fn decode_jpeg_rgb(bytes: &[u8]) -> Result<(Vec<u8>, u32, u32), String> {
    let img = image::load_from_memory(bytes).map_err(|e| format!("解码示例照片失败: {e}"))?;
    let rgb = img.to_rgb8();
    let (w, h) = rgb.dimensions();
    Ok((rgb.into_raw(), w, h))
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum Dial {
    Front,
    Rear,
}

impl Dial {
    fn key(self, forward: bool) -> SimKey {
        match (self, forward) {
            (Self::Front, false) => SimKey::FrontPrev,
            (Self::Front, true) => SimKey::FrontNext,
            (Self::Rear, false) => SimKey::RearPrev,
            (Self::Rear, true) => SimKey::RearNext,
        }
    }
}

#[derive(Default)]
struct DialScroll {
    dial: Option<Dial>,
    remainder: f32,
}

impl DialScroll {
    fn steps(
        &mut self,
        delta: ScrollDelta,
        shift: bool,
        target: Option<Dial>,
    ) -> Option<(SimKey, usize)> {
        let (x, y) = match delta {
            ScrollDelta::Lines(p) => (p.x, p.y),
            ScrollDelta::Pixels(p) => (f32::from(p.x), f32::from(p.y)),
        };
        // Windows sends Shift+wheel on the horizontal axis.
        let horizontal = x.abs() > y.abs();
        let dial = target.unwrap_or(if shift || horizontal {
            Dial::Front
        } else {
            Dial::Rear
        });
        let amount = if horizontal { x } else { y };
        if amount == 0.0 {
            return None;
        }
        if self.dial != Some(dial) || self.remainder.signum() != amount.signum() {
            self.remainder = 0.0;
        }
        self.dial = Some(dial);
        // Line deltas include the OS scroll-lines preference. Treat one event
        // as one detent, and accumulate high-resolution trackpad movement.
        if matches!(delta, ScrollDelta::Lines(_)) {
            self.remainder = 0.;
            return Some((dial.key(amount < 0.), 1));
        }
        self.remainder += amount / 36.;
        let steps = self.remainder.abs().floor() as usize;
        self.remainder = self.remainder.fract();
        (steps != 0).then_some((dial.key(amount < 0.0), steps.min(4)))
    }
}

enum Paint {
    Ready,
    Frame(u32),
    Lcd { budget: u32, elapsed: u32 },
}

pub struct SimulatorApp {
    linked: bool,
    preview_loaded: bool,
    engine: Option<SimEngine>,
    timer: Option<Task<()>>,
    refresh_ms: u32,
    refresh_task: Option<Task<()>>,
    refresh_queued: bool,
    small_screen: bool,
    prefetch: Option<Task<()>>,
    hold_set: Option<Task<()>>,
    app_icon: Arc<RenderImage>,
    frame_image: Arc<RenderImage>,
    live_bg: Option<(Arc<[u8]>, u32, u32)>,
    active_sample: Option<usize>,
    lang: SimLang,
    preview_language: Option<SimLang>,
    lut_pack_path: Option<PathBuf>,
    status_msg: String,
    touch_down: bool,
    dial_scroll: DialScroll,
    lcd_bounds: Bounds<Pixels>,
    focus_handle: FocusHandle,
}

pub struct StudioPreview {
    pub language: SimLang,
    pub pack: std::collections::HashMap<String, Vec<u8>>,
    pub lut_tab: bool,
    pub photo: Arc<[u8]>,
    pub width: u32,
    pub height: u32,
}

impl SimulatorApp {
    pub fn follow(&mut self, preview: StudioPreview, cx: &mut Context<Self>) -> Result<()> {
        let engine = self
            .engine
            .as_mut()
            .ok_or_else(|| std::io::Error::other(self.status_msg.clone()))?;
        engine.mount_preview(preview.pack)?;
        self.preview_loaded = true;
        // Keep a manual simulator override across slider updates.
        if self.preview_language != Some(preview.language) {
            self.preview_language = Some(preview.language);
            self.lang = preview.language;
        }
        engine.set_lang(self.lang);
        if preview.lut_tab {
            engine.send_key(SimKey::FrontNext);
        }
        engine.send_key(SimKey::Set);
        if !self.live_bg.as_ref().is_some_and(|(rgb, w, h)| {
            Arc::ptr_eq(rgb, &preview.photo) && (*w, *h) == (preview.width, preview.height)
        }) {
            if !engine.set_live_bg_rgb(&preview.photo, preview.width, preview.height) {
                return Err(std::io::Error::other("模拟器未能载入 Studio 样片").into());
            }
            self.live_bg = Some((preview.photo, preview.width, preview.height));
        }
        self.status_msg.clear();
        self.tick_frame(0, cx);
        cx.notify();
        Ok(())
    }

    fn new(
        linked: bool,
        initial_dll: Option<PathBuf>,
        initial_lut: Option<PathBuf>,
        cx: &mut Context<Self>,
    ) -> Self {
        let focus_handle = cx.focus_handle();
        let bgra_buf = vec![0u8; SIM_RGBA_BYTES];
        let placeholder = bgra_to_render_image(bgra_buf);

        let initial_bg = if linked {
            None
        } else {
            decode_jpeg_rgb(BUILTIN_SAMPLES[0].1).ok()
        };
        let active_sample = initial_bg.as_ref().map(|_| 0);

        let mut app = Self {
            linked,
            preview_loaded: false,
            engine: None,
            timer: None,
            refresh_ms: 0,
            refresh_task: None,
            refresh_queued: false,
            small_screen: false,
            prefetch: None,
            hold_set: None,
            app_icon: simulator_icon(),
            frame_image: placeholder,
            live_bg: initial_bg.map(|(v, w, h)| (v.into(), w, h)),
            active_sample,
            lang: SimLang::system(),
            preview_language: None,
            lut_pack_path: initial_lut,
            status_msg: String::new(),
            touch_down: false,
            dial_scroll: DialScroll::default(),
            lcd_bounds: Bounds::default(),
            focus_handle,
        };

        if let Some(dll) = resolve_dll_path(initial_dll.as_deref()) {
            app.load_dll(dll, app.lut_pack_path.clone(), cx);
        }

        app
    }

    fn load_dll(&mut self, dll_path: PathBuf, pack: Option<PathBuf>, cx: &mut Context<Self>) {
        let card = pack.as_ref().is_some_and(|p| p.is_dir()) || (!self.linked && pack.is_none());
        let result = if card {
            (|| {
                let root = match &pack {
                    Some(root) => root.clone(),
                    None => {
                        let (path, lang) = crate::card::demo_root(self.lang)?;
                        self.lang = lang;
                        path
                    }
                };
                let mut eng = SimEngine::load(&dll_path, None)?;
                eng.mount_card(&root)?;
                eng.open_menu();
                Ok(eng)
            })()
        } else {
            SimEngine::load_preview(&dll_path, pack.as_deref())
        };
        match result {
            Ok(mut eng) => {
                self.timer.take();
                self.touch_down = false;
                self.lut_pack_path = pack;
                if !card {
                    eng.set_lang(self.lang);
                }
                if let Some((rgb, w, h)) = &self.live_bg {
                    let _ = eng.set_live_bg_rgb(rgb, *w, *h);
                }
                self.status_msg.clear();
                self.refresh_task = None;
                self.refresh_queued = false;
                self.engine = Some(eng);
                if self.refresh_ms > 0 {
                    self.paint_frame(
                        Paint::Lcd {
                            budget: 0,
                            elapsed: 0,
                        },
                        cx,
                    );
                }
                self.schedule_prefetch(cx);
                if card && !self.linked {
                    let ms = self.paint_frame(Paint::Ready, cx);
                    if ms > 0 {
                        self.timer = Some(cx.spawn(async move |this, cx| {
                            cx.background_executor()
                                .timer(Duration::from_millis(ms.into()))
                                .await;
                            let _ = this.update(cx, |app, cx| {
                                if app.refresh_task.is_none() {
                                    app.paint_frame(Paint::Frame(0), cx);
                                }
                                cx.notify();
                            });
                        }));
                    }
                } else {
                    self.tick_frame(16, cx);
                }
            }
            Err(e) => {
                self.status_msg = e.to_string();
                // Keep the last successfully loaded preview.
            }
        }
    }

    fn tick_frame(&mut self, dt_ms: u32, cx: &mut Context<Self>) {
        if self.refresh_ms == 0 {
            self.paint_frame(Paint::Frame(dt_ms), cx);
            return;
        }
        if self.refresh_task.is_some() {
            self.refresh_queued = true;
            return;
        }
        let budget = self.refresh_ms;
        let mut start = Instant::now();
        if self.paint_frame(Paint::Lcd { budget, elapsed: 0 }, cx) == 0 {
            return;
        }
        self.refresh_task = Some(cx.spawn(async move |this, cx| {
            loop {
                cx.background_executor()
                    .timer(Duration::from_millis(16))
                    .await;
                let elapsed = start.elapsed().as_millis().clamp(1, u32::MAX as u128) as u32;
                let keep_going = this.update(cx, |app, cx| {
                    cx.notify();
                    if app.paint_frame(Paint::Lcd { budget, elapsed }, cx) > 0 {
                        return true;
                    }
                    // Coalesce rapid dial inputs while the previous LCD update is in flight.
                    if std::mem::take(&mut app.refresh_queued) {
                        start = Instant::now();
                        if app.paint_frame(Paint::Lcd { budget, elapsed: 0 }, cx) > 0 {
                            return true;
                        }
                    }
                    app.refresh_task = None;
                    false
                });
                if !matches!(keep_going, Ok(true)) {
                    break;
                }
            }
        }));
    }

    /// Export the camera frame without the simulator's desktop controls.
    #[cfg(feature = "snapshots")]
    pub fn snapshot_menu(&mut self, dir: &std::path::Path) -> std::io::Result<()> {
        use std::io::Error;
        let engine = self
            .engine
            .as_mut()
            .ok_or_else(|| Error::other("Missing simulator"))?;
        engine.send_key(SimKey::Set);
        let mut frame = vec![0; SIM_RGBA_BYTES];
        for (lang, name) in [(SimLang::English, "en"), (SimLang::Chinese, "zh")] {
            engine.set_lang(lang);
            engine
                .render_rgba(0, &mut frame)
                .map_err(|e| Error::other(e.to_string()))?;
            let rgb = image::DynamicImage::ImageRgba8(
                RgbaImage::from_raw(SIM_WIDTH as u32, SIM_HEIGHT as u32, frame.clone())
                    .ok_or_else(|| Error::other("Invalid frame"))?,
            )
            .into_rgb8();
            let file = std::fs::File::create(dir.join(format!("g100d-{name}.jpg")))?;
            image::codecs::jpeg::JpegEncoder::new_with_quality(std::io::BufWriter::new(file), 94)
                .encode_image(&rgb)
                .map_err(Error::other)?;
        }
        engine.send_key(SimKey::Back);
        engine.set_lang(self.lang);
        Ok(())
    }

    #[cfg(feature = "snapshots")]
    pub fn snapshot_startup(&mut self, show: bool, small: bool, cx: &mut Context<Self>) {
        self.small_screen = small;
        self.paint_frame(if show { Paint::Ready } else { Paint::Frame(0) }, cx);
        cx.notify();
    }

    fn paint_frame(&mut self, paint: Paint, cx: &mut Context<Self>) -> u32 {
        if !matches!(paint, Paint::Ready) {
            // An input or preview change dismisses the one-shot startup notice.
            self.timer.take();
        }
        let Some(eng) = self.engine.as_mut() else {
            return 0;
        };
        let mut pixels = vec![0; SIM_RGBA_BYTES];
        let result = match paint {
            Paint::Ready => eng.render_startup_bgra(&mut pixels),
            Paint::Frame(dt) => eng.render_bgra(dt, &mut pixels).map(|_| 0),
            Paint::Lcd { budget, elapsed } => eng.render_lcd_bgra(&mut pixels, budget, elapsed),
        };
        let duration = match result {
            Ok(ms) => ms,
            Err(err) => {
                self.status_msg = err.to_string();
                return 0;
            }
        };
        let frame = bgra_to_render_image(pixels);
        cx.drop_image(std::mem::replace(&mut self.frame_image, frame), None);
        duration
    }

    fn schedule_prefetch(&mut self, cx: &mut Context<Self>) {
        if self.linked {
            return;
        }
        self.prefetch = Some(cx.spawn(async move |this, cx| {
            for _ in 0..4 {
                cx.background_executor()
                    .timer(Duration::from_millis(85))
                    .await;
                if this
                    .update(cx, |this, _| {
                        if let Some(eng) = this.engine.as_mut() {
                            eng.idle();
                        }
                    })
                    .is_err()
                {
                    break;
                }
            }
        }));
    }

    pub fn send_key(&mut self, key: SimKey, cx: &mut Context<Self>) {
        if let Some(eng) = self.engine.as_mut() {
            eng.send_key(key);
            self.schedule_prefetch(cx);
            self.tick_frame(16, cx);
            cx.notify();
        }
    }

    fn scroll_dial(&mut self, ev: &ScrollEvent, target: Option<Dial>, cx: &mut Context<Self>) {
        cx.stop_propagation();
        if self.touch_down {
            return;
        }
        let Some((key, steps)) = self.dial_scroll.steps(ev.delta, ev.modifiers.shift, target)
        else {
            return;
        };
        if let Some(engine) = self.engine.as_mut() {
            for _ in 0..steps {
                engine.send_key(key);
            }
            self.schedule_prefetch(cx);
            self.tick_frame(16, cx);
            cx.notify();
        }
    }

    fn open_menu(&mut self, cx: &mut Context<Self>) {
        if let Some(eng) = self.engine.as_mut() {
            eng.open_menu();
            self.tick_frame(16, cx);
            cx.notify();
        }
    }

    pub fn set_lang(&mut self, lang: SimLang, cx: &mut Context<Self>) {
        self.lang = lang;
        if let Some(eng) = self.engine.as_mut() {
            eng.set_lang(lang);
            self.tick_frame(16, cx);
        }
        cx.notify();
    }

    fn select_sample_photo(&mut self, idx: usize, cx: &mut Context<Self>) {
        let Some((_, bytes)) = BUILTIN_SAMPLES.get(idx).copied() else {
            return;
        };
        match decode_jpeg_rgb(bytes) {
            Ok((rgb, w, h)) => {
                let applied = self
                    .engine
                    .as_mut()
                    .map(|eng| eng.set_live_bg_rgb(&rgb, w, h))
                    .unwrap_or(false);
                self.live_bg = Some((rgb.into(), w, h));
                self.active_sample = Some(idx);
                self.status_msg.clear();
                if applied {
                    self.tick_frame(16, cx);
                } else if self.engine.is_some() {
                    self.status_msg = "当前模拟器不支持更换照片".into();
                }
            }
            Err(msg) => self.status_msg = msg,
        }
        cx.notify();
    }

    fn map_window_point_to_lcd(&self, pos: Point<Pixels>) -> Option<(i32, i32)> {
        let b = self.lcd_bounds;
        let bw: f32 = b.size.width.into();
        let bh: f32 = b.size.height.into();
        if bw <= 1.0 || bh <= 1.0 {
            return None;
        }
        let lx: f32 = (pos.x - b.origin.x).into();
        let ly: f32 = (pos.y - b.origin.y).into();
        let x960 = ((lx / bw) * SIM_WIDTH as f32) as i32;
        let y640 = ((ly / bh) * SIM_HEIGHT as f32) as i32;
        Some((
            x960.clamp(0, (SIM_WIDTH - 1) as i32),
            y640.clamp(0, (SIM_HEIGHT - 1) as i32),
        ))
    }

    fn prompt_load_dll(&mut self, cx: &mut Context<Self>) {
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: true,
            directories: false,
            multiple: false,
            prompt: Some("选择相机模拟器 DLL (*.dll)".into()),
        });
        cx.spawn(async move |this, cx| {
            let Ok(Ok(Some(paths))) = rx.await else {
                return;
            };
            let Some(path) = paths.into_iter().next() else {
                return;
            };
            let _ = this.update(cx, |this, cx| {
                this.load_dll(path, this.lut_pack_path.clone(), cx);
                cx.notify();
            });
        })
        .detach();
    }

    fn prompt_load_live_photo(&mut self, cx: &mut Context<Self>) {
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: true,
            directories: false,
            multiple: false,
            prompt: Some("选择取景照片 (JPG / PNG)".into()),
        });
        cx.spawn(async move |this, cx| {
            let Ok(Ok(Some(paths))) = rx.await else {
                return;
            };
            let Some(path) = paths.into_iter().next() else {
                return;
            };
            let decoded = cx
                .background_executor()
                .spawn(async move {
                    image::open(&path)
                        .map(|img| {
                            let rgb = img.to_rgb8();
                            let (w, h) = rgb.dimensions();
                            (rgb.into_raw(), w, h)
                        })
                        .map_err(|e| format!("解码照片失败: {e}"))
                })
                .await;

            let _ = this.update(cx, |this, cx| {
                match decoded {
                    Ok((rgb, w, h)) => {
                        let applied = this
                            .engine
                            .as_mut()
                            .map(|eng| eng.set_live_bg_rgb(&rgb, w, h))
                            .unwrap_or(false);
                        this.live_bg = Some((rgb.into(), w, h));
                        this.active_sample = None;
                        this.status_msg.clear();
                        if applied {
                            this.tick_frame(16, cx);
                        } else if this.engine.is_some() {
                            this.status_msg = "当前模拟器不支持更换照片".into();
                        }
                    }
                    Err(msg) => this.status_msg = msg,
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn prompt_load_lut_pack(&mut self, cx: &mut Context<Self>) {
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: true,
            directories: false,
            multiple: false,
            prompt: Some("选择 LUT 数据包 (NOVALUTS.BIN / *.nlut)".into()),
        });
        cx.spawn(async move |this, cx| {
            let Ok(Ok(Some(paths))) = rx.await else {
                return;
            };
            let Some(path) = paths.into_iter().next() else {
                return;
            };
            let _ = this.update(cx, |this, cx| {
                if let Some(dll) = this.engine.as_ref().map(|e| e.dll_path().to_path_buf()) {
                    this.load_dll(dll, Some(path), cx);
                } else {
                    this.lut_pack_path = Some(path);
                    this.status_msg = "请先加载模拟器".into();
                }
                cx.notify();
            });
        })
        .detach();
    }

    fn save_screenshot(&mut self, cx: &mut Context<Self>) {
        let Some(eng) = self.engine.as_mut() else {
            return;
        };
        let ts = std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map(|d| d.as_millis())
            .unwrap_or(0);
        let Ok(exe) = std::env::current_exe() else {
            return;
        };
        let out = exe
            .with_file_name("screenshots")
            .join(format!("prismanta_sim_{ts}.png"));
        match eng.save_screenshot_png(0, &out) {
            Ok(()) => self.status_msg = format!("已保存至 screenshots/prismanta_sim_{ts}.png"),
            Err(e) => self.status_msg = e.to_string(),
        }
        cx.notify();
    }

    fn handle_key_down(&mut self, ev: &KeyDownEvent, cx: &mut Context<Self>) {
        match ev.keystroke.key.as_str() {
            "q" => self.send_key(SimKey::FrontPrev, cx),
            "e" => self.send_key(SimKey::FrontNext, cx),
            "z" => self.send_key(SimKey::RearPrev, cx),
            "c" => self.send_key(SimKey::RearNext, cx),
            "up" => self.send_key(SimKey::Up, cx),
            "down" => self.send_key(SimKey::Down, cx),
            "left" => self.send_key(SimKey::Left, cx),
            "right" => self.send_key(SimKey::Right, cx),
            "m" => self.send_key(SimKey::Manage, cx),
            "enter" | "space" => self.send_key(SimKey::Set, cx),
            "escape" | "backspace" => self.send_key(SimKey::Back, cx),
            "d" => self.send_key(SimKey::Disp, cx),
            "p" => self.send_key(SimKey::Play, cx),
            "f1" => self.send_key(SimKey::Fn1, cx),
            "f2" | "pageup" => self.send_key(SimKey::Fn2, cx),
            "f3" | "pagedown" => self.send_key(SimKey::Fn3, cx),
            "h" => self.send_key(SimKey::HalfPress, cx),
            "o" | "f4" => self.open_menu(cx),
            _ => {}
        }
    }
}

impl Render for SimulatorApp {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        // Keep each subtree in a separate stack frame. In an unoptimized Windows
        // build, chaining all controls in this function exhausted the UI stack.
        v_flex()
            .size_full()
            .font_family(cx.theme().font_family.clone())
            .text_size(px(14.0))
            .bg(cx.theme().background)
            .text_color(cx.theme().foreground)
            .track_focus(&self.focus_handle)
            .on_key_down(cx.listener(|this, ev: &KeyDownEvent, _, cx| this.handle_key_down(ev, cx)))
            .child(self.title_bar(cx))
            .child(
                h_flex()
                    .flex_1()
                    .min_h_0()
                    .min_w_0()
                    .child(self.lcd(window.viewport_size(), window.scale_factor(), cx))
                    .child(self.controls(cx)),
            )
    }
}

impl SimulatorApp {
    fn title_bar(&self, cx: &App) -> impl IntoElement + use<> {
        let muted = cx.theme().muted_foreground;
        let surface = cx.theme().title_bar;
        let status_msg = self.status_msg.clone();
        TitleBar::new().h(px(40.0)).bg(surface).child(
            h_flex()
                .w_full()
                .h_full()
                .items_center()
                .justify_between()
                .pr_2()
                .child(
                    h_flex()
                        .items_center()
                        .gap_2()
                        .child(img(ImageSource::Render(self.app_icon.clone())).size(px(22.)))
                        .child(
                            div()
                                .text_size(px(13.))
                                .font_weight(FontWeight::SEMIBOLD)
                                .child("Prismanta Simulator   ·   G100D"),
                        ),
                )
                .child(
                    div()
                        .flex_1()
                        .min_w_0()
                        .truncate()
                        .text_right()
                        .text_size(px(13.))
                        .text_color(muted)
                        .child(status_msg),
                ),
        )
    }

    fn lcd(
        &self,
        view: Size<Pixels>,
        dpi: f32,
        cx: &mut Context<Self>,
    ) -> impl IntoElement + use<> {
        let loaded = self.engine.is_some();
        let frame_img = self.frame_image.clone();
        let this_entity = cx.entity();
        let available = ((f32::from(view.width) - 320.0) / SIM_WIDTH as f32)
            .min((f32::from(view.height) - 88.0) / SIM_HEIGHT as f32)
            .max(0.1);
        // Prefer one physical display pixel per camera pixel.
        let scale = available.min(if self.small_screen { 0.5 } else { 1.0 } / dpi);
        div()
            .flex_1()
            .h_full()
            .min_w_0()
            .bg(rgb(0x0B0B0D))
            .on_scroll(cx.listener(|this, ev: &ScrollEvent, _, cx| this.scroll_dial(ev, None, cx)))
            .p_5()
            .flex()
            .items_center()
            .justify_center()
            .child(
                div()
                    .id("sim-lcd-viewport")
                    .w(px(SIM_WIDTH as f32 * scale))
                    .h(px(SIM_HEIGHT as f32 * scale))
                    .flex_none()
                    .overflow_hidden()
                    .bg(rgb(0x141417))
                    .relative()
                    .on_mouse_down(
                        MouseButton::Left,
                        cx.listener(|this, ev: &MouseDownEvent, window, cx| {
                            this.focus_handle.focus(window, cx);
                            this.touch_down = true;
                            if let Some((x, y)) = this.map_window_point_to_lcd(ev.position) {
                                if let Some(eng) = this.engine.as_mut() {
                                    eng.send_touch(x, y, TouchPhase::Down);
                                    this.tick_frame(16, cx);
                                    cx.notify();
                                }
                            }
                        }),
                    )
                    .on_mouse_move(cx.listener(|this, ev: &MouseMoveEvent, _, cx| {
                        if !this.touch_down {
                            return;
                        }
                        if let Some((x, y)) = this.map_window_point_to_lcd(ev.position) {
                            if let Some(eng) = this.engine.as_mut() {
                                eng.send_touch(x, y, TouchPhase::Move);
                                this.tick_frame(16, cx);
                                cx.notify();
                            }
                        }
                    }))
                    .on_mouse_up(
                        MouseButton::Left,
                        cx.listener(|this, ev: &MouseUpEvent, _, cx| {
                            if !this.touch_down {
                                return;
                            }
                            this.touch_down = false;
                            if let Some((x, y)) = this.map_window_point_to_lcd(ev.position) {
                                if let Some(eng) = this.engine.as_mut() {
                                    eng.send_touch(x, y, TouchPhase::Up);
                                    this.schedule_prefetch(cx);
                                    this.tick_frame(16, cx);
                                    cx.notify();
                                }
                            }
                        }),
                    )
                    .on_mouse_up_out(
                        MouseButton::Left,
                        cx.listener(|this, ev: &MouseUpEvent, _, cx| {
                            if std::mem::take(&mut this.touch_down)
                                && let Some((x, y)) = this.map_window_point_to_lcd(ev.position)
                                && let Some(eng) = this.engine.as_mut()
                            {
                                eng.send_touch(x, y, TouchPhase::Up);
                                this.schedule_prefetch(cx);
                                this.tick_frame(16, cx);
                                cx.notify();
                            }
                        }),
                    )
                    .child(
                        canvas(
                            move |bounds, _, cx| {
                                this_entity.update(cx, |this, _| {
                                    this.lcd_bounds = bounds;
                                });
                            },
                            |_, _, _, _| {},
                        )
                        .absolute()
                        .inset_0(),
                    )
                    .when(loaded, |el| {
                        el.child(
                            img(ImageSource::Render(frame_img))
                                .size_full()
                                .object_fit(ObjectFit::Fill),
                        )
                    })
                    .when(!loaded, |el| {
                        el.child(
                            v_flex()
                                .size_full()
                                .items_center()
                                .justify_center()
                                .gap_4()
                                .child(
                                    div()
                                        .text_sm()
                                        .text_color(rgb(0xAAAAAF))
                                        .child("未加载模拟器"),
                                )
                                .child(
                                    Button::new("lcd-pick-dll")
                                        .primary()
                                        .small()
                                        .icon(Icon::new(IconName::FolderOpen))
                                        .label("选择模拟器")
                                        .on_click(cx.listener(|this, _, _, cx| {
                                            this.prompt_load_dll(cx);
                                        })),
                                ),
                        )
                    }),
            )
    }

    fn controls(&self, cx: &mut Context<Self>) -> impl IntoElement + use<> {
        v_flex()
            .id("sim-controls")
            .overflow_y_scroll()
            .w(px(272.))
            .flex_none()
            .h_full()
            .bg(cx.theme().background)
            .border_l_1()
            .border_color(cx.theme().border)
            .p_4()
            .gap_5()
            .child(Self::dials(cx))
            .child(Self::keypad(cx))
            .child(self.display_controls(cx))
            .child(self.file_controls(cx))
    }

    fn dials(cx: &mut Context<Self>) -> impl IntoElement + use<> {
        let dials = [
            (
                Dial::Front,
                "front-dial",
                "前拨轮",
                "切换分类或参数 · Q / E · Shift + 滚轮",
            ),
            (Dial::Rear, "rear-dial", "后拨轮", "选择项目 · Z / C · 滚轮"),
        ];
        h_flex()
            .w_full()
            .gap_2()
            .children(dials.into_iter().map(|(dial, id, label, hint)| {
                h_flex()
                    .id(id)
                    .flex_1()
                    .justify_between()
                    .rounded(px(7.))
                    .border_1()
                    .border_color(cx.theme().border)
                    .on_scroll(cx.listener(move |this, ev: &ScrollEvent, _, cx| {
                        this.scroll_dial(ev, Some(dial), cx)
                    }))
                    .child(
                        Button::new((id, 0usize))
                            .ghost()
                            .small()
                            .icon(Icon::new(IconName::ChevronLeft))
                            .tooltip(hint)
                            .on_click(cx.listener(move |this, _, _, cx| {
                                this.send_key(dial.key(false), cx)
                            })),
                    )
                    .child(div().text_xs().child(label))
                    .child(
                        Button::new((id, 1usize))
                            .ghost()
                            .small()
                            .icon(Icon::new(IconName::ChevronRight))
                            .tooltip(hint)
                            .on_click(
                                cx.listener(move |this, _, _, cx| {
                                    this.send_key(dial.key(true), cx)
                                }),
                            ),
                    )
            }))
    }

    fn keypad(cx: &mut Context<Self>) -> impl IntoElement + use<> {
        let arrows = [
            None,
            Some(("key-up", "↑", SimKey::Up)),
            None,
            Some(("key-left", "←", SimKey::Left)),
            Some(("key-set", "SET", SimKey::Set)),
            Some(("key-right", "→", SimKey::Right)),
            None,
            Some(("key-down", "↓", SimKey::Down)),
            None,
        ];
        let pad = div()
            .w_full()
            .grid()
            .grid_cols(3)
            .gap_2()
            .children(arrows.into_iter().map(|cell| {
                let Some((id, label, key)) = cell else {
                    return div().into_any_element();
                };
                if key == SimKey::Set {
                    return div()
                        .id(id)
                        .flex()
                        .items_center()
                        .justify_center()
                        .rounded(px(6.))
                        .cursor_pointer()
                        .bg(cx.theme().primary)
                        .text_color(cx.theme().primary_foreground)
                        .text_sm()
                        .child(label)
                        .on_mouse_down(
                            MouseButton::Left,
                            cx.listener(|this, _, _, cx| {
                                this.hold_set = Some(cx.spawn(async move |this, cx| {
                                    cx.background_executor()
                                        .timer(Duration::from_millis(520))
                                        .await;
                                    let _ = this.update(cx, |this, cx| {
                                        this.hold_set.take();
                                        this.send_key(SimKey::Manage, cx);
                                    });
                                }));
                            }),
                        )
                        .on_mouse_up(
                            MouseButton::Left,
                            cx.listener(|this, _, _, cx| {
                                if this.hold_set.take().is_some() {
                                    this.send_key(SimKey::Set, cx);
                                }
                            }),
                        )
                        .on_mouse_up_out(
                            MouseButton::Left,
                            cx.listener(|this, _, _, _| {
                                this.hold_set.take();
                            }),
                        )
                        .into_any_element();
                }
                Button::new(id)
                    .small()
                    .label(label)
                    .outline()
                    .on_click(cx.listener(move |this, _, _, cx| this.send_key(key, cx)))
                    .into_any_element()
            }));
        let actions = [
            ("key-disp", "DISP", "取景 · D", SimKey::Disp),
            ("key-back", "BACK", "返回 · Esc", SimKey::Back),
            ("key-tune", "Fn1", "微调 · F1", SimKey::Fn1),
            ("key-play", "PLAY", "重置微调 · P", SimKey::Play),
            ("key-shutter", "半按快门", "半按快门 · H", SimKey::HalfPress),
        ];
        let keys = div()
            .w_full()
            .grid()
            .grid_cols(2)
            .gap_2()
            .pt_1()
            .children(actions.into_iter().map(|(id, label, hint, key)| {
                Button::new(id)
                    .outline()
                    .xsmall()
                    .label(label)
                    .tooltip(hint)
                    .on_click(cx.listener(move |this, _, _, cx| this.send_key(key, cx)))
            }))
            .child(
                Button::new("key-fn4")
                    .outline()
                    .xsmall()
                    .label("打开菜单")
                    .tooltip("菜单 · F4")
                    .on_click(cx.listener(|this, _, _, cx| this.open_menu(cx))),
            );
        v_flex().gap_2().child(pad).child(keys)
    }

    fn display_controls(&self, cx: &mut Context<Self>) -> impl IntoElement + use<> {
        let muted = cx.theme().muted_foreground;
        let choices = [
            ("sim-lang-zh", "中文", SimLang::Chinese),
            ("sim-lang-en", "EN", SimLang::English),
        ];
        let languages = h_flex()
            .gap_1()
            .children(choices.into_iter().map(|(id, label, lang)| {
                Button::new(id)
                    .xsmall()
                    .label(label)
                    .when(self.lang == lang, |b| b.primary())
                    .when(self.lang != lang, |b| b.ghost())
                    .on_click(cx.listener(move |this, _, _, cx| this.set_lang(lang, cx)))
            }));
        let screen = h_flex().gap_1().children(
            [("sim-full", "100%", false), ("sim-small", "50%", true)]
                .into_iter()
                .map(|(id, label, small)| {
                    Button::new(id)
                        .xsmall()
                        .label(label)
                        .when(self.small_screen == small, |b| b.primary())
                        .when(self.small_screen != small, |b| b.ghost())
                        .on_click(cx.listener(move |this, _, _, cx| {
                            this.small_screen = small;
                            cx.notify();
                        }))
                }),
        );
        let refresh = h_flex().gap_1().children(
            [
                ("lcd-off", "即时", 0u32),
                ("lcd-mid", "120 ms", 120),
                ("lcd-slow", "300 ms", 300),
            ]
            .into_iter()
            .map(|(id, label, budget)| {
                Button::new(id)
                    .xsmall()
                    .label(label)
                    .tooltip("假设的整屏刷新时间，局部更新按实际分段数折算")
                    .when(self.refresh_ms == budget, |b| b.primary())
                    .when(self.refresh_ms != budget, |b| b.ghost())
                    .on_click(cx.listener(move |this, _, _, cx| {
                        this.refresh_task = None;
                        this.refresh_queued = false;
                        this.refresh_ms = budget;
                        this.paint_frame(
                            if budget > 0 {
                                Paint::Lcd {
                                    budget: 0,
                                    elapsed: 0,
                                }
                            } else {
                                Paint::Frame(0)
                            },
                            cx,
                        );
                        cx.notify();
                    }))
            }),
        );
        let ratios = [
            ("hud-off", "关闭", 0),
            ("hud-239", "2.39:1", 1),
            ("hud-169", "16:9", 4),
            ("hud-11", "1:1", 5),
        ];
        let guides = div()
            .w_full()
            .grid()
            .grid_cols(4)
            .gap_1()
            .children(ratios.into_iter().map(|(id, label, guide)| {
                Button::new(id)
                    .outline()
                    .xsmall()
                    .label(label)
                    .on_click(cx.listener(move |this, _, _, cx| {
                        if let Some(engine) = this.engine.as_mut() {
                            engine.set_hud_demo(guide, 2, 0);
                            this.tick_frame(16, cx);
                            cx.notify();
                        }
                    }))
            }));
        v_flex()
            .gap_3()
            .child(
                h_flex()
                    .items_center()
                    .justify_between()
                    .child(div().text_size(px(13.)).text_color(muted).child("菜单语言"))
                    .child(languages),
            )
            .child(
                h_flex()
                    .items_center()
                    .justify_between()
                    .child(div().text_size(px(13.)).text_color(muted).child("屏幕缩放"))
                    .child(screen),
            )
            .when(self.engine.is_some(), |el| {
                el.child(
                    v_flex()
                        .gap_2()
                        .child(
                            div()
                                .text_size(px(13.))
                                .text_color(muted)
                                .child("整屏刷新（估算）"),
                        )
                        .child(refresh),
                )
            })
            .child(
                v_flex()
                    .gap_2()
                    .child(div().text_size(px(13.)).text_color(muted).child("参考线"))
                    .child(guides),
            )
    }

    fn file_controls(&self, cx: &mut Context<Self>) -> impl IntoElement + use<> {
        let photos = div().w_full().grid().grid_cols(3).gap_1().children(
            BUILTIN_SAMPLES
                .iter()
                .enumerate()
                .map(|(idx, &(label, _))| {
                    Button::new(("sample", idx))
                        .xsmall()
                        .label(label)
                        .when(self.active_sample == Some(idx), |b| b.primary())
                        .when(self.active_sample != Some(idx), |b| b.outline())
                        .on_click(
                            cx.listener(move |this, _, _, cx| this.select_sample_photo(idx, cx)),
                        )
                }),
        );
        v_flex()
            .mt_auto()
            .gap_2()
            .when(!self.linked, |el| {
                el.child(photos).child(
                    h_flex()
                        .gap_2()
                        .child(
                            Button::new("btn-load-photo")
                                .outline()
                                .small()
                                .flex_1()
                                .label("打开照片")
                                .on_click(
                                    cx.listener(|this, _, _, cx| this.prompt_load_live_photo(cx)),
                                ),
                        )
                        .child(
                            Button::new("btn-load-lut")
                                .outline()
                                .small()
                                .flex_1()
                                .label("载入 LUT")
                                .tooltip("NOVALUTS.BIN / .nlut")
                                .on_click(
                                    cx.listener(|this, _, _, cx| this.prompt_load_lut_pack(cx)),
                                ),
                        )
                        .child(
                            Button::new("btn-load-dll")
                                .ghost()
                                .small()
                                .icon(Icon::new(IconName::Settings))
                                .tooltip("更换模拟器 DLL")
                                .on_click(cx.listener(|this, _, _, cx| this.prompt_load_dll(cx))),
                        ),
                )
            })
            .child(
                Button::new("btn-save-png")
                    .primary()
                    .small()
                    .w_full()
                    .label("保存截图")
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.save_screenshot(cx);
                    })),
            )
    }
}

fn bgra_to_render_image(bgra: Vec<u8>) -> Arc<RenderImage> {
    let buffer = RgbaImage::from_raw(SIM_WIDTH as u32, SIM_HEIGHT as u32, bgra)
        .expect("fixed-size simulator frame");
    Arc::new(RenderImage::new(vec![Frame::new(buffer)]))
}

impl SimulatorApp {
    pub fn check_frame(&self) -> std::io::Result<()> {
        let size = self.lcd_bounds.size;
        let valid_frame = self.frame_image.as_bytes(0).is_some_and(|bytes| {
            bytes.len() == SIM_RGBA_BYTES && bytes.chunks_exact(4).any(|pixel| pixel != &bytes[..4])
        });
        if self.engine.is_none()
            || size.width <= px(0.)
            || size.height <= px(0.)
            || !valid_frame
            || (self.linked && (!self.preview_loaded || self.live_bg.is_none()))
        {
            return Err(std::io::Error::other(format!(
                "Invalid LCD frame {size:?}, {}",
                self.status_msg
            )));
        }
        println!("Simulator UI ready, LCD {size:?}");
        Ok(())
    }
}
pub fn configure_crisp_ui_font(cx: &mut App) {
    #[cfg(target_os = "windows")]
    cx.set_text_rendering_mode(TextRenderingMode::Grayscale);
    let installed = cx.text_system().all_font_names();
    #[cfg(target_os = "windows")]
    let candidates = [
        "Noto Sans SC",
        "Microsoft YaHei UI",
        "Microsoft YaHei",
        "Segoe UI",
    ];
    #[cfg(target_os = "macos")]
    let candidates = ["PingFang SC", ".SystemUIFont"];
    #[cfg(not(any(target_os = "windows", target_os = "macos")))]
    let candidates = ["Noto Sans CJK SC", "Noto Sans", "DejaVu Sans"];

    for name in candidates {
        if installed.iter().any(|f| f.eq_ignore_ascii_case(name)) {
            Theme::global_mut(cx).font_family = name.into();
            break;
        }
    }
}

pub fn open_simulator(
    linked: bool,
    check_ui: bool,
    dll_arg: Option<PathBuf>,
    lut_arg: Option<PathBuf>,
    cx: &mut App,
) -> Task<Result<(AnyWindowHandle, Entity<SimulatorApp>)>> {
    let target = size(px(1200.0), px(680.0));
    let bounds = Bounds::centered(None, target, cx);
    let options = WindowOptions {
        show: !check_ui,
        focus: !check_ui,
        window_bounds: Some(WindowBounds::Windowed(bounds)),
        window_min_size: Some(size(px(1080.0), px(640.0))),
        ..TitleBar::window_options()
    };

    open_window(options, cx, move |window, cx| {
        window.set_window_title("Prismanta Camera Simulator");
        let app = cx.new(move |cx| SimulatorApp::new(linked, dll_arg, lut_arg, cx));
        app.read(cx).focus_handle.clone().focus(window, cx);
        app
    })
}

#[cfg(test)]
mod tests {
    use super::{Dial, DialScroll, ScrollDelta, SimKey, point, px};

    #[test]
    fn simulator_icon_includes_play_badge() {
        let icon = image::load_from_memory(super::SIM_ICON)
            .unwrap()
            .into_rgba8();
        assert_eq!(icon.dimensions(), (96, 96));
        assert_eq!(icon.get_pixel(0, 0)[3], 0);
        assert_eq!(icon.get_pixel(75, 75).0, [255; 4]);
        assert_eq!(icon.get_pixel(63, 75).0, [32, 99, 223, 255]);
    }

    #[test]
    fn wheel_routes_one_detent_and_respects_explicit_dial() {
        let mut wheel = DialScroll::default();
        let lines = |x, y| ScrollDelta::Lines(point(x, y));
        assert_eq!(
            wheel.steps(lines(0., -3.), false, None),
            Some((SimKey::RearNext, 1))
        );
        assert_eq!(
            wheel.steps(lines(3., 0.), true, None),
            Some((SimKey::FrontPrev, 1))
        );
        assert_eq!(
            wheel.steps(lines(0., -1.), true, None),
            Some((SimKey::FrontNext, 1))
        );
        assert_eq!(
            wheel.steps(lines(0., 3.), false, Some(Dial::Front)),
            Some((SimKey::FrontPrev, 1))
        );
    }

    #[test]
    fn trackpad_partial_steps_do_not_cross_dials_or_directions() {
        let mut wheel = DialScroll::default();
        let pixels = |y| ScrollDelta::Pixels(point(px(0.), px(y)));
        assert_eq!(wheel.steps(pixels(24.), false, None), None);
        assert_eq!(wheel.steps(pixels(24.), true, None), None);
        assert_eq!(wheel.steps(pixels(-18.), true, None), None);
        assert_eq!(
            wheel.steps(pixels(-18.), true, None),
            Some((SimKey::FrontNext, 1))
        );
    }
}
