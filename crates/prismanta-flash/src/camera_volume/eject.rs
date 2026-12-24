//! Resolve the verified volume to its physical disk and dedicated USB parent.
//! Use PnP's normal removal checks. Never force dismount or eject by drive letter.
use super::CameraVolume;
use std::{
    ffi::{OsStr, OsString},
    fs::OpenOptions,
    io,
    os::windows::{ffi::OsStringExt, fs::OpenOptionsExt, io::AsRawHandle},
    ptr::{null, null_mut},
    time::Duration,
};
use windows_sys::Win32::{
    Devices::{
        DeviceAndDriverInstallation::{
            CM_GET_DEVICE_INTERFACE_LIST_PRESENT, CM_Get_Child, CM_Get_Device_IDW,
            CM_Get_Device_Interface_List_SizeW, CM_Get_Device_Interface_ListW,
            CM_Get_Device_Interface_PropertyW, CM_Get_Parent, CM_Get_Sibling,
            CM_LOCATE_DEVNODE_NORMAL, CM_Locate_DevNodeW, CM_Request_Device_EjectW,
            CR_NO_SUCH_DEVNODE, CR_QUERY_VETOED, CR_REMOVE_VETOED, CR_SUCCESS, MAX_DEVICE_ID_LEN,
            PNP_VETO_TYPE, PNP_VetoOutstandingOpen, PNP_VetoPendingClose, PNP_VetoWindowsApp,
            PNP_VetoWindowsService,
        },
        Properties::{DEVPKEY_Device_InstanceId, DEVPROP_TYPE_STRING},
    },
    Storage::FileSystem::{FILE_SHARE_READ, FILE_SHARE_WRITE},
    System::{
        IO::DeviceIoControl,
        Ioctl::{GUID_DEVINTERFACE_DISK, IOCTL_STORAGE_GET_DEVICE_NUMBER, STORAGE_DEVICE_NUMBER},
    },
};

#[derive(PartialEq, Eq)]
struct Target {
    node: u32,
    instance: String,
    disk: (u32, u32),
}

fn check(code: u32) -> io::Result<()> {
    if code == CR_SUCCESS {
        Ok(())
    } else {
        Err(io::Error::other(format!("Windows PnP status {code:#x}")))
    }
}

fn disk_number(path: &OsStr) -> io::Result<(u32, u32)> {
    let file = OpenOptions::new()
        .access_mode(0)
        .share_mode(FILE_SHARE_READ | FILE_SHARE_WRITE)
        .open(path)?;
    let mut number = STORAGE_DEVICE_NUMBER::default();
    let mut bytes = 0;
    // SAFETY: synchronous query, live handle and fixed-size output for the entire call.
    let ok = unsafe {
        DeviceIoControl(
            file.as_raw_handle(),
            IOCTL_STORAGE_GET_DEVICE_NUMBER,
            null(),
            0,
            (&raw mut number).cast(),
            size_of_val(&number) as u32,
            &mut bytes,
            null_mut(),
        )
    };
    if ok == 0 {
        return Err(io::Error::last_os_error());
    }
    if bytes as usize != size_of_val(&number) || number.DeviceNumber == u32::MAX {
        return Err(io::ErrorKind::InvalidData.into());
    }
    Ok((number.DeviceType, number.DeviceNumber))
}

fn disk_interfaces() -> io::Result<Vec<u16>> {
    let flags = CM_GET_DEVICE_INTERFACE_LIST_PRESENT;
    let mut len = 0;
    // SAFETY: null filter enumerates present disks. Both APIs use UTF-16 code units.
    check(unsafe {
        CM_Get_Device_Interface_List_SizeW(&mut len, &GUID_DEVINTERFACE_DISK, null(), flags)
    })?;
    let mut paths = vec![0u16; len as usize];
    if len < 2 {
        return Err(io::ErrorKind::NotConnected.into());
    }
    // A size change during enumeration is a failed attempt, never a partial match.
    check(unsafe {
        CM_Get_Device_Interface_ListW(
            &GUID_DEVINTERFACE_DISK,
            null(),
            paths.as_mut_ptr(),
            len,
            flags,
        )
    })?;
    Ok(paths)
}

