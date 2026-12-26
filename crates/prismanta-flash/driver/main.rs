//! The elevated helper accepts no device, file path, command or signing input from Studio.
#![cfg_attr(windows, windows_subsystem = "windows")]

#[cfg(windows)]
mod sign;
#[cfg(windows)]
use prismanta_flash::usb_driver::{Device, SERVICE_ID, detect};
#[cfg(windows)]
use std::{
    ffi::{OsStr, OsString},
    io,
    os::windows::ffi::{OsStrExt, OsStringExt},
    path::PathBuf,
    ptr::null_mut,
};
#[cfg(windows)]
use windows_sys::Win32::{
    Devices::DeviceAndDriverInstallation::*,
    Foundation::*,
    System::{Com::CoTaskMemFree, LibraryLoader::*},
    UI::Shell::*,
};

#[cfg(usb_catalog)]
const CAT: &[u8] = include_bytes!(env!("PRISMANTA_USB_CAT"));
#[cfg(not(usb_catalog))]
const CAT: &[u8] = &[];
const INF: &[u8] = include_bytes!("prismanta.inf");

#[cfg(windows)]
fn wide(value: impl AsRef<OsStr>) -> Vec<u16> {
    value.as_ref().encode_wide().chain([0]).collect()
}

#[cfg(windows)]
fn staging() -> io::Result<tempfile::TempDir> {
    // Never stage privileged signing or installation inputs in a user-writable directory.
    let mut path = null_mut();
    let root = unsafe {
        let hr = SHGetKnownFolderPath(&FOLDERID_ProgramFiles, 0, null_mut(), &mut path);
        if hr < 0 {
            return Err(io::Error::from_raw_os_error(hr));
        }
        let mut n = 0;
        while *path.add(n) != 0 {
            n += 1;
        }
        let root = PathBuf::from(OsString::from_wide(std::slice::from_raw_parts(path, n)));
        CoTaskMemFree(path.cast());
        root
    };
    tempfile::Builder::new()
        .prefix("Prismanta-")
        .tempdir_in(root)
}

#[cfg(windows)]
fn install(inf: &[u16]) -> io::Result<u32> {
    if detect()? != Device::NeedsDriver {
        return Ok(ERROR_NO_SUCH_DEVINST);
    }
    let mut reboot = 0;
    // SAFETY: both strings are terminated. Only the fixed, exact hardware ID is eligible.
    if unsafe {
        UpdateDriverForPlugAndPlayDevicesW(
            null_mut(),
            wide(SERVICE_ID).as_ptr(),
            inf.as_ptr(),
            INSTALLFLAG_FORCE,
            &mut reboot,
        )
    } == 0
    {
        return Err(io::Error::last_os_error());
    }
    Ok(if reboot != 0 {
        ERROR_SUCCESS_REBOOT_REQUIRED
    } else {
        0
    })
}

#[cfg(windows)]
fn run() -> io::Result<u32> {
    if unsafe { SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32) } == 0 {
        return Err(io::Error::last_os_error());
    }
    if CAT.is_empty() || std::env::args_os().len() != 1 {
        return Ok(ERROR_INVALID_PARAMETER);
    }
    if detect()? != Device::NeedsDriver {
        return Ok(ERROR_NO_SUCH_DEVINST);
    }
    let dir = staging()?;
    let inf = dir.path().join("prismanta.inf");
    let cat = dir.path().join("prismanta.cat");
    std::fs::write(&inf, INF)?;
    if option_env!("PRISMANTA_SIGNED_CAT") == Some("1") {
        std::fs::write(&cat, CAT)?;
        return install(&wide(inf));
    }
    let (signed, cert) = sign::sign_catalog()?;
    std::fs::write(&cat, signed)?;
    let mut root = sign::TemporaryTrust::add(&wide("ROOT"), &cert)?;
    let (result, removed) = match sign::TemporaryTrust::add(&wide("TrustedPublisher"), &cert) {
        Ok(mut publisher) => {
            let result = install(&wide(inf));
            (result, publisher.remove().is_ok())
        }
        Err(error) => (Err(error), true),
    };
    if root.remove().is_err() || !removed {
        return Ok(prismanta_flash::usb_driver::CLEANUP_FAILED);
    }
    result
}

#[cfg(windows)]
fn main() {
    let code =
        run().unwrap_or_else(|e| e.raw_os_error().unwrap_or(ERROR_GEN_FAILURE as i32) as u32);
    std::process::exit(code as i32);
}
#[cfg(not(windows))]
fn main() {}

#[cfg(all(test, windows))]
mod tests {
    use super::*;
    #[test]
    fn service_only_inf() {
        let text = std::str::from_utf8(INF).unwrap();
        let models: Vec<_> = text
            .split("[Models.NTamd64.10.0]")
            .nth(1)
            .unwrap()
            .split('[')
            .next()
            .unwrap()
            .lines()
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .collect();
        assert_eq!(models, [format!("%Camera%=Service,{SERVICE_ID}")]);
        assert_eq!(text.matches("USB\\").count(), 1);
        assert!(
            text.contains("CatalogFile=prismanta.cat") && text.contains("Needs=WINUSB.NT.Services")
        );
        assert!(!text.contains("2372") && !text.to_lowercase().contains(".sys"));
    }
    #[cfg(usb_catalog)]
    #[test]
    fn packaged_catalog() {
        assert!(CAT.starts_with(&[0x30, 0x82]));
        let name: Vec<_> = "prismanta.inf"
            .encode_utf16()
            .flat_map(u16::to_le_bytes)
            .collect();
        assert!(CAT.windows(name.len()).any(|s| s == name));
    }
    #[cfg(usb_catalog)]
    #[test]
    fn offline_catalog_signature_without_installing_trust() -> io::Result<()> {
        if option_env!("PRISMANTA_SIGNED_CAT") == Some("1") {
            return Ok(());
        }
        let (signed, cert) = sign::sign_catalog()?;
        assert!(!cert.is_empty() && signed.len() > CAT.len());
        Ok(())
    }
}
