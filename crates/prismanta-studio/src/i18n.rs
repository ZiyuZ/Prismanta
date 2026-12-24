use prismanta_sim::SimLang;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum UiLang {
    Zh,
    En,
}

impl From<SimLang> for UiLang {
    fn from(lang: SimLang) -> Self {
        match lang {
            SimLang::Chinese => Self::Zh,
            SimLang::English => Self::En,
        }
    }
}

impl From<UiLang> for SimLang {
    fn from(lang: UiLang) -> Self {
        match lang {
            UiLang::Zh => Self::Chinese,
            UiLang::En => Self::English,
        }
    }
}

impl UiLang {
    pub fn system() -> Self {
        SimLang::system().into()
    }

    pub fn install_firmware(self) -> &'static str {
        t(self, "安装 Prismanta 固件", "Install Prismanta firmware")
    }

    pub fn toggle(self) -> Self {
        match self {
            Self::Zh => Self::En,
            Self::En => Self::Zh,
        }
    }

    pub fn toggle_label(self) -> &'static str {
        match self {
            Self::Zh => "EN",
            Self::En => "中文",
        }
    }

    pub fn toggle_tooltip(self) -> &'static str {
        match self {
            Self::Zh => "Switch to English",
            Self::En => "切换为简体中文",
        }
    }
}

#[inline]
pub fn t(lang: UiLang, zh: &'static str, en: &'static str) -> &'static str {
    match lang {
        UiLang::Zh => zh,
        UiLang::En => en,
    }
}
