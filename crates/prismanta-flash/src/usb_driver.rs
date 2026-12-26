//! Windows service-mode detection. CM sees devices even without a function driver.
//! Opening claims the bulk interface only. Camera commands require a separate confirmation.
use crate::{
    usb_service::UsbService,
    usb_watch::{CONNECTION_WAIT, INTERVAL, Observation},
};
use std::{
    io,
    os::windows::{ffi::OsStrExt, fs::OpenOptionsExt},
    ptr::null_mut,
    sync::mpsc::Receiver,
    time::{Duration, Instant},
};
use windows_sys::{
    Win32::{
        Devices::DeviceAndDriverInstallation::*,
        Foundation::*,
        System::{Com::*, Threading::*},
        UI::Shell::*,
    },
    core::w,
};

pub const SERVICE_ID: &str = r"USB\VID_04DA&PID_2370";
const STORAGE_ID: &str = r"USB\VID_04DA&PID_2372";
pub const CLEANUP_FAILED: u32 = 0xe001_0001;

#[derive(Debug, PartialEq, Eq, Clone, Copy)]
pub enum Device {
    Absent,
    Storage,
    Multiple,
    NeedsDriver,
    WinUsb,
}

fn identify(ids: &[u16], service: &str) -> Device {
    for id in ids.split(|&c| c == 0) {
        let id = String::from_utf16_lossy(id);
        if id.eq_ignore_ascii_case(STORAGE_ID) {
            return Device::Storage;
        }
        if id.eq_ignore_ascii_case(SERVICE_ID) {
            return if service.eq_ignore_ascii_case("WinUSB") {
                Device::WinUsb
            } else {
                Device::NeedsDriver
            };
        }
    }
    Device::Absent
}

fn merge(old: Device, new: Device) -> Device {
    match (old, new) {
        (Device::Absent, d) | (d, Device::Absent) => d,
        _ => Device::Multiple,
    }
}

fn check(code: CONFIGRET) -> io::Result<()> {
    if code == CR_SUCCESS {
        Ok(())
    } else {
        Err(io::Error::other(format!("CM {code:#x}")))
    }
}

fn property(node: u32, key: u32) -> io::Result<Vec<u16>> {
    let mut data = vec![0u16; 1024];
    let mut len = (data.len() * 2) as u32;
    // SAFETY: CM receives the byte capacity of the aligned UTF-16 buffer.
    let code = unsafe {
        CM_Get_DevNode_Registry_PropertyW(
            node,
            key,
            null_mut(),
            data.as_mut_ptr().cast(),
            &mut len,
            0,
        )
    };
    if code == CR_NO_SUCH_VALUE && key == CM_DRP_SERVICE {
        return Ok(Vec::new());
    }
    check(code)?;
    data.truncate(len as usize / 2);
    Ok(data)
}

pub fn detect() -> io::Result<Device> {
    let flags = CM_GETIDLIST_FILTER_ENUMERATOR | CM_GETIDLIST_FILTER_PRESENT;
    let mut len = 0;
    // SAFETY: the list length is in UTF-16 units, including the MULTI_SZ terminators.
    unsafe {
        check(CM_Get_Device_ID_List_SizeW(&mut len, w!("USB"), flags))?;
    }
    let mut list = vec![0u16; len as usize];
    unsafe {
        check(CM_Get_Device_ID_ListW(
            w!("USB"),
            list.as_mut_ptr(),
            len,
            flags,
        ))?;
    }
    let mut found = Device::Absent;
    for instance in list.split_inclusive(|&c| c == 0) {
        // Narrow the scan before reading properties. Only exact hardware IDs qualify.
        let name = String::from_utf16_lossy(instance).to_ascii_uppercase();
        if !(name.starts_with(SERVICE_ID) || name.starts_with(STORAGE_ID))
            || instance.last() != Some(&0)
        {
            continue;
        }
        let mut node = 0;
        unsafe {
            check(CM_Locate_DevNodeW(
                &mut node,
                instance.as_ptr(),
                CM_LOCATE_DEVNODE_NORMAL,
            ))?;
        }
        let ids = property(node, CM_DRP_HARDWAREID)?;
        let service = property(node, CM_DRP_SERVICE)?;
        found = merge(
            found,
            identify(
                &ids,
                String::from_utf16_lossy(&service).trim_end_matches('\0'),
            ),
        );
    }
    Ok(found)
}

