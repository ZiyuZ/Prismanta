use crate::{
    PrismantaStudio,
    state::{LutEntry, StudioState},
};
use std::path::Path;
use std::sync::Arc;

use gpui_kit::*;
use image::{Frame, RgbaImage};
use prismanta_lut::{
    FilmTuneParams, LutInputBase, NlutRecord, apply_nlut_film_to_bgra, library::Slot, rgb_to_bgra,
};

const SAMPLE_STREET_JPG: &[u8] = include_bytes!("../assets/samples/street.jpg");
const SAMPLE_PORTRAIT_JPG: &[u8] = include_bytes!("../assets/samples/portrait.jpg");
const SAMPLE_LANDSCAPE_JPG: &[u8] = include_bytes!("../assets/samples/landscape.jpg");
const G100D_HERO_PNG: &[u8] = include_bytes!("../assets/g100d_hero.png");

#[derive(Debug, Clone)]
pub struct ReferencePhoto {
    pub name: String,
    pub width: u32,
    pub height: u32,
    pub rgb: Arc<[u8]>,
    pub original: Arc<RenderImage>,
}

impl ReferencePhoto {
    pub fn load_from_bytes(name: impl Into<String>, bytes: &[u8]) -> Result<Self, String> {
        let img = image::load_from_memory(bytes).map_err(|e| format!("无法解码图片: {e}"))?;
        Ok(Self::from_dynamic_image(name.into(), img))
    }

    pub fn load_from_path(path: &Path) -> Result<Self, String> {
        let img = image::open(path).map_err(|e| format!("无法打开图片: {e}"))?;
        let name = path
            .file_name()
            .and_then(|s| s.to_str())
            .unwrap_or("Local")
            .to_string();
        Ok(Self::from_dynamic_image(name, img))
    }

    fn from_dynamic_image(name: String, img: image::DynamicImage) -> Self {
        let max_w = 720u32;
        let max_h = 480u32;
        let resized = if img.width() > max_w || img.height() > max_h {
            img.thumbnail(max_w, max_h)
        } else {
            img
        };
        let rgb_img = resized.to_rgb8();
        let (width, height) = rgb_img.dimensions();
        Self::from_rgb(name, width, height, rgb_img.into_raw())
    }

    fn from_rgb(name: String, width: u32, height: u32, rgb: Vec<u8>) -> Self {
        let mut bgra = vec![0; (width * height * 4) as usize];
        rgb_to_bgra(&rgb, &mut bgra);
        Self {
            name,
            width,
            height,
            rgb: rgb.into(),
            original: bgra_to_render_image(width, height, bgra),
        }
    }
}

// Jobs own their input so no UI entity or graphics context crosses threads.
pub enum Grade {
    Film(NlutRecord, FilmTuneParams),
    Lut(LutEntry, Arc<[Slot]>),
}

pub const HOME_ITEMS: usize = 4;

#[derive(Default)]
pub(crate) struct HomePreviews {
    keys: Vec<(String, LutInputBase, f32, prismanta_lut::PhotoTune)>,
    saved: Arc<[Slot]>,
    pub images: Vec<Arc<RenderImage>>,
    task: Option<Task<()>>,
}

impl HomePreviews {
    #[cfg(feature = "snapshots")]
    pub fn loading(&self) -> bool {
        self.images.len() != self.keys.len()
    }

    pub fn invalidate(&mut self, cx: &mut App) {
        self.task = None;
        self.keys.clear();
        for old in self.images.drain(..) {
            cx.drop_image(old, None);
        }
    }
}

impl PrismantaStudio {
    // Keep the home strip independent of the editor's choice of reference photo.
    pub(crate) fn refresh_home_previews(&mut self, cx: &mut Context<Self>) {
        let quick = self
            .state
            .luts
            .iter()
            .filter(|entry| entry.in_camera && entry.visible())
            .take(HOME_ITEMS);
        let previews = &mut self.home_previews;
        if previews.saved.as_ref() == self.state.saved_lut_slots()
            && quick
                .clone()
                .map(|e| (e.id.as_str(), e.input_base, e.strength, e.photo))
                .eq(previews
                    .keys
                    .iter()
                    .map(|(id, base, strength, photo)| (id.as_str(), *base, *strength, *photo)))
        {
            return;
        }
        previews.invalidate(cx);
        previews.keys = quick
            .clone()
            .map(|e| (e.id.clone(), e.input_base, e.strength, e.photo))
            .collect();
        if previews.keys.is_empty() {
            return;
        }
        previews.saved = self.state.saved_lut_slots().into();
        let grades = quick
            .map(|entry| Grade::Lut(entry.clone(), previews.saved.clone()))
            .collect::<Vec<_>>();
        let photo = self
            .reference_photos
            .get(1)
            .unwrap_or(&self.reference_photos[0])
            .clone();
        previews.task = Some(cx.spawn(async move |view, cx| {
            let images = cx
                .background_executor()
                .spawn(async move {
                    let source = image::ImageBuffer::<image::Rgb<u8>, _>::from_raw(
                        photo.width,
                        photo.height,
                        photo.rgb.as_ref(),
                    )
                    .expect("decoded reference photo");
                    let small = image::imageops::thumbnail(
                        &source,
                        240,
                        (240 * photo.height / photo.width).max(1),
                    );
                    let reference = ReferencePhoto::from_rgb(
                        photo.name,
                        small.width(),
                        small.height(),
                        small.into_raw(),
                    );
                    grades
                        .into_iter()
                        .map(|grade| {
                            PreviewJob {
                                photo: reference.clone(),
                                grade,
                            }
                            .render()
                        })
                        .collect()
                })
                .await;
            let _ = view.update(cx, |studio, cx| {
                studio.home_previews.images = images;
                cx.notify();
            });
        }));
    }
}

