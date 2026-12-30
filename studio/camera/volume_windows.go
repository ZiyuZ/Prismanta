package camera

import (
	"bytes"
	"strings"

	"golang.org/x/sys/windows"
)

// STORAGE_DEVICE_DESCRIPTOR fields are offsets into a variable-length reply.
func cameraDescriptor(b []byte) bool {
	if len(b) < 36 || le.Uint32(b[28:]) != 7 {
		return false
	} // BusTypeUsb
	field := func(offset int) string {
		start := int(le.Uint32(b[offset:]))
		if start < 36 || start >= len(b) {
			return ""
		}
		raw, _, ok := bytes.Cut(b[start:], []byte{0})
		if !ok {
			return ""
		}
		return strings.TrimSpace(string(raw))
	}
	vendor := field(12)
	return (strings.EqualFold(vendor, "MATSHITA") || strings.EqualFold(vendor, "Panasonic")) && strings.EqualFold(field(16), "DC-G100D")
}

// Query the same volume GUID used for file access, even if its drive
// letter is reassigned between enumeration and the descriptor query.
func isCamera(root string) bool {
	path, _ := windows.UTF16PtrFromString(strings.TrimSuffix(root, "\\"))
	h, err := windows.CreateFile(path, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var query [12]byte
	var descriptor [4096]byte
	var n uint32
	const storageQueryProperty = 0x2d1400
	err = windows.DeviceIoControl(h, storageQueryProperty, &query[0], uint32(len(query)), &descriptor[0], uint32(len(descriptor)), &n, nil)
	return err == nil && n <= uint32(len(descriptor)) && cameraDescriptor(descriptor[:n])
}

// Use the GUID path for every subsequent open, never the reassignable drive letter.
func Detect() (Volume, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return Volume{}, err
	}
	var found Volume
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		drive := string(rune('A'+i)) + ":\\"
		path, _ := windows.UTF16PtrFromString(drive)
		kind := windows.GetDriveType(path)
		if kind != windows.DRIVE_FIXED && kind != windows.DRIVE_REMOVABLE {
			continue
		}
		var guid [64]uint16
		if windows.GetVolumeNameForVolumeMountPoint(path, &guid[0], uint32(len(guid))) != nil {
			continue
		}
		root := windows.UTF16ToString(guid[:])
		if !isCamera(root) {
			continue
		}
		if found.Root != "" {
			return Volume{}, ErrMultiple
		}
		found, err = volumeInfo(drive, root, &guid[0])
		if err != nil {
			return Volume{}, err
		}
	}
	if found.Root == "" {
		return Volume{}, ErrMissing
	}
	return found, nil
}

func volumeInfo(drive, root string, guid *uint16) (Volume, error) {
	v := Volume{Drive: drive, Root: root}
	var flags uint32
	err := windows.GetVolumeInformation(guid, nil, 0, &v.Serial, nil, &flags, nil, 0)
	v.ReadOnly = flags&windows.FILE_READ_ONLY_VOLUME != 0
	return v, err
}

// Do not replace an update another process staged during the copy.
func moveOfficial(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFile(from, to)
}

func Reader(path string) Detector {
	return func() (Volume, error) {
		drive := strings.ToUpper(strings.TrimPrefix(path, `\\?\`))
		if len(drive) != 3 || drive[0] < 'A' || drive[0] > 'Z' || drive[1:] != ":\\" {
			return Volume{}, ErrTarget
		}
		p, _ := windows.UTF16PtrFromString(drive)
		var guid [64]uint16
		if windows.GetVolumeNameForVolumeMountPoint(p, &guid[0], uint32(len(guid))) != nil ||
			windows.GetDriveType(&guid[0]) != windows.DRIVE_REMOVABLE {
			return Volume{}, ErrTarget
		}
		root := windows.UTF16ToString(guid[:])
		if isCamera(root) {
			return Volume{}, ErrTarget
		}
		return volumeInfo(path, root, &guid[0])
	}
}
