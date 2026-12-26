//! Read-only bench diagnostics. Polling enumerates devices without opening them.
//! A service attachment gets at most one status inspection, even on failure.
use crate::usb_service::{DEFAULT_TIMEOUT, SERVICE_PID, SERVICE_VID, UsbService};
use std::io::{Read, Seek, SeekFrom, Write};
use std::time::{Duration, Instant};

/// Local timeline. Only connection state, counts and transport errors are recorded.
pub struct UsbLog {
    start: std::time::Instant,
    file: Option<std::fs::File>,
}

impl UsbLog {
    /// Keep diagnostics with the running build, with no fallback to the user profile.
    pub fn beside_executable() -> Self {
        let file = std::env::current_exe().ok().and_then(|exe| {
            std::fs::OpenOptions::new()
                .create(true)
                .append(true)
                .open(exe.with_file_name("usb-watch.log"))
                .ok()
        });
        let mut log = Self {
            start: std::time::Instant::now(),
            file,
        };
        log.record(format_args!("Start {:?}", std::time::SystemTime::now()));
        log
    }

    pub fn record(&mut self, event: impl std::fmt::Display) {
        if let Some(file) = &mut self.file {
            let _ = writeln!(file, "+{} ms {event}", self.start.elapsed().as_millis());
        }
    }
}

/// Display-only history. A previous read is never a live device check or an
/// input to a write operation. Keep the last bounded log tail across restarts.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Progress {
    pub done: usize,
    pub total: usize,
    pub state: ProgressState,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ProgressState {
    Checked,
    Paused,
    Interrupted,
    Installed,
}

#[derive(Default)]
pub struct UsbHistory {
    pub progress: Option<Progress>,
    pub read_timed_out: bool,
}

pub fn is_usb_timeout(detail: &str) -> bool {
    detail.contains("USB timeout") || detail.contains("Bulk IN timeout")
}

impl UsbHistory {
    pub fn last_recorded() -> Option<Self> {
        let path = std::env::current_exe()
            .ok()?
            .with_file_name("usb-watch.log");
        let mut file = std::fs::File::open(path).ok()?;
        let start = file.metadata().ok()?.len().saturating_sub(65536);
        file.seek(SeekFrom::Start(start)).ok()?;
        let mut bytes = Vec::new();
        file.take(65536).read_to_end(&mut bytes).ok()?;
        Some(Self::from_log(&String::from_utf8_lossy(&bytes)))
    }

    fn from_log(log: &str) -> Self {
        let read_timed_out = log
            .lines()
            .rev()
            .filter_map(|line| line.split_once(" ms "))
            .find_map(|(_, message)| {
                if (message.starts_with("Error(") || message.starts_with("Err(Usb("))
                    && message.ends_with(')')
                {
                    Some(is_usb_timeout(message))
                } else if message.starts_with("Verified { ")
                    || message.starts_with("Ok(")
                    || matches!(message, "Storage" | "Multiple" | "Absent")
                {
                    Some(false)
                } else {
                    None
                }
            })
            .unwrap_or(false);
        Self {
            progress: Progress::from_log(log),
            read_timed_out,
        }
    }
}

impl Progress {
    fn from_log(log: &str) -> Option<Self> {
        let mut history: Option<Self> = None;
        for line in log.lines() {
            let Some((_, message)) = line.split_once(" ms ") else {
                continue;
            };
            let number = |field: &str| {
                message
                    .split_once(field)?
                    .1
                    .split([',', ' '])
                    .next()?
                    .parse::<usize>()
                    .ok()
            };
            let Some(total) = number("total: ").filter(|n| *n > 0) else {
                continue;
            };
            let state = if message.starts_with("Ok(Installed { ") && message.ends_with(" })") {
                ProgressState::Installed
            } else if message.starts_with("Verified { ") && message.ends_with(" }") {
                if message.ends_with("installed: true }") {
                    ProgressState::Installed
                } else {
                    ProgressState::Checked
                }
            } else if message.starts_with("Ok(NeedReboot { ") && message.ends_with(" })") {
                if message.ends_with("interrupted: None })") {
                    ProgressState::Paused
                } else {
                    ProgressState::Interrupted
                }
            } else {
                continue;
            };
            let done = if state == ProgressState::Installed {
                total
            } else {
                let Some(n) = number("done: ").filter(|n| *n <= total) else {
                    continue;
                };
                n
            };
            history = Some(Self { done, total, state });
        }
        history
    }
}

pub const INTERVAL: Duration = Duration::from_millis(500);
/// Only bounds the desktop's wait for enumeration. Never cancel an in-flight read.
pub const CONNECTION_WAIT: Duration = Duration::from_secs(30);
const STORAGE_PID: u16 = 0x2372;

#[derive(Debug, PartialEq, Eq, Clone)]
pub enum Observation {
    Absent,
    Storage,
    Multiple,
    DriverRequired,
    DriverInstalling,
    DriverCancelled,
    DriverCleanupFailed,
    DriverFailed(u32),
    DriverRestart,
    ServiceUnavailable,
    ServiceConnected,
    Checking,
    Verified {
        done: usize,
        total: usize,
        installed: bool,
    },
    Error(String),
}