pub fn open_for_activation() -> Result<UsbService, crate::FlashError> {
    if !matches!(detect(), Ok(Device::WinUsb)) {
        return Err(crate::FlashError::Usb("USB device changed".into()));
    }
    UsbService::open()
}

fn probe(device: Device, open: impl FnOnce() -> bool) -> Observation {
    match device {
        Device::Absent => Observation::Absent,
        Device::Storage => Observation::Storage,
        Device::Multiple => Observation::Multiple,
        Device::NeedsDriver => Observation::DriverRequired,
        Device::WinUsb if open() => Observation::ServiceConnected,
        Device::WinUsb => Observation::ServiceUnavailable,
    }
}

pub fn wait_for_service(stop: Receiver<()>, installed: bool) -> Observation {
    let start = Instant::now();
    let limit = if installed {
        Duration::from_secs(15)
    } else {
        CONNECTION_WAIT
    };
    let mut first_seen = None;
    loop {
        let event = match detect() {
            Ok(device) => probe(device, || UsbService::open().is_ok()),
            Err(e) => Observation::Error(e.to_string()),
        };
        // Give PnP time to start an existing binding, including on a new USB port.
        let wait = match event {
            Observation::Absent => true,
            Observation::DriverRequired
            | Observation::ServiceUnavailable
            | Observation::Error(_) => {
                installed
                    || first_seen.get_or_insert_with(Instant::now).elapsed()
                        < Duration::from_secs(2)
            }
            _ => false,
        };
        if !wait || start.elapsed() >= limit {
            return if installed && event == Observation::DriverRequired {
                Observation::DriverFailed(ERROR_NOT_READY)
            } else {
                event
            };
        }
        if !matches!(
            stop.recv_timeout(INTERVAL),
            Err(std::sync::mpsc::RecvTimeoutError::Timeout)
        ) {
            return Observation::Absent;
        }
    }
}

pub fn install(helper: &[u8], stop: Receiver<()>) -> Observation {
    match detect() {
        Ok(Device::NeedsDriver) => (),
        _ => return wait_for_service(stop, false),
    }
    installation_result(elevate(helper), || wait_for_service(stop, true))
}

fn installation_result(
    result: io::Result<u32>,
    recheck: impl FnOnce() -> Observation,
) -> Observation {
    match result {
        Ok(0 | ERROR_NO_SUCH_DEVINST) => recheck(),
        Ok(ERROR_SUCCESS_REBOOT_REQUIRED) => Observation::DriverRestart,
        Ok(ERROR_CANCELLED) => Observation::DriverCancelled,
        Ok(CLEANUP_FAILED) => Observation::DriverCleanupFailed,
        Ok(code) => Observation::DriverFailed(code),
        Err(e) if e.raw_os_error() == Some(ERROR_CANCELLED as i32) => Observation::DriverCancelled,
        Err(e) => Observation::DriverFailed(e.raw_os_error().unwrap_or(-1) as u32),
    }
}