pub struct PreviewJob {
    pub photo: ReferencePhoto,
    pub grade: Grade,
}

impl PreviewJob {
    pub fn render(self) -> Arc<RenderImage> {
        let ReferencePhoto {
            width, height, rgb, ..
        } = self.photo;
        let mut pixels = vec![0; (width * height * 4) as usize];
        let (record, params) = match self.grade {
            Grade::Film(record, params) => (record, params),
            Grade::Lut(entry, saved) => {
                // Convert on the preview worker using the same table and slot as USB sync.
                let resource = StudioState::resource(&entry);
                let slot = entry.camera_slot(&resource, &saved);
                (resource.record, slot.params)
            }
        };
        apply_nlut_film_to_bgra(&rgb, width, &record, &params, None, &mut pixels);
        if params.strength > 0. {
            prismanta_sim::preview_texture(&mut pixels, width, height, params.photo);
        }
        bgra_to_render_image(width, height, pixels)
    }
}

pub(crate) fn bgra_to_render_image(width: u32, height: u32, bgra: Vec<u8>) -> Arc<RenderImage> {
    let buffer = RgbaImage::from_raw(width, height, bgra)
        .unwrap_or_else(|| RgbaImage::new(width.max(1), height.max(1)));
    let frame = Frame::new(buffer);
    Arc::new(RenderImage::new(vec![frame]))
}

pub fn load_g100d_hero_image() -> Arc<RenderImage> {
    if let Ok(img) = image::load_from_memory(G100D_HERO_PNG) {
        let rgba = img.to_rgba8();
        let (w, h) = rgba.dimensions();
        let mut bgra = rgba.into_raw();
        // Convert RGBA -> BGRA while preserving true transparent alpha channel
        for px in bgra.chunks_exact_mut(4) {
            px.swap(0, 2);
        }
        bgra_to_render_image(w, h, bgra)
    } else {
        bgra_to_render_image(1, 1, vec![0, 0, 0, 0])
    }
}

/// Loads the 3 embedded real reference photographs (architecture, portrait, landscape).
pub fn builtin_reference_photos() -> Vec<ReferencePhoto> {
    let mut photos = Vec::with_capacity(3);
    if let Ok(p) = ReferencePhoto::load_from_bytes("建筑", SAMPLE_STREET_JPG) {
        photos.push(p);
    }
    if let Ok(p) = ReferencePhoto::load_from_bytes("人像", SAMPLE_PORTRAIT_JPG) {
        photos.push(p);
    }
    if let Ok(p) = ReferencePhoto::load_from_bytes("风光", SAMPLE_LANDSCAPE_JPG) {
        photos.push(p);
    }
    if photos.is_empty() {
        photos.push(ReferencePhoto::from_rgb(
            "Gray".into(),
            16,
            16,
            vec![128; 16 * 16 * 3],
        ));
    }
    photos
}

#[cfg(test)]
mod tests {
    use super::{FilmTuneParams, Grade, PreviewJob, ReferencePhoto};

    #[test]
    fn imported_cube_previews_the_card_table_and_saved_tuning() {
        use crate::state::{LutEntry, LutSource, StudioState};
        use prismanta_lut::{GrainLevel, Lut3D, LutInputBase};
        use std::sync::Arc;

        let photo = ReferencePhoto::from_rgb("test".into(), 2, 1, vec![208, 92, 60, 27, 74, 194]);
        let cube = Arc::new(Lut3D::from_transform("test", 33, |[r, g, b]| {
            [r * r, g.sqrt(), 1. - b]
        }));
        for input_base in [LutInputBase::Standard, LutInputBase::VLogL] {
            let entry = LutEntry {
                id: "test".into(),
                name: "test".into(),
                group: 11,
                source: LutSource::Cube(cube.clone()),
                input_base,
                strength: 65.,
                grain: GrainLevel::Off,
                photo: Default::default(),
                in_camera: true,
            };
            let resource = StudioState::resource(&entry);
            let mut saved = resource.slot();
            saved.params.wb_warm = 6.;
            saved.params.wb_tint = -3.;
            saved.params.contrast = 10.;
            let render = |grade| {
                PreviewJob {
                    photo: photo.clone(),
                    grade,
                }
                .render()
            };
            let imported = render(Grade::Lut(entry.clone(), Arc::from([saved])));
            let untuned = render(Grade::Lut(entry, Arc::from([])));
            saved.params.strength = 65.;
            let card = render(Grade::Film(resource.record, saved.params));
            assert_eq!(imported.as_bytes(0), card.as_bytes(0));
            assert_ne!(imported.as_bytes(0), untuned.as_bytes(0));
        }
    }

    #[test]
    fn preview_strength_applies_across_the_entire_frame() {
        let photo = ReferencePhoto::from_rgb("test".into(), 2, 1, vec![208, 92, 60, 208, 92, 60]);
        let preset = prismanta_lut::NlutPack::builtin_films().records.remove(0);
        let render = |strength| {
            PreviewJob {
                photo: photo.clone(),
                grade: Grade::Film(
                    preset.clone(),
                    FilmTuneParams {
                        strength,
                        grain: prismanta_lut::GrainLevel::Off,
                        ..Default::default()
                    },
                ),
            }
            .render()
        };
        assert_eq!(render(0.).as_bytes(0), photo.original.as_bytes(0));
        let full = render(100.);
        let pixels = full.as_bytes(0).unwrap();
        assert_ne!(pixels, photo.original.as_bytes(0).unwrap());
        assert_eq!(pixels[..4], pixels[4..]);
    }
}
