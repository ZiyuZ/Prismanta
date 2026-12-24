use prismanta_sim::{SIM_RGBA_BYTES, SimEngine, SimKey, SimLang, TouchPhase};
use std::path::{Path, PathBuf};

#[test]
fn every_chinese_menu_character_is_available_on_camera() {
    let menu = concat!(
        include_str!("../../../firmware/core/src/prismanta_core.c"),
        include_str!("../../../firmware/core/src/library.inc"),
        include_str!("../../../firmware/core/src/library_menu.inc")
    );
    let font = include_str!("../../../firmware/core/src/prismanta_zh_font.h");
    let codes: Vec<u32> = font
        .lines()
        .filter_map(|line| line.trim().strip_prefix("{ 0x"))
        .map(|line| u32::from_str_radix(line.split_once('u').unwrap().0, 16).unwrap())
        .collect();
    assert!(codes.windows(2).all(|pair| pair[0] < pair[1]));
    for ch in menu
        .chars()
        .filter(|ch| ('\u{4e00}'..='\u{9fff}').contains(ch))
    {
        assert!(
            codes.binary_search(&(ch as u32)).is_ok(),
            "missing menu glyph {ch}"
        );
    }
}

#[test]
#[ignore = "just sim-check supplies the freshly built shared library"]
fn preview_and_reloads() {
    let dll = PathBuf::from(std::env::var_os("PRISMANTA_TEST_DLL").unwrap());
    let mut engine = SimEngine::load_preview(&dll, None).unwrap();
    assert!(!engine.needs_timer());
    assert!(engine.is_menu_open() && engine.is_lut_active());
    let mut frame = vec![0; SIM_RGBA_BYTES];
    assert!(engine.render_rgba(0, &mut frame[1..]).is_err());
    assert!(engine.render_bgra(0, &mut frame[1..]).is_err());
    assert!(!engine.set_live_bg_rgb(&[0; 2], 1, 1));
    assert!(engine.set_live_bg_rgb(&[100, 20, 200], 1, 1));
    engine.set_lang(SimLang::Chinese);
    engine.render_rgba(0, &mut frame).unwrap();
    let mut bgra = vec![0; SIM_RGBA_BYTES];
    engine.render_bgra(33, &mut bgra).unwrap();
    for (rgba, b) in frame.chunks_exact(4).zip(bgra.chunks_exact(4)) {
        assert_eq!(b, [rgba[2], rgba[1], rgba[0], rgba[3]]);
    }
    engine.set_lang(SimLang::English);
    engine.render_rgba(0, &mut bgra).unwrap();
    assert_ne!(frame, bgra);
    engine.send_key(SimKey::RearPrev);
    assert!(!engine.is_lut_active());
    engine.send_key(SimKey::RearNext);
    assert!(engine.is_lut_active());
    engine.send_key(SimKey::FrontNext);
    engine.render_rgba(0, &mut frame).unwrap();
    assert_ne!(frame, bgra);
    engine.send_key(SimKey::FrontPrev);
    engine.render_rgba(0, &mut frame).unwrap();
    assert_eq!(frame, bgra, "dial round trip must restore the film screen");
    engine.send_key(SimKey::Back);
    assert!(!engine.is_menu_open());
    engine.send_touch(900, 610, TouchPhase::Down);
    engine.send_touch(900, 610, TouchPhase::Up);
    assert!(engine.is_menu_open());

    let dir = dll
        .parent()
        .unwrap()
        .join(format!("模拟器测试-{}", std::process::id()));
    std::fs::create_dir(&dir).unwrap();
    let path = dir.join("胶片.nlut");
    let builtin = include_bytes!("../../prismanta-lut/assets/builtin_films.nlut");
    std::fs::write(&path, &builtin[..builtin.len() - 1]).unwrap();
    assert!(SimEngine::load_preview(&dll, Some(&path)).is_err());
    engine.render_rgba(0, &mut frame).unwrap();
    assert_eq!(frame, bgra);
    drop(engine);
    std::fs::write(&path, builtin).unwrap();
    let mut engine = SimEngine::load_preview(&dll, Some(Path::new(&path))).unwrap();
    assert!(engine.is_lut_active());
    engine.render_rgba(0, &mut frame).unwrap();
    engine.replace_pack(builtin).unwrap();
    let selection = prismanta_sim::Selection {
        index: 2,
        lut_tab: true,
        strength: 63,
        warm: -3,
        tint: 2,
        contrast: 4,
        grain: 2,
    };
    engine.select(selection).unwrap();
    engine.render_rgba(0, &mut bgra).unwrap();
    assert_ne!(frame, bgra);
    assert!(
        engine
            .select(prismanta_sim::Selection {
                index: 21,
                ..selection
            })
            .is_err()
    );
    engine.render_rgba(0, &mut frame).unwrap();
    assert_eq!(frame, bgra);
    let film = prismanta_sim::Selection {
        lut_tab: false,
        ..selection
    };
    engine.select(film).unwrap();
    engine.render_rgba(0, &mut frame).unwrap();
    engine.send_key(SimKey::Set);
    engine.render_rgba(0, &mut bgra).unwrap();
    engine.select(film).unwrap();
    engine.show_original().unwrap();
    assert!(!engine.is_lut_active());
    let mut blank = vec![0; SIM_RGBA_BYTES];
    engine.render_rgba(0, &mut blank).unwrap();
    assert_eq!(blank, bgra, "empty Studio slot must match camera SET");
    engine.send_key(SimKey::Set);
    engine.render_rgba(0, &mut blank).unwrap();
    assert_eq!(
        blank, frame,
        "SET must restore the previous film and tuning"
    );
    engine.replace_pack(builtin).unwrap();
    engine
        .select(prismanta_sim::Selection {
            index: 0,
            lut_tab: false,
            strength: 90,
            warm: 0,
            tint: 0,
            contrast: 0,
            grain: 0,
        })
        .unwrap();
    engine.render_rgba(0, &mut frame).unwrap();
    drop(engine);
    let mut standalone = SimEngine::load_preview(&dll, None).unwrap();
    standalone.render_rgba(0, &mut bgra).unwrap();
    assert_eq!(
        frame, bgra,
        "same settings must produce the same camera framebuffer"
    );
    use SimKey::*;
    use prismanta_lut::library::{self, Layout};
    let items = library::builtin_resources();
    let layout = Layout::initial(&items);
    library::save(&dir, &items, &layout).unwrap();
    standalone.mount_card(&dir).unwrap();
    for _ in 0..4 {
        standalone.idle();
    }
    for key in [
        Manage, Set, RearNext, Set, FrontNext, FrontNext, RearNext, Set, RearNext, Set, FrontPrev,
        FrontPrev, Manage, RearNext, Set, RearPrev, Set,
    ] {
        standalone.send_key(key);
    }
    let updated = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(updated.films[0].id, 0);
    assert_eq!(updated.films[11].id, items[1].id);
    assert_eq!(updated.films[11].params.wb_warm, 1.);
    assert_eq!(updated.active, 12);
    standalone.mount_card(&dir).unwrap();
    for key in [Manage, RearPrev, RearPrev, Set] {
        standalone.send_key(key);
    }
    assert_eq!(
        Layout::read(&dir).unwrap().unwrap().films[11]
            .params
            .wb_warm,
        0.
    );
    for key in [Manage, RearPrev, Set, FrontNext, Manage, Set, Set] {
        standalone.send_key(key);
    }
    let updated = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(updated.films[11].id, 0);
    assert_eq!(updated.quick.len(), layout.quick.len() + 1);
    for key in [Manage, RearPrev, Set] {
        standalone.send_key(key);
    }
    let updated = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(updated.quick.len(), layout.quick.len());
    standalone
        .mount_preview(library::preview_card(&items, &layout).unwrap())
        .unwrap();
    for key in [Manage, RearPrev, Set] {
        standalone.send_key(key);
    }
    assert_eq!(
        Layout::read(&dir).unwrap().unwrap().revision,
        updated.revision
    );
    let mut missing = library::preview_card(&items, &layout).unwrap();
    missing.remove(&format!("{:08X}.LUT", items[1].id));
    standalone.mount_preview(missing).unwrap();
    for key in [Manage, Set, RearNext, Set, Back] {
        standalone.send_key(key);
    }
    assert!(
        standalone.is_lut_active(),
        "a failed replacement keeps the old film"
    );
    let empty = Layout::default();
    standalone
        .mount_preview(library::preview_card(&items, &empty).unwrap())
        .unwrap();
    assert!(!standalone.is_lut_active());
    for key in [RearNext, Set, FrontNext, Set] {
        standalone.send_key(key);
    }
    assert!(standalone.is_lut_active());
    for key in [FrontNext, Set, FrontNext, Set] {
        standalone.send_key(key);
    }
    standalone.render_rgba(0, &mut frame).unwrap();
    assert!(standalone.is_lut_active());
    // Select an imported table beyond both the old resident limit and the u8 boundary.
    let mut all = items.clone();
    let mut custom = items.last().unwrap().record.clone();
    custom.name = "Sunrise".into();
    custom.group = 11;
    all.push(library::Resource::lut(custom));
    let mut large = Layout {
        quick: all.iter().filter(|r| !r.film).map(|r| r.slot()).collect(),
        revision: updated.revision,
        ..Default::default()
    };
    assert_eq!(large.quick.len(), 327);
    large.active = 339;
    library::save(&dir, &all, &large).unwrap();
    standalone.mount_card(&dir).unwrap();
    assert!(standalone.is_lut_active());
    standalone.send_key(FrontNext);
    standalone.send_key(Play);
    let saved = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(saved.active, 339);
    assert!(saved.quick[326].favorite);
    assert_eq!(
        library::load_resources(&dir)
            .unwrap()
            .last()
            .unwrap()
            .record
            .name,
        "Sunrise"
    );
    standalone.send_key(RearNext);
    standalone.send_key(Play);
    assert_eq!(Layout::read(&dir).unwrap().unwrap().active, 13);
    std::fs::remove_dir_all(dir).unwrap();
}
