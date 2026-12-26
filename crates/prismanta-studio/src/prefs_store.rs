use std::env;
use std::fs;
use std::path::PathBuf;

use crate::i18n::UiLang;
use crate::state::{BootMode, FnShortcut};

#[derive(Debug, Clone, PartialEq)]
pub struct SavedSlot {
    pub film_id: String,
    pub variant: u8,
    pub strength: f32,
    pub wb_warm: f32,
    pub wb_tint: f32,
    pub contrast: f32,
    pub grain: u8,
    pub photo: u16,
    pub modified: bool,
    pub hidden: bool,
}

#[derive(Debug, Clone, PartialEq)]
pub struct StudioPrefs {
    pub skip_welcome_next: bool,
    pub lang: UiLang,
    pub dark_mode: bool,
    pub boot_mode: BootMode,
    pub trigger: FnShortcut,
    pub slots: Option<Vec<SavedSlot>>,
}

impl Default for StudioPrefs {
    fn default() -> Self {
        Self {
            skip_welcome_next: true,
            lang: UiLang::system(),
            dark_mode: true,
            boot_mode: BootMode::Ram,
            trigger: FnShortcut::default(),
            slots: None,
        }
    }
}

pub fn prefs_path() -> Option<PathBuf> {
    #[cfg(target_os = "windows")]
    {
        let base = env::var_os("APPDATA")?;
        Some(PathBuf::from(base).join("Prismanta").join("studio.json"))
    }
    #[cfg(not(target_os = "windows"))]
    {
        if let Some(xdg) = env::var_os("XDG_CONFIG_HOME")
            && !xdg.is_empty()
        {
            return Some(PathBuf::from(xdg).join("prismanta").join("studio.json"));
        }
        let home = env::var_os("HOME")?;
        Some(
            PathBuf::from(home)
                .join(".config")
                .join("prismanta")
                .join("studio.json"),
        )
    }
}

/// Loads persisted preferences if the config file exists.
/// Returns `None` on first launch (no config file yet).
pub fn load_prefs() -> Option<StudioPrefs> {
    let path = prefs_path()?;
    if !path.is_file() {
        return None;
    }
    let text = fs::read_to_string(path).ok()?;
    Some(parse_prefs_json(&text))
}

/// Persists preferences to the platform config directory, ignoring I/O errors gracefully.
pub fn save_prefs(prefs: &StudioPrefs) {
    let Some(path) = prefs_path() else {
        return;
    };
    if let Some(parent) = path.parent()
        && let Err(err) = fs::create_dir_all(parent)
    {
        let _ = err;
        return;
    }
    let _ = fs::write(path, format_prefs_json(prefs));
}

fn json_escape(s: &str) -> String {
    s.replace('\\', "\\\\").replace('"', "\\\"")
}

fn format_prefs_json(prefs: &StudioPrefs) -> String {
    let lang = match prefs.lang {
        UiLang::Zh => "zh",
        UiLang::En => "en",
    };
    let boot_mode = match prefs.boot_mode {
        BootMode::Ram => "ram",
        BootMode::Flash => "flash",
    };
    let mut out = format!(
        "{{\n  \"skip_welcome_next\": {},\n  \"lang\": \"{lang}\",\n  \"dark_mode\": {},\n  \"boot_mode\": \"{boot_mode}\"",
        prefs.skip_welcome_next, prefs.dark_mode
    );
    out.push_str(&format!(
        ",\n  \"trigger\": \"{}\"",
        prefs.trigger.cfg_key()
    ));
    if let Some(slots) = &prefs.slots {
        out.push_str(",\n  \"slots\": [\n");
        for (i, slot) in slots.iter().enumerate() {
            let film_json = format!("\"{}\"", json_escape(&slot.film_id));
            let comma = if i + 1 < slots.len() { "," } else { "" };
            out.push_str(&format!(
                "    {{\"film_id\": {film_json}, \"variant\": {}, \"strength\": {}, \"wb_warm\": {}, \"wb_tint\": {}, \"contrast\": {}, \"grain\": {}, \"photo\": {}, \"modified\": {}, \"hidden\": {}}}{comma}\n",
                slot.variant, slot.strength, slot.wb_warm, slot.wb_tint, slot.contrast, slot.grain, slot.photo, slot.modified, slot.hidden
            ));
        }
        out.push_str("  ]\n}\n");
    } else {
        out.push_str("\n}\n");
    }
    out
}

