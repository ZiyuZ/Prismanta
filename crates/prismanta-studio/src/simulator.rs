use super::{PrismantaStudio, StudioScreen, StudioState};
use gpui_kit::*;
use prismanta_lut::library::{self, Layout, Resource};
use prismanta_sim::ui::{SimulatorApp, StudioPreview, open_simulator};
use std::time::Duration;

#[derive(Default)]
pub(super) struct Link {
    window: Option<(AnyWindowHandle, WeakEntity<SimulatorApp>)>,
    opening: bool,
    pending: Option<Task<()>>,
}

impl StudioState {
    fn preview_layout(&self) -> Option<(Vec<Resource>, Layout)> {
        let (mut items, mut layout) = self.card_contents();
        layout.auto_apply = true;
        layout.active = match self.screen {
            StudioScreen::Films => self.selected_slot_idx as u16 + 1,
            StudioScreen::Luts => {
                let entry = self.selected_lut()?;
                let r = Self::resource(entry);
                if !items.iter().any(|item| item.id == r.id) {
                    items.push(r.clone());
                }
                let index = layout
                    .quick
                    .iter()
                    .position(|q| q.id == r.id)
                    .unwrap_or_else(|| {
                        let mut slot = r.slot();
                        slot.params.strength = entry.strength;
                        layout.quick.push(slot);
                        layout.quick.len() - 1
                    });
                index as u16 + layout.first_quick()
            }
            _ => return None,
        };
        Some((items, layout))
    }
}

impl PrismantaStudio {
    fn send_preview(&mut self, cx: &mut Context<Self>) {
        let Some(view) = self
            .simulator
            .window
            .as_ref()
            .and_then(|(_, view)| view.upgrade())
        else {
            self.simulator.window = None;
            return;
        };
        let Some((items, layout)) = self.state.preview_layout() else {
            return;
        };
        let pack = match library::preview_card(&items, &layout) {
            Ok(files) => files,
            Err(e) => {
                self.state.set_sync_feedback(e.to_string(), true);
                return;
            }
        };
        let photo = &self.reference_photos[self.state.active_photo_idx];
        let preview = StudioPreview {
            language: self.state.prefs.osd_language,
            pack,
            lut_tab: self.state.screen == StudioScreen::Luts,
            photo: photo.rgb.clone(),
            width: photo.width,
            height: photo.height,
        };
        if let Err(err) = view.update(cx, |sim, cx| sim.follow(preview, cx)) {
            self.state
                .set_sync_feedback(format!("模拟器预览失败 · {err}"), true);
            cx.notify();
        }
    }

    pub(super) fn queue_simulator_update(&mut self, cx: &mut Context<Self>) {
        if self.simulator.window.is_none() {
            return;
        }
        // Coalesce slider events and read the newest state when the timer fires.
        self.simulator.pending = Some(cx.spawn(async move |this, cx| {
            cx.background_executor()
                .timer(Duration::from_millis(65))
                .await;
            let _ = this.update(cx, |studio, cx| studio.send_preview(cx));
        }));
    }

    pub(super) fn show_simulator(&mut self, cx: &mut Context<Self>) {
        if self.simulator.opening {
            return;
        }
        if let Some((handle, _)) = self.simulator.window.as_ref()
            && handle
                .update(cx, |_, window, _| window.activate_window())
                .is_ok()
        {
            self.send_preview(cx);
            return;
        }
        if prismanta_sim::resolve_dll_path(None).is_none() {
            self.state
                .set_sync_feedback("找不到模拟器 DLL，请运行 just sim-build".into(), true);
            cx.notify();
            return;
        }
        self.simulator.opening = true;
        let opened = open_simulator(true, false, None, None, cx);
        cx.spawn(async move |this, cx| {
            let result = opened.await;
            let _ = this.update(cx, |studio, cx| {
                studio.simulator.opening = false;
                match result {
                    Ok((handle, view)) => studio.attach_simulator(handle, &view, cx),
                    Err(err) => {
                        studio
                            .state
                            .set_sync_feedback(format!("模拟器启动失败 · {err}"), true);
                        cx.notify();
                    }
                }
            });
        })
        .detach();
    }

    pub(super) fn attach_simulator(
        &mut self,
        handle: AnyWindowHandle,
        view: &Entity<SimulatorApp>,
        cx: &mut Context<Self>,
    ) {
        self.simulator.window = Some((handle, view.downgrade()));
        self.send_preview(cx);
    }
}

#[cfg(test)]
mod tests {
    use super::{StudioScreen, StudioState};
    #[test]
    fn selection_follows_slot_and_preserves_export_list() {
        let mut state = StudioState::new();
        state.screen = StudioScreen::Films;
        state.selected_slot_idx = 1;
        state.selected_slot_mut().params.wb_warm = -7.;
        let (items, l) = state.preview_layout().unwrap();
        assert_eq!(items.iter().filter(|r| !r.film).count(), state.luts.len());
        assert_eq!(
            items.iter().filter(|r| r.film && r.category != 0).count(),
            state.slots.len()
        );
        assert_eq!(l.active, 2);
        assert_eq!(l.films[1].params.wb_warm, -7.);
        state.remove_film(0);
        state.screen = StudioScreen::Luts;
        let before = state.pack_enabled_luts();
        state.selected_lut_idx = state.luts.iter().rposition(|e| !e.in_camera).unwrap();
        let (_, l) = state.preview_layout().unwrap();
        assert_eq!(l.quick.len(), before.0 + 1);
        assert_eq!(
            l.quick[l.active as usize - state.slots.len() - 1].id,
            StudioState::resource(state.selected_lut().unwrap()).id
        );
        assert_eq!(state.pack_enabled_luts(), before);
    }
}
