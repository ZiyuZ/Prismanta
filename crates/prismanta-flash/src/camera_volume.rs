//! Match an OS-mounted camera volume. No vendor protocol or raw disk writes.
use std::{io, path::PathBuf};

#[cfg(windows)]
mod eject;

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct CameraVolume {
    pub root: PathBuf,
    pub label: String,
    pub read_only: bool,
    reader: bool,
    serial: u32,
    volume_path: PathBuf,
}

impl CameraVolume {
    /// Use the volume GUID for all file operations. A recycled drive letter
    /// must never redirect an in-flight write to another disk.
    pub fn io_root(&self) -> &std::path::Path {
        &self.volume_path
    }

    pub fn display_name(&self) -> String {
        if self.label.is_empty() {
            self.root.display().to_string()
        } else {
            format!("{}  ·  {}", self.label, self.root.display())
        }
    }

    /// Only manually selected card roots are considered. Never scan readers
    /// as cameras or allow a generic folder to receive a firmware update.
    pub fn from_reader(root: &std::path::Path) -> io::Result<Self> {
        #[cfg(windows)]
        {
            let volume = win::reader(root)?;
            if !crate::install::CardFirmware::inspect(volume.io_root()).is_update()
                || !volume.io_root().join("PRISM/INDEX.PMI").is_file()
            {
                return Err(io::ErrorKind::InvalidData.into());
            }
            Ok(volume)
        }
        #[cfg(not(windows))]
        {
            let _ = root;
            Err(io::ErrorKind::Unsupported.into())
        }
    }

    pub fn is_reader(&self) -> bool {
        self.reader
    }

    /// Compare the original selection with a new enumeration, including the volume serial.
    pub fn verify_writable(&self) -> io::Result<()> {
        #[cfg(windows)]
        if self.reader {
            return self.verify_against(Some(&win::reader(&self.root)?));
        }
        self.verify_against(detect()?.as_ref())
    }

    /// Ask Windows to safely remove this camera after all file handles are closed.
    /// Call from a worker. Windows may veto removal while a file is still open.
    pub fn eject(&self) -> io::Result<()> {
        if self.reader {
            return Err(io::ErrorKind::Unsupported.into());
        }
        #[cfg(windows)]
        {
            eject::safely_remove(self)
        }
        #[cfg(not(windows))]
        Err(io::ErrorKind::Unsupported.into())
    }

    fn verify_against(&self, current: Option<&Self>) -> io::Result<()> {
        let Some(volume) = current.filter(|v| {
            v.reader == self.reader
                && v.root == self.root
                && v.serial == self.serial
                && v.volume_path == self.volume_path
        }) else {
            return Err(io::Error::new(
                io::ErrorKind::NotConnected,
                "Camera volume changed or disconnected",
            ));
        };
        if volume.read_only {
            return Err(io::Error::new(
                io::ErrorKind::PermissionDenied,
                "Camera volume is read-only",
            ));
        }
        Ok(())
    }
}

fn single(mut matches: impl Iterator<Item = CameraVolume>) -> io::Result<Option<CameraVolume>> {
    let first = matches.next();
    if matches.next().is_some() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "Multiple camera volumes",
        ));
    }
    Ok(first)
}

#[cfg(windows)]
pub fn detect() -> io::Result<Option<CameraVolume>> {
    use windows_sys::Win32::Storage::FileSystem::GetLogicalDrives;
    // SAFETY: no parameters or pointers.
    let mask = unsafe { GetLogicalDrives() };
    if mask == 0 {
        return Err(io::Error::last_os_error());
    }
    let candidates = (b'A'..=b'Z')
        .filter(|c| mask & (1u32 << (*c - b'A')) != 0)
        .filter_map(win::inspect)
        .collect::<io::Result<Vec<_>>>()?;
    single(candidates.into_iter())
}

#[cfg(not(windows))]
pub fn detect() -> io::Result<Option<CameraVolume>> {
    Err(io::Error::new(
        io::ErrorKind::Unsupported,
        "USB volume discovery requires Windows",
    ))
}

