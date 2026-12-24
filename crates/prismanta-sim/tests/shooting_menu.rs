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
            .mount_preview(library::preview_card(std::slice::from_ref(stock), &layout).unwrap())
            .unwrap();
        camera.send_key(Set);
        for _ in 0..group {
            assert!(!camera.is_lut_active());
            camera.send_key(FrontNext);
        }
        assert!(camera.is_lut_active(), "{name}");
        camera.send_key(RearNext);
        assert!(!camera.is_lut_active());
        camera.send_key(RearPrev);
        assert!(camera.is_lut_active());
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
    for key in [Right, Set, Down, Fn3, HalfPress] {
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
    for key in [Right, Set, FrontPrev, RearNext] {
        camera.send_key(key);
    }
    assert!(
        !camera.is_lut_active(),
        "empty Custom must not skip to Creative"
    );
    camera.send_key(FrontPrev);
    assert!(camera.is_lut_active(), "Creative is one step before Custom");
    // Back from an empty group must cancel the preview, not exit a hidden tuner.
    for key in [FrontNext, Fn1, Back] {
        camera.send_key(key);
    }
    assert!(
        !camera.is_lut_active(),
        "empty Custom cannot tune a hidden LUT"
    );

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
