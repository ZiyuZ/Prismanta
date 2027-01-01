#pragma once
#include <windows.h>
#include <wchar.h>

// A short-lived, diagnostics-only channel. The helper accepts no arguments,
// never reads the mapping and never uses it to decide what to install.
enum pm_phase {
    PM_NONE, PM_UAC, PM_WAIT, PM_EXIT, PM_START, PM_RESOURCE, PM_CHECK_DEVICE,
    PM_DIR, PM_INF, PM_KEY, PM_CERT, PM_SIGN, PM_CAT, PM_ROOT, PM_PUBLISHER,
    PM_UPDATE, PM_VERIFY, PM_CLEAN, PM_DONE
};
typedef struct {
    DWORD phase, failure, raw, verify, verified, publisher_cleanup, root_cleanup, returned;
} pm_report;

// Both processes see the same pinned file. No user-supplied IPC path.
static HANDLE pm_channel(const WCHAR *path, BOOL create) {
    HANDLE file=CreateFileW(path,FILE_READ_ATTRIBUTES,FILE_SHARE_READ,NULL,OPEN_EXISTING,0,NULL);
    if (file==INVALID_HANDLE_VALUE) return NULL;
    BY_HANDLE_FILE_INFORMATION id;
    BOOL ok=GetFileInformationByHandle(file,&id);
    CloseHandle(file);
    if (!ok) return NULL;
    WCHAR name[80];
    swprintf(name,80,L"Local\\Prismanta-WinUSB-%08lx-%08lx-%08lx",
        id.dwVolumeSerialNumber,id.nFileIndexHigh,id.nFileIndexLow);
    if (!create) return OpenFileMappingW(FILE_MAP_WRITE,FALSE,name);
    HANDLE h=CreateFileMappingW(INVALID_HANDLE_VALUE,NULL,PAGE_READWRITE,0,sizeof(pm_report),name);
    if (h && GetLastError()==ERROR_ALREADY_EXISTS) { CloseHandle(h); return NULL; }
    return h;
}