#[cfg(windows)]
mod win {
    use super::*;
    use std::{
        fs::OpenOptions,
        mem::offset_of,
        os::windows::{fs::OpenOptionsExt, io::AsRawHandle},
        ptr::null_mut,
    };
    use windows_sys::Win32::{
        Storage::FileSystem::{
            BusTypeUsb, FILE_SHARE_READ, FILE_SHARE_WRITE, GetDriveTypeW, GetVolumeInformationW,
            GetVolumeNameForVolumeMountPointW,
        },
        System::{
            IO::DeviceIoControl,
            Ioctl::{
                IOCTL_STORAGE_QUERY_PROPERTY, PropertyStandardQuery,
                STORAGE_DEVICE_DESCRIPTOR as Descriptor, STORAGE_PROPERTY_QUERY,
                StorageDeviceProperty,
            },
            SystemServices::FILE_READ_ONLY_VOLUME,
            WindowsProgramming::{DRIVE_FIXED, DRIVE_REMOVABLE},
        },
    };

    // Offsets come from the storage driver. Decode only bounded fields instead of
    // transmuting a byte buffer containing foreign bool fields.
    fn camera_descriptor(data: &[u8]) -> Option<()> {
        let number =
            |pos: usize| Some(u32::from_le_bytes(data.get(pos..pos + 4)?.try_into().ok()?));
        if number(offset_of!(Descriptor, BusType))? != BusTypeUsb as u32 {
            return None;
        }
        let field = |pos| {
            let start = number(pos)? as usize;
            if start < offset_of!(Descriptor, RawDeviceProperties) {
                return None;
            }
            let raw = data.get(start..)?;
            let end = raw.iter().position(|b| *b == 0)?;
            Some(std::str::from_utf8(&raw[..end]).ok()?.trim())
        };
        let vendor = field(offset_of!(Descriptor, VendorIdOffset))?;
        let model = field(offset_of!(Descriptor, ProductIdOffset))?;
        (["MATSHITA", "Panasonic"]
            .iter()
            .any(|v| vendor.eq_ignore_ascii_case(v))
            && model.eq_ignore_ascii_case("DC-G100D"))
        .then_some(())
    }

    pub(super) fn inspect(letter: u8) -> Option<io::Result<CameraVolume>> {
        let root = format!("{}:\\", letter as char);
        let wide: Vec<u16> = root.encode_utf16().chain([0]).collect();
        // SAFETY: wide is NUL-terminated and stays live for the call.
        if !matches!(
            unsafe { GetDriveTypeW(wide.as_ptr()) },
            DRIVE_REMOVABLE | DRIVE_FIXED
        ) {
            return None;
        }
        let drive = OpenOptions::new()
            .access_mode(0)
            .share_mode(FILE_SHARE_READ | FILE_SHARE_WRITE)
            .open(format!(r"\\.\{}:", letter as char))
            .ok()?;
        let query = STORAGE_PROPERTY_QUERY {
            PropertyId: StorageDeviceProperty,
            QueryType: PropertyStandardQuery,
            AdditionalParameters: [0],
        };
        let mut data = [0u8; 4096];
        let mut len = 0u32;
        // SAFETY: this synchronous property query uses a live handle, a sized
        // query structure, and a writable output slice with the given length.
        let ok = unsafe {
            DeviceIoControl(
                drive.as_raw_handle(),
                IOCTL_STORAGE_QUERY_PROPERTY,
                (&raw const query).cast(),
                size_of::<STORAGE_PROPERTY_QUERY>() as u32,
                data.as_mut_ptr().cast(),
                data.len() as u32,
                &mut len,
                null_mut(),
            )
        };
        if ok == 0 {
            return None;
        }
        camera_descriptor(data.get(..len as usize)?)?;
        // Once the model matches, a volume that is still mounting must not be
        // silently dropped when deciding whether another camera is unique.
        Some(mounted_volume(root, &wide))
    }