fn elevate(helper: &[u8]) -> io::Result<u32> {
    use std::io::{Read, Write};
    if !helper.starts_with(b"MZ") {
        return Err(io::Error::from_raw_os_error(ERROR_FILE_NOT_FOUND as i32));
    }
    let dir = tempfile::Builder::new().prefix("prismanta-").tempdir()?;
    let path = dir.path().join("prismanta-winusb.exe");
    std::fs::File::create_new(&path)?.write_all(helper)?;
    // Hold a read-only sharing lock across UAC and process creation.
    let mut lock = std::fs::File::options()
        .read(true)
        .share_mode(1)
        .open(&path)?;
    let mut image = Vec::new();
    (&mut lock)
        .take(helper.len() as u64 + 1)
        .read_to_end(&mut image)?;
    if image != helper {
        return Err(io::ErrorKind::InvalidData.into());
    }
    let wide: Vec<_> = path.as_os_str().encode_wide().chain([0]).collect();
    let mut info = SHELLEXECUTEINFOW {
        cbSize: size_of::<SHELLEXECUTEINFOW>() as u32,
        fMask: SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC | SEE_MASK_FLAG_NO_UI,
        lpVerb: w!("runas"),
        lpFile: wide.as_ptr(),
        nShow: 1,
        ..Default::default()
    };
    // SAFETY: fixed verb and absolute path, no arguments. This worker owns the returned handle.
    unsafe {
        let hr = CoInitializeEx(null_mut(), COINIT_APARTMENTTHREADED as u32);
        if hr < 0 {
            return Err(io::Error::from_raw_os_error(hr));
        }
        let launched = ShellExecuteExW(&mut info);
        let error = io::Error::last_os_error();
        CoUninitialize();
        if launched == 0 || info.hProcess.is_null() {
            return Err(error);
        }
        let mut code = 0;
        let result = if WaitForSingleObject(info.hProcess, INFINITE) != WAIT_OBJECT_0
            || GetExitCodeProcess(info.hProcess, &mut code) == 0
        {
            Err(io::Error::last_os_error())
        } else {
            Ok(code)
        };
        CloseHandle(info.hProcess);
        result
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn exact_hardware_ids_and_driver_service() {
        let id = |s: &str, svc: &str| identify(&s.encode_utf16().collect::<Vec<_>>(), svc);
        assert_eq!(id(STORAGE_ID, "WinUSB"), Device::Storage);
        assert_eq!(id(&format!("{SERVICE_ID}&MI_00"), ""), Device::Absent);
        assert_eq!(id(&format!("{SERVICE_ID}0"), ""), Device::Absent);
        assert_eq!(
            id(
                &format!("{SERVICE_ID}&REV_0100\0{SERVICE_ID}\0\0"),
                "winusb"
            ),
            Device::WinUsb
        );
        assert_eq!(id(SERVICE_ID, ""), Device::NeedsDriver);
        assert_eq!(id(SERVICE_ID, "libusbK"), Device::NeedsDriver);
        assert_eq!(merge(Device::WinUsb, Device::Storage), Device::Multiple);
        assert_eq!(
            merge(Device::NeedsDriver, Device::NeedsDriver),
            Device::Multiple
        );
    }

    #[test]
    fn elevation_alone_never_proves_readiness() {
        for event in [
            Observation::Absent,
            Observation::Multiple,
            Observation::Storage,
            Observation::ServiceUnavailable,
            Observation::ServiceConnected,
        ] {
            assert_eq!(installation_result(Ok(0), || event.clone()), event);
        }
        for (code, expected) in [
            (ERROR_CANCELLED, Observation::DriverCancelled),
            (ERROR_SUCCESS_REBOOT_REQUIRED, Observation::DriverRestart),
            (CLEANUP_FAILED, Observation::DriverCleanupFailed),
            (
                ERROR_ACCESS_DENIED,
                Observation::DriverFailed(ERROR_ACCESS_DENIED),
            ),
        ] {
            assert_eq!(
                installation_result(Ok(code), || panic!("unexpected probe")),
                expected
            );
        }
        assert_eq!(
            installation_result(
                Err(io::Error::from_raw_os_error(ERROR_CANCELLED as i32)),
                || panic!("unexpected probe")
            ),
            Observation::DriverCancelled
        );
    }

    #[test]
    fn only_a_successful_open_advances() {
        for (device, expected) in [
            (Device::Absent, Observation::Absent),
            (Device::Storage, Observation::Storage),
            (Device::Multiple, Observation::Multiple),
            (Device::NeedsDriver, Observation::DriverRequired),
        ] {
            assert_eq!(probe(device, || panic!("unexpected open")), expected);
        }
        assert_eq!(
            probe(Device::WinUsb, || false),
            Observation::ServiceUnavailable
        );
        assert_eq!(
            probe(Device::WinUsb, || true),
            Observation::ServiceConnected
        );
    }
}