fn split_top_level(input: &str, delim: char) -> Vec<&str> {
    let mut parts = Vec::new();
    let mut depth_brace = 0usize;
    let mut depth_bracket = 0usize;
    let mut in_string = false;
    let mut escape = false;
    let mut start = 0usize;

    for (idx, ch) in input.char_indices() {
        if in_string {
            if escape {
                escape = false;
            } else if ch == '\\' {
                escape = true;
            } else if ch == '"' {
                in_string = false;
            }
            continue;
        }
        match ch {
            '"' => in_string = true,
            '{' => depth_brace += 1,
            '}' => depth_brace = depth_brace.saturating_sub(1),
            '[' => depth_bracket += 1,
            ']' => depth_bracket = depth_bracket.saturating_sub(1),
            c if c == delim && depth_brace == 0 && depth_bracket == 0 => {
                parts.push(&input[start..idx]);
                start = idx + ch.len_utf8();
            }
            _ => {}
        }
    }
    if start <= input.len() {
        parts.push(&input[start..]);
    }
    parts
}

fn split_key_value(pair: &str) -> Option<(&str, &str)> {
    let mut in_string = false;
    let mut escape = false;
    for (idx, ch) in pair.char_indices() {
        if in_string {
            if escape {
                escape = false;
            } else if ch == '\\' {
                escape = true;
            } else if ch == '"' {
                in_string = false;
            }
            continue;
        }
        if ch == '"' {
            in_string = true;
        } else if ch == ':' {
            return Some((pair[..idx].trim(), pair[idx + 1..].trim()));
        }
    }
    None
}

fn unquote_json_string(raw: &str) -> Option<String> {
    let inner = raw.strip_prefix('"')?.strip_suffix('"')?;
    let mut out = String::with_capacity(inner.len());
    let mut escape = false;
    for ch in inner.chars() {
        if escape {
            match ch {
                '"' | '\\' | '/' => out.push(ch),
                'n' => out.push('\n'),
                'r' => out.push('\r'),
                't' => out.push('\t'),
                other => out.push(other),
            }
            escape = false;
        } else if ch == '\\' {
            escape = true;
        } else {
            out.push(ch);
        }
    }
    Some(out)
}

fn parse_slots_json(raw: &str) -> Option<Vec<SavedSlot>> {
    let inner = raw.trim().strip_prefix('[')?.strip_suffix(']')?.trim();
    if inner.is_empty() {
        return Some(Vec::new());
    }
    let mut slots = Vec::new();
    for elem in split_top_level(inner, ',') {
        let obj = elem.trim().strip_prefix('{')?.strip_suffix('}')?;
        let mut slot = SavedSlot {
            film_id: String::new(),
            variant: 0,
            strength: 100.0,
            wb_warm: 0.0,
            wb_tint: 0.0,
            contrast: 0.0,
            grain: 0,
            photo: 0,
            modified: false,
            hidden: false,
        };
        for pair in split_top_level(obj, ',') {
            let Some((raw_key, val)) = split_key_value(pair) else {
                continue;
            };
            let key = raw_key.trim_matches('"');
            match key {
                "variant" => slot.variant = val.parse().ok()?,
                "film_id" => slot.film_id = unquote_json_string(val)?,
                "strength" => {
                    if let Ok(v) = val.parse::<f32>() {
                        slot.strength = v;
                    }
                }
                "wb_warm" => {
                    if let Ok(v) = val.parse::<f32>() {
                        slot.wb_warm = v;
                    }
                }
                "wb_tint" => {
                    if let Ok(v) = val.parse::<f32>() {
                        slot.wb_tint = v;
                    }
                }
                "contrast" => {
                    if let Ok(v) = val.parse::<f32>() {
                        slot.contrast = v;
                    }
                }
                "photo" => slot.photo = val.parse().unwrap_or_default(),
                "grain" => {
                    if let Ok(v) = val.parse::<u8>() {
                        slot.grain = v;
                    }
                }
                "hidden" => slot.hidden = val == "true",
                "modified" => match val {
                    "true" => slot.modified = true,
                    "false" => slot.modified = false,
                    _ => {}
                },
                _ => {}
            }
        }
        slots.push(slot);
    }
    Some(slots)
}