    pub(super) fn reader(path: &std::path::Path) -> io::Result<CameraVolume> {
        let path = path.to_string_lossy();
        let path = path.strip_prefix(r"\\?\").unwrap_or(&path);
        if path.len() != 3 || !path.as_bytes()[0].is_ascii_alphabetic() || !path.ends_with(":\\") {
            return Err(io::ErrorKind::InvalidInput.into());
        }
        let letter = path.as_bytes()[0].to_ascii_uppercase();
        let root = format!("{}:\\", letter as char);
        let wide: Vec<u16> = root.encode_utf16().chain([0]).collect();
        // SAFETY: wide is NUL-terminated and lives through the call.
        if unsafe { GetDriveTypeW(wide.as_ptr()) } != DRIVE_REMOVABLE || inspect(letter).is_some() {
            return Err(io::ErrorKind::InvalidInput.into());
        }
        let mut v = mounted_volume(root, &wide)?;
        v.reader = true;
        Ok(v)
    }

    fn mounted_volume(root: String, wide: &[u16]) -> io::Result<CameraVolume> {
        let mut guid = [0u16; 64];
        // SAFETY: both buffers live for the call, lengths are UTF-16 units.
        if unsafe {
            GetVolumeNameForVolumeMountPointW(wide.as_ptr(), guid.as_mut_ptr(), guid.len() as u32)
        } == 0
        {
            return Err(io::Error::last_os_error());
        }
        let guid_end = guid
            .iter()
            .position(|c| *c == 0)
            .ok_or(io::ErrorKind::InvalidData)?;
        let volume_path =
            String::from_utf16(&guid[..guid_end]).map_err(|_| io::ErrorKind::InvalidData)?;
        if !volume_path.starts_with(r"\\?\Volume{") || !volume_path.ends_with(r"}\") {
            return Err(io::ErrorKind::InvalidData.into());
        }
        let mut label = [0u16; 261];
        let (mut serial, mut flags) = (0u32, 0u32);
        // SAFETY: the root string is terminated, the label length is in UTF-16
        // units and every non-null output points at a live, writable buffer.
        let ok = unsafe {
            GetVolumeInformationW(
                guid.as_ptr(),
                label.as_mut_ptr(),
                label.len() as u32,
                &mut serial,
                null_mut(),
                &mut flags,
                null_mut(),
                0,
            )
        };
        if ok == 0 {
            return Err(io::Error::last_os_error());
        }
        let end = label
            .iter()
            .position(|c| *c == 0)
            .ok_or(io::ErrorKind::InvalidData)?;
        Ok(CameraVolume {
            root: root.into(),
            volume_path: volume_path.into(),
            label: String::from_utf16_lossy(&label[..end]),
            reader: false,
            serial,
            read_only: flags & FILE_READ_ONLY_VOLUME != 0,
        })
    }

    #[test]
    fn matches_only_the_camera_model_on_usb() {
        let mut data = [0u8; 96];
        let bus = offset_of!(Descriptor, BusType);
        let vendor = offset_of!(Descriptor, VendorIdOffset);
        let product = offset_of!(Descriptor, ProductIdOffset);
        data[bus..bus + 4].copy_from_slice(&BusTypeUsb.to_le_bytes());
        data[vendor..vendor + 4].copy_from_slice(&48u32.to_le_bytes());
        data[product..product + 4].copy_from_slice(&64u32.to_le_bytes());
        data[48..56].copy_from_slice(b"MATSHITA");
        data[64..72].copy_from_slice(b"DC-G100D");
        assert!(camera_descriptor(&data).is_some());
        assert!(camera_descriptor(&data[..72]).is_none());
        data[71] = 0;
        assert!(camera_descriptor(&data).is_none());
        data[71] = b'D';
        data[bus] = 0;
        assert!(camera_descriptor(&data).is_none());
    }
}

#[test]
fn target_must_be_unique_unchanged_and_writable() {
    let volume = CameraVolume {
        root: PathBuf::from("G:\\"),
        label: "LUMIX".into(),
        reader: false,
        serial: 12,
        volume_path: PathBuf::from("original"),
        read_only: false,
    };
    assert!(single([volume.clone(), volume.clone()].into_iter()).is_err());
    assert!(volume.verify_against(None).is_err());
    assert!(volume.verify_against(Some(&volume)).is_ok());
    let mut replacement = volume.clone();
    replacement.volume_path = PathBuf::from("replacement");
    assert!(volume.verify_against(Some(&replacement)).is_err());
    replacement = volume.clone();
    replacement.serial += 1;
    assert!(volume.verify_against(Some(&replacement)).is_err());
    replacement = volume.clone();
    replacement.read_only = true;
    assert!(volume.verify_against(Some(&replacement)).is_err());
}
