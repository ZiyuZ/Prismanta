//! G100D menu shortcut. The binary layout and PRISM.CFG use the same wire IDs.

#[derive(Clone, Copy, Debug, Default, Eq, PartialEq)]
pub enum TriggerKey {
    Fn1,
    Fn2,
    Fn3,
    #[default]
    Fn4,
    Menu,
    Disp,
}

impl TriggerKey {
    pub const ALL: [Self; 6] = [
        Self::Fn1,
        Self::Fn2,
        Self::Fn3,
        Self::Fn4,
        Self::Menu,
        Self::Disp,
    ];

    pub fn label(self) -> &'static str {
        match self {
            Self::Fn1 => "Fn1",
            Self::Fn2 => "Fn2",
            Self::Fn3 => "Fn3",
            Self::Fn4 => "Fn4",
            Self::Menu => "MENU/SET",
            Self::Disp => "DISP",
        }
    }
}

#[derive(Clone, Copy, Debug, Default, Eq, PartialEq)]
pub struct Trigger {
    pub key: TriggerKey,
    pub hold: bool,
}

impl Trigger {
    /// Used when updating a camera that has a boot configuration but no saved library.
    pub fn from_boot_config(root: &std::path::Path) -> std::io::Result<Self> {
        use std::io::{ErrorKind, Read};
        let file = match std::fs::File::open(root.join(crate::CFG_FILENAME)) {
            Ok(file) => file,
            Err(e) if e.kind() == ErrorKind::NotFound => return Ok(Self::default()),
            Err(e) => return Err(e),
        };
        // Match the G100D boot buffer and the last valid assignment.
        let mut bytes = Vec::new();
        file.take(512).read_to_end(&mut bytes)?;
        Ok(String::from_utf8_lossy(&bytes)
            .lines()
            .rev()
            .filter_map(|line| line.split_once('='))
            .filter(|(key, _)| key.trim().eq_ignore_ascii_case("trigger"))
            .find_map(|(_, value)| Self::parse(value))
            .unwrap_or_default())
    }

    // Rows follow TriggerKey::ALL. Columns are short and long press.
    const IDS: [[u8; 2]; 6] = [[4, 1], [5, 9], [6, 10], [0, 11], [7, 2], [8, 3]];
    const NAMES: [&'static str; 12] = [
        "fn4_click",
        "fn1_hold",
        "menu_hold",
        "disp_hold",
        "fn1_click",
        "fn2_click",
        "fn3_click",
        "menu_click",
        "disp_click",
        "fn2_hold",
        "fn3_hold",
        "fn4_hold",
    ];

    pub fn wire_id(self) -> u8 {
        Self::IDS[self.key as usize][self.hold as usize]
    }

    pub fn from_wire(id: u8) -> Option<Self> {
        TriggerKey::ALL.into_iter().find_map(|key| {
            let ids = Self::IDS[key as usize];
            ids.contains(&id).then_some(Self {
                key,
                hold: ids[1] == id,
            })
        })
    }

    pub fn cfg_key(self) -> &'static str {
        Self::NAMES[self.wire_id() as usize]
    }

    pub fn parse(value: &str) -> Option<Self> {
        let id = Self::NAMES
            .iter()
            .position(|name| name.eq_ignore_ascii_case(value.trim()))?;
        Self::from_wire(id as u8)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn shortcuts_round_trip_by_name() {
        for id in 0..12 {
            let shortcut = Trigger::from_wire(id).unwrap();
            assert_eq!(shortcut.wire_id(), id);
            assert_eq!(Trigger::parse(&id.to_string()), None);
            assert_eq!(Trigger::parse(shortcut.cfg_key()), Some(shortcut));
        }
        assert_eq!(Trigger::parse("Fn1"), None);
        assert_eq!(Trigger::default().wire_id(), 0);
        assert_eq!(Trigger::parse("s1_hold"), None);
        assert_eq!(Trigger::from_wire(12), None);
    }
}
