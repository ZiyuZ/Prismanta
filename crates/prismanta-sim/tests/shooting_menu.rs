use prismanta_lut::library::{self, Layout};
use prismanta_sim::{SimEngine, SimKey::*};

#[test]
fn jpeg_preview_respects_bounds_and_uses_highlight_spill() {
    let mut frame = [0u8; 9 * 5 * 4];
    for (i, pixel) in frame.chunks_exact_mut(4).enumerate() {
        pixel.fill(if i % 9 < 4 { 255 } else { 30 });
        pixel[3] = 255;
    }
    let original = frame;
    let tune = prismanta_lut::PhotoTune {
        diffusion: 2,
        halation: 3,
        ..Default::default()
    };
    prismanta_sim::preview_texture(&mut frame, 10, 5, tune);
    prismanta_sim::preview_texture(&mut frame, 9, 5, Default::default());
    assert_eq!(frame, original);
    prismanta_sim::preview_texture(&mut frame, 9, 5, tune);
    assert!(frame[18] > frame[16] && frame[18] > original[18]);
    assert!(frame.chunks_exact(4).all(|p| p[3] == 255));
}

#[test]
#[ignore = "requires PRISMANTA_TEST_DLL"]
fn digital_and_special_films_are_reachable_by_dial() {
    let dll = std::path::PathBuf::from(std::env::var_os("PRISMANTA_TEST_DLL").unwrap());
    let mut camera = SimEngine::load(&dll, None).unwrap();
    let items = library::builtin_resources();
    for (group, name) in [
        (6, "GR Negative"),
        (6, "GR Positive"),
        (6, "GR Hi-Contrast B&W"),
        (6, "X-T3 ProNeg Hi"),
        (7, "Aerochrome IR"),
    ] {
        let stock = items
            .iter()
            .find(|r| r.film && r.record.name == name)
            .unwrap();
        let layout = Layout {
            films: vec![stock.slot()],
            ..Layout::default()
        };
        camera
            .mount_preview(library::preview_card(&items, &layout).unwrap())
            .unwrap();
        camera.send_key(Set);
        assert_eq!(stock.category, group);
        assert!(!camera.is_lut_active());
        camera.send_key(FrontNext); // Empty categories are skipped.
        assert!(camera.is_lut_active(), "{name}");
        camera.send_key(RearNext);
        assert!(!camera.is_lut_active());
        camera.send_key(RearPrev);
        assert!(camera.is_lut_active());
    }
}

#[test]
#[ignore = "requires PRISMANTA_TEST_DLL"]
fn film_group_memory_and_scan_confirmation() {
    let dll = std::path::PathBuf::from(std::env::var_os("PRISMANTA_TEST_DLL").unwrap());
    let mut camera = SimEngine::load(&dll, None).unwrap();
    let dir = std::env::current_exe()
        .unwrap()
        .with_file_name(format!("menu-{}", std::process::id()));
    std::fs::create_dir(&dir).unwrap();
    let mut layout = Layout::default();
    let items = library::InstallSelection {
        all_films: false,
        luts: library::LutSelection::None,
    }
    .resources(&mut layout);
    library::save(&dir, &items, &layout).unwrap();
    camera.mount_card(&dir).unwrap();
    for key in [
        Set, FrontNext, RearNext, RearNext, FrontNext, FrontPrev, Fn1, Up, RearNext, FrontNext,
        FrontNext, FrontNext, FrontNext, FrontNext, RearPrev, FrontNext, RearNext, FrontNext,
        RearNext, FrontNext, RearNext, Set,
    ] {
        camera.send_key(key);
    }
    let saved = Layout::read(&dir).unwrap().unwrap();
    // Portra 400, Gold 200, then Ektar 100. Returning must remember Ektar.
    let ektar_id = library::builtin_resources()[4].id;
    let ektar = saved.films.iter().position(|s| s.id == ektar_id).unwrap();
    assert_eq!(saved.active as usize, ektar + 1);
    assert_eq!(saved.films[ektar].variant, 1);
    assert_eq!(
        saved.films[ektar].params.photo,
        prismanta_lut::PhotoTune {
            shadows: -1,
            highlights: 1,
            diffusion: 1,
            halation: 1,
        }
    );
    camera.mount_card(&dir).unwrap();
    for key in [Set, Fn1, Up, RearNext, Play, Back, HalfPress] {
        camera.send_key(key);
    }
    let cancelled = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(cancelled.films, saved.films);
    std::fs::remove_dir_all(dir).unwrap();
}