fn parse_prefs_json(text: &str) -> StudioPrefs {
    let mut prefs = StudioPrefs::default();
    let trimmed = text.trim();
    let inner = trimmed
        .strip_prefix('{')
        .and_then(|s| s.strip_suffix('}'))
        .unwrap_or(trimmed);

    for pair in split_top_level(inner, ',') {
        let Some((raw_key, val)) = split_key_value(pair) else {
            continue;
        };
        let key = raw_key.trim_matches('"');
        match key {
            "skip_welcome_next" => match val {
                "true" => prefs.skip_welcome_next = true,
                "false" => prefs.skip_welcome_next = false,
                _ => {}
            },
            "lang" => match val.trim_matches('"') {
                "zh" => prefs.lang = UiLang::Zh,
                "en" => prefs.lang = UiLang::En,
                _ => {}
            },
            "dark_mode" => match val {
                "true" => prefs.dark_mode = true,
                "false" => prefs.dark_mode = false,
                _ => {}
            },
            "boot_mode" => match val.trim_matches('"') {
                "ram" => prefs.boot_mode = BootMode::Ram,
                "flash" => prefs.boot_mode = BootMode::Flash,
                _ => {}
            },
            "trigger" => {
                prefs.trigger = FnShortcut::parse(val.trim_matches('"')).unwrap_or_default()
            }
            "slots" => {
                prefs.slots = parse_slots_json(val);
            }
            _ => {}
        }
    }
    prefs
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn removed_film_can_be_added_back_after_restart_with_tuning() {
        let mut state = crate::state::StudioState::new();
        let film = state.slots[1].preset_index;
        state.slots[1].modified = true;
        state.slots[1].params.contrast = 7.;
        assert!(state.remove_film(1));
        let prefs = StudioPrefs {
            slots: Some(state.saved_slots()),
            ..Default::default()
        };
        let mut reopened = crate::state::StudioState::new();
        reopened.restore_slots(&parse_prefs_json(&format_prefs_json(&prefs)).slots.unwrap());
        assert_eq!(reopened.slots.len(), state.slots.len());
        let idx = reopened.add_film(film).unwrap();
        assert_eq!(idx, state.slots.len());
        assert_eq!(reopened.slots[idx].params.contrast, 7.);
        assert!(reopened.slots[idx].modified);
        assert!(reopened.add_film(film).is_none());
    }

    #[test]
    fn saved_language_takes_priority_over_the_system() {
        assert_eq!(parse_prefs_json("{}").lang, UiLang::system());
        assert_eq!(parse_prefs_json(r#"{"lang":"zh"}"#).lang, UiLang::Zh);
        assert_eq!(parse_prefs_json(r#"{"lang":"en"}"#).lang, UiLang::En);
    }

    #[test]
    fn trigger_survives_restart() {
        assert_eq!(parse_prefs_json("{}").trigger, FnShortcut::default());
        for id in 0..12 {
            let prefs = StudioPrefs {
                trigger: FnShortcut::from_wire(id).unwrap(),
                ..Default::default()
            };
            assert_eq!(parse_prefs_json(&format_prefs_json(&prefs)), prefs);
        }
    }
}
