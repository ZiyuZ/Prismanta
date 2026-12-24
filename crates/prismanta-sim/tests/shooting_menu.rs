use prismanta_lut::library::{self, Layout};
use prismanta_sim::{SimEngine, SimKey::*};

#[test]
#[ignore = "requires PRISMANTA_TEST_DLL"]
fn gr_films_are_reachable_by_dial_in_their_categories() {
    let dll = std::path::PathBuf::from(std::env::var_os("PRISMANTA_TEST_DLL").unwrap());
    let mut camera = SimEngine::load(&dll, None).unwrap();
    let items = library::builtin_resources();
    for (group, name) in [
        (1, "GR Negative"),
        (2, "GR Positive"),
        (4, "GR Hi-Contrast B&W"),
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
        Set, FrontNext, RearNext, FrontNext, FrontPrev, Fn1, Up, RearNext, Set,
    ] {
        camera.send_key(key);
    }
    let saved = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(saved.active, 2);
    assert_eq!(saved.films[1].variant, 1);
    camera.mount_card(&dir).unwrap();
    for key in [Set, Fn1, Up, RearNext, Back, HalfPress] {
        camera.send_key(key);
    }
    let cancelled = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(cancelled.films, saved.films);
    std::fs::remove_dir_all(dir).unwrap();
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

    // First entry: Films > Negative. The first stock is Classic Neg.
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
    assert!(!camera.is_lut_active(), "Conversion has one LUT");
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