fn dedicated_camera(instance: &str, only_disk: bool) -> bool {
    let upper = instance.to_ascii_uppercase();
    only_disk && upper.starts_with(r"USB\VID_04DA&PID_") && !upper.contains("&MI_")
}

fn usb_parent(path: &[u16]) -> io::Result<(u32, String)> {
    let mut id = [0u16; MAX_DEVICE_ID_LEN as usize];
    let mut bytes = size_of_val(&id) as u32;
    let mut kind = 0;
    let (mut disk, mut parent, mut first, mut sibling) = (0, 0, 0, 0);
    // SAFETY: path includes its terminating NUL. The property API counts bytes,
    // while CM_Get_Device_IDW counts UTF-16 units. All outputs are caller-owned.
    unsafe {
        check(CM_Get_Device_Interface_PropertyW(
            path.as_ptr(),
            &DEVPKEY_Device_InstanceId,
            &mut kind,
            id.as_mut_ptr().cast(),
            &mut bytes,
            0,
        ))?;
        if kind != DEVPROP_TYPE_STRING || !id.contains(&0) || id[0] == 0 {
            return Err(io::ErrorKind::InvalidData.into());
        }
        check(CM_Locate_DevNodeW(
            &mut disk,
            id.as_ptr(),
            CM_LOCATE_DEVNODE_NORMAL,
        ))?;
        check(CM_Get_Parent(&mut parent, disk, 0))?;
        check(CM_Get_Child(&mut first, parent, 0))?;
        let only_disk =
            first == disk && CM_Get_Sibling(&mut sibling, disk, 0) == CR_NO_SUCH_DEVNODE;
        check(CM_Get_Device_IDW(
            parent,
            id.as_mut_ptr(),
            MAX_DEVICE_ID_LEN,
            0,
        ))?;
        let end = id
            .iter()
            .position(|&c| c == 0)
            .ok_or(io::ErrorKind::InvalidData)?;
        let instance = String::from_utf16(&id[..end]).map_err(|_| io::ErrorKind::InvalidData)?;
        if !dedicated_camera(&instance, only_disk) {
            return Err(io::ErrorKind::Unsupported.into());
        }
        Ok((parent, instance))
    }
}

fn resolve(volume: &CameraVolume) -> io::Result<Target> {
    volume.verify_writable()?;
    // CreateFile on a volume GUID requires the name without its trailing slash.
    let guid = volume
        .io_root()
        .to_str()
        .and_then(|s| s.strip_suffix('\\'))
        .ok_or(io::ErrorKind::InvalidData)?;
    let disk = disk_number(OsStr::new(guid))?;
    let paths = disk_interfaces()?;
    let mut found = None;
    for path in paths.split_inclusive(|&c| c == 0) {
        if path.len() < 2 || path.last() != Some(&0) {
            break;
        }
        let name = OsString::from_wide(&path[..path.len() - 1]);
        if disk_number(&name).ok() != Some(disk) {
            continue;
        }
        if found.is_some() {
            return Err(io::ErrorKind::InvalidInput.into());
        }
        let (node, instance) = usb_parent(path)?;
        found = Some(Target {
            node,
            instance,
            disk,
        });
    }
    found.ok_or(io::ErrorKind::NotConnected.into())
}

fn request(target: &Target) -> io::Result<()> {
    let mut veto = 0;
    let mut name = [0u16; 260];
    // SAFETY: no open disk handles remain. Supplying a veto buffer keeps the
    // result in the wizard and lets Windows decline removal if files are busy.
    let status = unsafe {
        CM_Request_Device_EjectW(
            target.node,
            &mut veto,
            name.as_mut_ptr(),
            name.len() as u32,
            0,
        )
    };
    eject_result(status, veto)
}

