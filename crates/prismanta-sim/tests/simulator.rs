use prismanta_sim::{SIM_RGBA_BYTES, SimEngine, SimKey, SimLang, TouchPhase};
use std::path::{Path, PathBuf};

#[test]
fn every_chinese_menu_character_is_available_on_camera() {
    let menu = concat!(
        include_str!("../../../firmware/core/src/prismanta_core.c"),
        include_str!("../../../firmware/core/src/library.inc"),
        include_str!("../../../firmware/core/src/library_menu.inc")
    );
    let font = include_str!("../../../firmware/core/src/prismanta_ui_font.h");
    let codes: Vec<u32> = font
        .lines()
        .filter_map(|line| line.trim().strip_prefix("{ 0x"))
        .map(|line| u32::from_str_radix(line.split_once('u').unwrap().0, 16).unwrap())
        .collect();
    assert!(codes.windows(2).all(|pair| pair[0] < pair[1]));
    assert!(codes[..95].iter().copied().eq(32..=126));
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
    assert!(engine.is_menu_open() && engine.is_lut_active());
    let mut frame = vec![0; SIM_RGBA_BYTES];
    assert!(engine.render_rgba(0, &mut frame[1..]).is_err());
    assert!(engine.render_bgra(0, &mut frame[1..]).is_err());
    assert!(engine.render_startup_bgra(&mut frame[1..]).is_err());
    assert!(!engine.set_live_bg_rgb(&[0; 2], 1, 1));
    assert!(engine.set_live_bg_rgb(&[100, 20, 200], 1, 1));
    engine.set_lang(SimLang::Chinese);
    engine.send_key(SimKey::Set);
    engine.render_rgba(0, &mut frame).unwrap();
    let mut bgra = vec![0; SIM_RGBA_BYTES];
    engine.render_bgra(33, &mut bgra).unwrap();
    let mut startup = vec![0; SIM_RGBA_BYTES];
    assert_eq!(engine.render_startup_bgra(&mut startup).unwrap(), 1600);
    assert!(startup != bgra);
    engine.render_bgra(0, &mut startup).unwrap();
    assert!(startup == bgra);
    assert!(engine.render_lcd_bgra(&mut startup[1..], 120, 0).is_err());
    assert_eq!(engine.render_lcd_bgra(&mut startup, 0, 0).unwrap(), 0);
    let initial = startup.clone();
    engine.send_key(SimKey::RearNext);
    assert_eq!(engine.render_lcd_bgra(&mut startup, 120, 0).unwrap(), 2);
    assert_eq!(engine.render_lcd_bgra(&mut startup, 120, 16).unwrap(), 0);
    assert!(initial != startup);
    engine.send_key(SimKey::Fn1);
    assert_eq!(engine.render_lcd_bgra(&mut startup, 300, 0).unwrap(), 1);
    let previous = startup.clone();
    assert_eq!(engine.render_lcd_bgra(&mut startup, 300, 150).unwrap(), 1);
    assert!(previous == startup);
    let midway = startup.clone();
    assert_eq!(engine.render_lcd_bgra(&mut startup, 300, 300).unwrap(), 0);
    assert!(midway != startup);
    let final_frame = startup.clone();
    assert_eq!(engine.render_lcd_bgra(&mut startup, 0, 0).unwrap(), 0);
    assert!(final_frame == startup);
    engine.send_key(SimKey::Back);
    engine.send_key(SimKey::RearPrev);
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
    engine.send_key(SimKey::Fn1);
    engine.render_rgba(0, &mut frame).unwrap();
    assert_ne!(frame, bgra);
    engine.send_key(SimKey::Back);
    engine.render_rgba(0, &mut frame).unwrap();
    assert_eq!(frame, bgra, "dial round trip must restore the film screen");
    engine.send_key(SimKey::Back);
    engine.send_key(SimKey::Back);
    assert!(!engine.is_menu_open());
    engine.send_touch(900, 610, TouchPhase::Down);
    engine.send_touch(900, 610, TouchPhase::Up);
    assert!(engine.is_menu_open());
    engine.send_key(SimKey::Set);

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
    assert!(frame == bgra, "failed reload must preserve the open menu");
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
                index: prismanta_lut::library::SLOT_COUNT,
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
    assert!(!engine.is_menu_open() && engine.is_lut_active());
    engine.open_menu();
    for _ in 0..=film.index {
        engine.send_key(SimKey::RearPrev);
    }
    engine.render_rgba(0, &mut bgra).unwrap();
    engine.select(film).unwrap();
    engine.show_original().unwrap();
    assert!(!engine.is_lut_active());
    let mut blank = vec![0; SIM_RGBA_BYTES];
    engine.render_rgba(0, &mut blank).unwrap();
    assert!(
        blank == bgra,
        "original preview must match the no-film option"
    );
    for _ in 0..=film.index {
        engine.send_key(SimKey::RearNext);
    }
    engine.render_rgba(0, &mut blank).unwrap();
    assert!(
        blank == frame,
        "selecting the film again must retain tuning"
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
    engine.send_key(SimKey::Set);
    check_preview_tuning(&mut engine, film);
    drop(engine);
    let mut standalone = SimEngine::load_preview(&dll, None).unwrap();
    standalone.send_key(SimKey::Set);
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
    let untouched = Layout::read(&dir).unwrap().unwrap();
    // Browse LUTs and Settings, then return to Films before closing the menu.
    for key in [FrontNext, FrontNext, FrontPrev, FrontPrev, Back] {
        standalone.send_key(key);
    }
    assert!(!standalone.is_menu_open());
    assert_eq!(Layout::read(&dir).unwrap().unwrap(), untouched);
    standalone.open_menu();
    for _ in 0..4 {
        standalone.idle();
    }
    standalone.send_key(Set);
    // All films are directly reachable. PLAY and the former star hit box
    // must not favorite a film, and long SET must not replace one.
    standalone.send_key(Play);
    standalone.send_key(Manage);
    standalone.send_touch(315, 488, TouchPhase::Down);
    standalone.send_touch(315, 488, TouchPhase::Up);
    for _ in 1..library::SLOT_COUNT {
        standalone.send_key(RearNext);
    }
    for key in [Set, Set, Right, Back, Back] {
        standalone.send_key(key);
    }
    assert!(!standalone.is_menu_open());
    let last = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(last.active as usize, library::SLOT_COUNT);
    assert_eq!(last.films, layout.films);
    standalone.mount_card(&dir).unwrap();
    for key in [Set, RearNext, Set] {
        standalone.send_key(key);
    }
    assert!(!standalone.is_lut_active());
    standalone.open_menu();
    // Applying a library LUT does not pin it. Holding SET toggles Quick
    // membership, and Back leaves the previously committed state intact.
    for key in [Back, Right, Set, FrontNext, RearPrev, RearPrev, Set] {
        standalone.send_key(key);
    }
    let selected = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(selected.quick_count(), layout.quick_count());
    assert!(selected.quick[(selected.active - selected.first_quick()) as usize].unlisted);
    standalone.open_menu();
    for key in [Manage, Back, Set, Manage, Set] {
        standalone.send_key(key);
    }
    let updated = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(updated.quick_count(), layout.quick_count() + 1);
    standalone.open_menu();
    for key in [Manage, Set] {
        standalone.send_key(key);
    }
    let updated = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(updated.quick_count(), layout.quick_count());
    standalone
        .mount_preview(library::preview_card(&items, &layout).unwrap())
        .unwrap();
    for key in [FrontNext, Set, RearNext, Manage, Set] {
        standalone.send_key(key);
    }
    assert_eq!(
        Layout::read(&dir).unwrap().unwrap().revision,
        updated.revision
    );
    let mut missing = library::preview_card(&items, &layout).unwrap();
    missing.remove(&format!("{:08X}.LUT", layout.films[1].id));
    standalone.mount_preview(missing).unwrap();
    standalone.send_key(Set);
    standalone.send_key(RearNext);
    assert!(
        standalone.is_lut_active(),
        "a failed read keeps the previous film"
    );
    let empty = Layout {
        films: layout.films.clone(),
        ..Layout::default()
    };
    standalone
        .mount_preview(library::preview_card(&items, &empty).unwrap())
        .unwrap();
    assert!(!standalone.is_lut_active());
    for key in [Set, RearNext, Set] {
        standalone.send_key(key);
    }
    assert!(standalone.is_lut_active());
    standalone.open_menu();
    // An empty quick list opens All.
    for key in [Back, Right, Set, Right] {
        standalone.send_key(key);
    }
    standalone.render_rgba(0, &mut frame).unwrap();
    assert!(standalone.is_lut_active());
    // Select an imported table beyond both the old resident limit and the u8 boundary.
    let mut all = items.clone();
    let mut custom = items.last().unwrap().record.clone();
    custom.group = 11;
    for i in items.iter().filter(|r| !r.film).count()..326 {
        custom.name = format!("Fixture {i}");
        all.push(library::Resource::lut(custom.clone()));
    }
    custom.name = "Sunrise".into();
    all.push(library::Resource::lut(custom));
    let mut large = Layout {
        films: layout.films.clone(),
        quick: all.iter().filter(|r| !r.film).map(|r| r.slot()).collect(),
        revision: updated.revision,
        ..Default::default()
    };
    assert_eq!(large.quick.len(), 327);
    let last_quick = library::SLOT_COUNT as u16 + large.quick.len() as u16;
    large.active = last_quick;
    library::save(&dir, &all, &large).unwrap();
    standalone.mount_card(&dir).unwrap();
    assert!(standalone.is_lut_active());
    standalone.send_key(Set);
    standalone.send_key(Set);
    assert!(!standalone.is_menu_open());
    assert_eq!(
        Layout::read(&dir).unwrap().unwrap().active,
        last_quick,
        "confirming No film must not clear the active quick LUT"
    );
    standalone.open_menu();
    standalone.send_key(Back);
    standalone.send_key(FrontNext);
    standalone.send_key(Set);
    standalone.send_key(Play);
    let saved = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(saved.active, last_quick);
    assert!(!saved.quick[326].unlisted);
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
    assert!(
        !standalone.is_lut_active(),
        "the next card after the last LUT is No LUT"
    );
    standalone.send_key(Set);
    assert!(!standalone.is_menu_open());
    assert_eq!(Layout::read(&dir).unwrap().unwrap().active, 0);
    standalone.open_menu();
    // Only physical buttons: preview the first LUT, go to Tune, change strength.
    for key in [Right, Fn1, Left, Set] {
        standalone.send_key(key);
    }
    let adjusted = Layout::read(&dir).unwrap().unwrap();
    let first = adjusted.active;
    let index = (first - adjusted.first_quick()) as usize;
    assert_eq!(adjusted.quick[index].params.strength, 95.);
    standalone.open_menu();
    for key in [Fn1, Right, Set] {
        standalone.send_key(key);
    }
    assert!(!standalone.is_menu_open());
    let confirmed = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(confirmed.active, first);
    assert_eq!(confirmed.quick[index].params.strength, 100.);
    standalone.open_menu();
    // Adjust the quick LUT's still grain, then switch to a film and back.
    // Only the selected resource contributes, and each retains its own tuning.
    for key in [Fn1, Up, Right, Right, Right, Set] {
        standalone.send_key(key);
    }
    let tuned = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(
        tuned.quick[index].params.grain,
        prismanta_lut::GrainLevel::High
    );
    assert_eq!(tuned.active, first);
    assert_eq!(tuned.films[0].params.grain, confirmed.films[0].params.grain);
    standalone.open_menu();
    for key in [Back, Left, Set, RearNext, Set] {
        standalone.send_key(key);
    }
    let film_only = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(film_only.active, 1);
    assert_eq!(
        film_only.films[0].params.grain,
        confirmed.films[0].params.grain
    );
    standalone.open_menu();
    for key in [Back, FrontNext, Set, RearNext, Set] {
        standalone.send_key(key);
    }
    let lut_only = Layout::read(&dir).unwrap().unwrap();
    assert_eq!(lut_only.active, first);
    assert_eq!(
        lut_only.quick[index].params.grain,
        prismanta_lut::GrainLevel::High
    );
    standalone.open_menu();
    // From LUTs, select Fn3 + long press, remount and change only the press type.
    for key in [Back, FrontNext, Set, Left, Down, Right, Set] {
        standalone.send_key(key);
    }
    assert_eq!(Layout::read(&dir).unwrap().unwrap().trigger, 10);
    standalone.mount_card(&dir).unwrap();
    for key in [FrontPrev, Set, Down, Right, Set] {
        standalone.send_key(key);
    }
    assert_eq!(Layout::read(&dir).unwrap().unwrap().trigger, 6);

    // A different layout tag must never be rewritten as a current layout.
    let invalid = dir.join("invalid");
    std::fs::create_dir(&invalid).unwrap();
    library::save(&invalid, &items, &layout).unwrap();
    let file = invalid.join(library::DIRECTORY).join("USER1.DAT");
    let mut bytes = std::fs::read(&file).unwrap();
    bytes[..4].copy_from_slice(b"PMS1");
    std::fs::write(&file, &bytes).unwrap();
    assert!(Layout::read(&invalid).is_err());
    assert!(standalone.mount_card(&invalid).is_err());
    assert_eq!(std::fs::read(&file).unwrap(), bytes);
    assert!(!invalid.join(library::DIRECTORY).join("USER0.DAT").exists());
    std::fs::remove_dir_all(dir).unwrap();
}

fn check_preview_tuning(engine: &mut SimEngine, selection: prismanta_sim::Selection) {
    use prismanta_lut::{FilmTuneParams, NlutPack, apply_nlut_film_to_bgra};
    let record = &NlutPack::builtin_films().records[selection.index];
    let mut frame = vec![0; SIM_RGBA_BYTES];
    let center = (320 * 960 + 480) * 4;
    for (rgb, strength, warm, tint, contrast) in [
        ([214, 142, 105], 63, -3, 2, 4),
        ([25, 99, 232], 85, 6, -7, -8),
        ([234, 242, 251], 100, 0, 0, 0),
        ([81, 50, 119], 0, -12, 11, 20),
    ] {
        engine
            .select(prismanta_sim::Selection {
                strength,
                warm,
                tint,
                contrast,
                ..selection
            })
            .unwrap();
        assert!(engine.set_live_bg_rgb(&rgb, 1, 1));
        engine.render_bgra(0, &mut frame).unwrap();
        let mut preview = [0; 4];
        let params = FilmTuneParams {
            strength: strength.into(),
            wb_warm: warm.into(),
            wb_tint: tint.into(),
            contrast: contrast.into(),
            ..Default::default()
        };
        apply_nlut_film_to_bgra(&rgb, 1, record, &params, None, &mut preview);
        assert_eq!(preview, frame[center..center + 4], "{rgb:?}, {params:?}");
    }
}