impl Observation {
    fn finishes_check(&self) -> bool {
        !matches!(self, Self::Absent | Self::Checking)
    }
}

#[derive(Debug, PartialEq, Eq)]
enum Connection<T> {
    Absent,
    Storage,
    Multiple,
    Service(T),
}

#[derive(Default)]
pub struct UsbWatch {
    passive: bool,
    previous: Option<Connection<nusb::DeviceId>>,
    scan_error: Option<String>,
    last: Option<Observation>,
}

fn observe<T: Eq>(
    previous: &mut Option<Connection<T>>,
    current: Connection<T>,
    passive: bool,
    inspect: impl FnOnce() -> Observation,
) -> Option<Observation> {
    if previous.as_ref() == Some(&current) {
        return None;
    }
    let event = match &current {
        Connection::Absent => Observation::Absent,
        Connection::Storage => Observation::Storage,
        Connection::Multiple => Observation::Multiple,
        Connection::Service(_) if passive => Observation::ServiceConnected,
        Connection::Service(_) => inspect(),
    };
    *previous = Some(current);
    Some(event)
}

impl UsbWatch {
    pub fn passive() -> Self {
        Self {
            passive: true,
            ..Self::default()
        }
    }

    pub fn run(mut self, stop: std::sync::mpsc::Receiver<()>, mut report: impl FnMut(Observation)) {
        self.run_loop(stop, None, |event| {
            report(event);
            false
        });
    }

    fn run_loop(
        &mut self,
        stop: std::sync::mpsc::Receiver<()>,
        deadline: Option<Instant>,
        mut report: impl FnMut(Observation) -> bool,
    ) {
        while matches!(stop.try_recv(), Err(std::sync::mpsc::TryRecvError::Empty)) {
            let mut finished = false;
            self.poll(|event| finished |= report(event));
            if finished {
                break;
            }
            let delay = next_poll_delay(Instant::now(), deadline);
            if delay.is_zero()
                || !matches!(
                    stop.recv_timeout(delay),
                    Err(std::sync::mpsc::RecvTimeoutError::Timeout)
                )
                || deadline.is_some_and(|end| Instant::now() >= end)
            {
                break;
            }
        }
    }

    /// Wait at most CONNECTION_WAIT for a device, then keep the last Absent report.
    /// The continuous watcher remains available for passive device monitoring.
    pub fn check_once(
        &mut self,
        stop: std::sync::mpsc::Receiver<()>,
        mut report: impl FnMut(Observation),
    ) {
        self.run_loop(stop, Some(Instant::now() + CONNECTION_WAIT), |event| {
            let finished = event.finishes_check();
            report(event);
            finished
        });
    }

    /// Run off the UI thread. Each report is a fresh snapshot, never cumulative.
    pub fn poll(&mut self, mut report: impl FnMut(Observation)) {
        let devices = match nusb::list_devices() {
            Ok(devices) => devices,
            Err(e) => {
                let detail = e.to_string();
                if self.scan_error.as_ref() != Some(&detail) {
                    self.scan_error = Some(detail.clone());
                    report(Observation::Error(detail));
                }
                return;
            }
        };
        let mut cameras = devices.filter(|d| {
            d.vendor_id() == SERVICE_VID && matches!(d.product_id(), SERVICE_PID | STORAGE_PID)
        });
        let first = cameras.next();
        let current = match first.as_ref() {
            None => Connection::Absent,
            Some(_) if cameras.next().is_some() => Connection::Multiple,
            Some(d) if d.product_id() == STORAGE_PID => Connection::Storage,
            Some(d) => Connection::Service(d.id()),
        };
        let recovered = self.scan_error.take().is_some();
        let result = observe(&mut self.previous, current, self.passive, || {
            report(Observation::Checking);
            let info = first.expect("service observation requires an enumerated device");
            match UsbService::open_info(info, DEFAULT_TIMEOUT).and_then(|s| s.inspect_ram_state()) {
                Ok(status) => Observation::Verified {
                    done: status.done_halfwords,
                    total: status.total_halfwords,
                    installed: status.installed,
                },
                Err(e) => Observation::Error(e.to_string()),
            }
        });
        if let Some(event) = result {
            self.last = Some(event.clone());
            report(event);
        } else if recovered && let Some(event) = &self.last {
            report(event.clone());
        }
    }
}