#[test]
#[ignore = "requires PRISMANTA_TEST_DLL"]
fn lut_swatches_follow_quick_order_beyond_the_table_cache() {
    let dll = std::path::PathBuf::from(std::env::var_os("PRISMANTA_TEST_DLL").unwrap());
    let mut camera = SimEngine::load(&dll, None).unwrap();
    let items = library::builtin_resources();
    let mut layout = Layout::initial(&items);
    layout.active = 0;
    layout.quick = items
        .iter()
        .rev()
        .filter(|r| !r.film)
        .map(|r| r.slot())
        .collect();
    assert!(layout.quick_count() > 6);
    let mut frame = vec![0; prismanta_sim::SIM_RGBA_BYTES];
    let mut card = library::preview_card(&items, &layout).unwrap();
    camera.mount_preview(card.clone()).unwrap();
    for key in [Right, Set, Fn3] {
        camera.send_key(key);
    }
    assert!(camera.is_lut_active(), "the sixth LUT is on page two");
    camera.render_rgba(0, &mut frame).unwrap();
    let start = 6.min(layout.quick.len() - 5);
    for col in 0..6 {
        let id = layout.quick[start + col - 1].id;
        let lut = items.iter().find(|r| r.id == id).unwrap();
        let rgb = lut.record.sample_rgb([76, 145, 174]);
        let offset = 4 * (438 * 960 + 95 + 146 * col);
        for (pixel, expected) in frame[offset..offset + 3].iter().zip(rgb) {
            assert!(pixel.abs_diff(expected as u8) <= 7, "column {col}");
        }
    }
    // A stale or missing palette must not disable normal selection.
    card.get_mut(library::SWATCHES).unwrap()[4] ^= 1;
    for _ in 0..2 {
        camera.mount_preview(card.clone()).unwrap();
        for key in [Right, Set, Fn3] {
            camera.send_key(key);
        }
        assert!(camera.is_lut_active());
        card.remove(library::SWATCHES);
    }
}

#[test]
#[ignore = "requires PRISMANTA_TEST_DLL"]
fn shoot_resume_and_cancel_without_touch() {
    let dll = std::path::PathBuf::from(std::env::var_os("PRISMANTA_TEST_DLL").unwrap());
    let mut camera = SimEngine::load(&dll, None).unwrap();
    let items = library::builtin_resources();
    let layout = Layout::initial(&items);
    camera
        .mount_preview(library::preview_card(&items, &layout).unwrap())
        .unwrap();

    // First entry: Films > Negative. The first stock is Portra 400.
    for key in [Set, FrontNext, Left, HalfPress] {
        camera.send_key(key);
    }
    assert!(!camera.is_menu_open() && !camera.is_lut_active());
    camera.open_menu();
    camera.send_key(Right);
    assert!(camera.is_lut_active(), "shortcut should resume the picker");
    camera.send_key(Fn1);
    for _ in 0..20 {
        camera.send_key(RearPrev);
    }
    assert!(!camera.is_lut_active());
    camera.send_key(Back);
    assert!(camera.is_menu_open() && camera.is_lut_active());
    camera.send_key(Back);
    assert!(camera.is_menu_open() && !camera.is_lut_active());

    // LUTs > All. The camera can apply an unpinned entry without a dialog.
    for key in [Right, Set, Down, Fn3, RearNext, RearNext, HalfPress] {
        camera.send_key(key);
    }
    assert!(camera.is_lut_active() && !camera.is_menu_open());
    camera.open_menu();
    camera.send_key(Fn2);
    assert!(!camera.is_lut_active(), "previous page should reach No LUT");
    camera.send_key(Back);
    assert!(
        camera.is_lut_active(),
        "Back restores the last confirmed effect"
    );
    camera.send_key(Back);
    assert!(!camera.is_menu_open());

    // The DLL owns one camera. Remount in the same test so scenarios cannot race.
    let mut layout = layout;
    layout.active = 0;
    camera
        .mount_preview(library::preview_card(&items, &layout).unwrap())
        .unwrap();
    for key in [Right, Set, FrontPrev] {
        camera.send_key(key);
    }
    assert!(camera.is_lut_active(), "empty Custom is skipped");
    camera.send_key(RearNext);
    assert!(camera.is_lut_active(), "Conversion includes Linear");
    camera.send_key(RearNext);
    assert!(!camera.is_lut_active(), "Conversion has two LUTs");
    camera.send_key(FrontPrev);
    assert!(camera.is_lut_active(), "Creative precedes Conversion");

    let mut items = items;
    let mut custom = items.last().unwrap().record.clone();
    custom.name = "Test Custom".into();
    custom.group = 11;
    items.push(library::Resource::lut(custom));
    camera
        .mount_preview(library::preview_card(&items, &layout).unwrap())
        .unwrap();
    for key in [Right, Set, FrontPrev] {
        camera.send_key(key);
    }
    assert!(camera.is_lut_active(), "Custom includes unpinned imports");
    camera.send_key(RearNext);
    assert!(!camera.is_lut_active(), "one custom LUT wraps to No LUT");
    camera.send_key(RearPrev);
    assert!(camera.is_lut_active());
}
