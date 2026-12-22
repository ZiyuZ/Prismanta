use gpui_kit::component::{
    ActiveTheme,
    button::{Button, ButtonVariants},
    label::Label,
};
use gpui_kit::*;
use prismanta_flash::CameraModel;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum StudioTab {
    Simulator,
    LutManager,
    Flasher,
}

struct PrismantaStudio {
    active_tab: StudioTab,
    target_model: CameraModel,
}

impl PrismantaStudio {
    fn new() -> Self {
        Self {
            active_tab: StudioTab::Simulator,
            target_model: CameraModel::LumixG100D,
        }
    }

    fn nav_button(
        &self,
        id: &'static str,
        label: &'static str,
        tab: StudioTab,
        cx: &mut Context<Self>,
    ) -> impl IntoElement {
        let btn = Button::new(id)
            .label(label)
            .on_click(cx.listener(move |this, _, _, cx| {
                this.active_tab = tab;
                cx.notify();
            }));

        if self.active_tab == tab {
            btn.primary()
        } else {
            btn.ghost()
        }
    }
}

impl Render for PrismantaStudio {
    fn render(&mut self, _: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let bg = cx.theme().background;
        let fg = cx.theme().foreground;
        let border = cx.theme().border;
        let content_title = match self.active_tab {
            StudioTab::Simulator => format!(
                "Camera Simulator ({}x{} Canvas)",
                prismanta_sim::SIM_WIDTH,
                prismanta_sim::SIM_HEIGHT,
            ),
            StudioTab::LutManager => format!(
                "LUT Manager ({}^3 Camera Grid)",
                prismanta_lut::CAMERA_LUT_GRID_SIZE,
            ),
            StudioTab::Flasher => format!("Camera Flasher ({:?})", self.target_model),
        };

        div()
            .flex()
            .size_full()
            .bg(bg)
            .text_color(fg)
            .child(
                div()
                    .flex()
                    .flex_col()
                    .w(px(220.0))
                    .h_full()
                    .p_4()
                    .gap_2()
                    .border_r_1()
                    .border_color(border)
                    .child(Label::new("Prismanta Studio"))
                    .child(self.nav_button("nav-sim", "Simulator", StudioTab::Simulator, cx))
                    .child(self.nav_button("nav-lut", "LUT Manager", StudioTab::LutManager, cx))
                    .child(self.nav_button("nav-flash", "Camera Flasher", StudioTab::Flasher, cx)),
            )
            .child(
                div()
                    .flex()
                    .flex_col()
                    .flex_1()
                    .h_full()
                    .p_6()
                    .gap_4()
                    .child(Label::new(content_title))
                    .child(
                        div()
                            .flex()
                            .flex_1()
                            .items_center()
                            .justify_center()
                            .rounded_md()
                            .border_1()
                            .border_color(border)
                            .child(Label::new(match self.active_tab {
                                StudioTab::Simulator => {
                                    "960x640 RGBA camera framebuffer viewport (ready for prismanta-sim)"
                                }
                                StudioTab::LutManager => {
                                    "Drop .cube LUTs, preview colors, and pack NOVALUTS.BIN"
                                }
                                StudioTab::Flasher => {
                                    "Safe RAM / Flash installation and stock firmware restore"
                                }
                            })),
                    ),
            )
    }
}

fn main() {
    application()
        .with_assets(assets::Assets)
        .run(|cx| {
            init(cx);
            open_window(WindowOptions::default(), cx, |window, cx| {
                window.set_window_title("Prismanta Studio");
                cx.new(|_| PrismantaStudio::new())
            })
            .detach_and_log_err(cx);
        });
}