fn next_poll_delay(now: Instant, deadline: Option<Instant>) -> Duration {
    deadline.map_or(INTERVAL, |end| {
        end.saturating_duration_since(now).min(INTERVAL)
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use Connection::*;

    #[test]
    fn read_timeout_does_not_discard_the_last_good_count() {
        let ok = "+3 ms Verified { done: 20, total: 44, installed: false }";
        let log = format!("{ok}\n+2 ms Checking\n+9039 ms Error(\"USB timeout (3000 ms)\")");
        let saved = UsbHistory::from_log(&log);
        assert!(saved.read_timed_out);
        assert_eq!(saved.progress.unwrap().done, 20);
        for line in [
            r#"Error("Bulk IN timeout: 等待响应头超时")"#,
            r#"Err(Usb("Bulk IN timeout"))"#,
        ] {
            let history = UsbHistory::from_log(&format!("{ok}\n+64 ms {line}"));
            assert!(history.read_timed_out);
            assert_eq!(history.progress.unwrap().done, 20);
        }
        assert!(!UsbHistory::from_log(&format!("{log}\n{ok}")).read_timed_out);
    }

    #[test]
    fn waiting_for_a_missing_device_ends_even_without_new_events() {
        let start = Instant::now();
        let end = start + CONNECTION_WAIT;
        assert_eq!(next_poll_delay(start, Some(end)), INTERVAL);
        let last = Duration::from_millis(40);
        assert_eq!(next_poll_delay(end - last, Some(end)), last);
        assert_eq!(next_poll_delay(end, Some(end)), Duration::ZERO);
        assert_eq!(next_poll_delay(end + INTERVAL, Some(end)), Duration::ZERO);
        assert_eq!(next_poll_delay(end + INTERVAL, None), INTERVAL);
    }

    #[test]
    fn one_shot_check_waits_for_a_result_then_stops() {
        assert!(!Observation::Absent.finishes_check());
        assert!(!Observation::Checking.finishes_check());
        for event in [
            Observation::Storage,
            Observation::Multiple,
            Observation::ServiceConnected,
            Observation::Error("disconnected".into()),
            Observation::Verified {
                done: 20,
                total: 44,
                installed: false,
            },
        ] {
            assert!(event.finishes_check());
        }
        let (tx, rx) = std::sync::mpsc::channel();
        tx.send(()).unwrap();
        UsbWatch::default().check_once(rx, |_| panic!("cancelled check"));
    }

    #[test]
    fn progress_is_last_confirmed_not_sum_or_estimate() {
        let log = "+1 ms Verified { done: 0, total: 44, installed: false }\n+2 ms Ok(NeedReboot { done: 20, total: 44, remaining: 24, written_this_session: 20, interrupted: None })\n";
        let saved = Progress::from_log(log).unwrap();
        assert_eq!(
            (saved.done, saved.total, saved.state),
            (20, 44, ProgressState::Paused)
        );
        let same = format!(
            "{log}+3 ms Verified {{ done: 20, total: 44, installed: false }}\n+4 ms Absent\n+5 ms Checking\n"
        );
        assert_eq!(Progress::from_log(&same).unwrap().done, 20);
        assert_eq!(
            Progress::from_log(&format!(
                "{same}+6 ms Verified {{ done: 0, total: 44, installed: false }}"
            ))
            .unwrap()
            .done,
            0
        );
        assert_eq!(
            Progress::from_log(&format!("{same}+6 ms Ok(Installed {{ total: 44 }})"))
                .unwrap()
                .state,
            ProgressState::Installed
        );
        assert_eq!(
            Progress::from_log(&log.replace("interrupted: None", "interrupted: Some(failed)"))
                .unwrap()
                .state,
            ProgressState::Interrupted
        );
        assert_eq!(
            Progress::from_log("+1 ms Verified { done: 50, total: 44, installed: false }"),
            None
        );
    }

    #[test]
    fn cancelled_watch_does_not_even_enumerate() {
        let (tx, rx) = std::sync::mpsc::channel();
        tx.send(()).unwrap();
        UsbWatch::default().run(rx, |_| panic!("unexpected report"));
    }

    #[test]
    fn passive_monitor_never_opens_the_device() {
        let mut previous = None;
        let events: Vec<_> = [Storage, Absent, Service(1), Service(1), Absent]
            .into_iter()
            .filter_map(|state| observe(&mut previous, state, true, || panic!("unexpected open")))
            .collect();
        assert_eq!(
            events,
            [
                Observation::Storage,
                Observation::Absent,
                Observation::ServiceConnected,
                Observation::Absent
            ]
        );
    }

    #[test]
    fn no_service_commands_in_storage_or_ambiguous_state() {
        let mut previous = None;
        for state in [Absent, Storage, Multiple, Absent] {
            assert!(
                observe::<u8>(&mut previous, state, false, || panic!("unexpected open")).is_some()
            );
        }
    }

    #[test]
    fn failed_read_is_not_retried_until_reconnection() {
        let mut previous = None;
        let mut reads = 0;
        for state in [
            Service(1),
            Service(1),
            Absent,
            Service(1),
            Service(2),
            Service(2),
        ] {
            observe(&mut previous, state, false, || {
                reads += 1;
                Observation::Error("disconnected".into())
            });
        }
        assert_eq!(reads, 3);
    }

    #[test]
    fn battery_removal_can_reset_progress() {
        let mut previous = None;
        for done in [20, 0] {
            let status = Observation::Verified {
                done,
                total: 44,
                installed: false,
            };
            assert_eq!(
                observe(&mut previous, Service(1), false, || status.clone()),
                Some(status)
            );
            observe(&mut previous, Absent, false, || unreachable!());
        }
    }
}