fn eject_result(status: u32, veto: PNP_VETO_TYPE) -> io::Result<()> {
    if matches!(status, CR_REMOVE_VETOED | CR_QUERY_VETOED) {
        let busy = [
            PNP_VetoPendingClose,
            PNP_VetoOutstandingOpen,
            PNP_VetoWindowsApp,
            PNP_VetoWindowsService,
        ]
        .contains(&veto);
        let kind = if busy {
            io::ErrorKind::ResourceBusy
        } else {
            io::ErrorKind::Other
        };
        return Err(io::Error::new(
            kind,
            format!("Windows PnP status {status:#x}, veto {veto}"),
        ));
    }
    check(status)
}

pub(super) fn safely_remove(volume: &CameraVolume) -> io::Result<()> {
    checked_request(|| resolve(volume), request, std::thread::sleep)
}

fn checked_request(
    mut lookup: impl FnMut() -> io::Result<Target>,
    mut remove: impl FnMut(&Target) -> io::Result<()>,
    mut wait: impl FnMut(Duration),
) -> io::Result<()> {
    let target = lookup()?;
    let mut delays = [750, 1500].into_iter();
    loop {
        if lookup()? != target {
            return Err(io::ErrorKind::NotConnected.into());
        }
        match remove(&target) {
            Err(e) if e.kind() == io::ErrorKind::ResourceBusy => {
                let Some(ms) = delays.next() else {
                    return Err(e);
                };
                wait(Duration::from_millis(ms));
            }
            result => return result,
        }
    }
}

#[test]
fn a_retry_can_only_remove_the_original_camera() {
    let target = |node| Target {
        node,
        instance: "camera".into(),
        disk: (7, 1),
    };
    for (ids, expected) in [([1, 2, 2], 0), ([1, 1, 2], 1), ([1, 1, 1], 2)] {
        let mut sequence = ids.into_iter();
        let mut calls = 0;
        let result = checked_request(
            || Ok(target(sequence.next().unwrap())),
            |_| {
                calls += 1;
                if calls == 1 {
                    Err(io::ErrorKind::ResourceBusy.into())
                } else {
                    Ok(())
                }
            },
            |_| {},
        );
        assert_eq!(calls, expected);
        assert_eq!(result.is_ok(), expected == 2);
    }
    let denied = checked_request(
        || Ok(target(1)),
        |_| Err(io::ErrorKind::PermissionDenied.into()),
        |_| panic!("do not retry a denied removal"),
    );
    assert_eq!(denied.unwrap_err().kind(), io::ErrorKind::PermissionDenied);
}

#[test]
fn transient_veto_retries_are_bounded_and_stop_on_success() {
    for busy_attempts in 0..=3 {
        let mut attempts = 0;
        let mut waits = Vec::new();
        let result = checked_request(
            || {
                Ok(Target {
                    node: 1,
                    instance: "camera".into(),
                    disk: (7, 1),
                })
            },
            |_| {
                attempts += 1;
                if attempts <= busy_attempts {
                    eject_result(CR_REMOVE_VETOED, PNP_VetoWindowsService)
                } else {
                    Ok(())
                }
            },
            |delay| waits.push(delay.as_millis()),
        );
        assert_eq!(attempts, (busy_attempts + 1).min(3));
        assert_eq!(waits, [750, 1500][..busy_attempts.min(2)]);
        assert_eq!(result.is_ok(), busy_attempts < 3);
    }
}

#[test]
fn permanent_veto_does_not_trigger_retries() {
    use windows_sys::Win32::Devices::DeviceAndDriverInstallation::PNP_VetoInsufficientRights;
    let error = eject_result(CR_QUERY_VETOED, PNP_VetoInsufficientRights).unwrap_err();
    assert_ne!(error.kind(), io::ErrorKind::ResourceBusy);
}

#[test]
fn never_eject_a_hub_sibling_or_composite_interface() {
    let camera = r"USB\VID_04DA&PID_1234\CAMERA";
    assert!(dedicated_camera(camera, true));
    assert!(!dedicated_camera(camera, false));
    assert!(!dedicated_camera(
        r"USB\VID_04DA&PID_1234&MI_00\CAMERA",
        true
    ));
    assert!(!dedicated_camera(r"USB\ROOT_HUB30\1", true));
    assert!(!dedicated_camera(r"USB\VID_1234&PID_1234\DISK", true));
}
