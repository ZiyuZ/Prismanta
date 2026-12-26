#ifndef PRISMANTA_G100D_H
#define PRISMANTA_G100D_H
#include <windows.h>
#include <cfgmgr32.h>
#include <setupapi.h>
#include <devguid.h>
#include <wchar.h>
#define SERVICE_ID L"USB\\VID_04DA&PID_2370"
#define STORAGE_ID L"USB\\VID_04DA&PID_2372"
enum pm_device { PM_ERROR=-1, PM_ABSENT, PM_STORAGE, PM_MULTIPLE, PM_DRIVER, PM_WINUSB };

static enum pm_device pm_identify(const WCHAR *ids, const WCHAR *service, ULONG problem) {
    for (; *ids; ids += wcslen(ids)+1) {
        if (!_wcsicmp(ids, STORAGE_ID)) return PM_STORAGE;
        if (!_wcsicmp(ids, SERVICE_ID))
            return !problem && !_wcsicmp(service, L"WinUSB") ? PM_WINUSB : PM_DRIVER;
    }
    return PM_ABSENT;
}

// Query present devices even when no driver (and hence no interface) exists.
static enum pm_device pm_detect(DEVINST *selected) {
    HDEVINFO set = SetupDiGetClassDevsW(NULL, L"USB", NULL, DIGCF_PRESENT|DIGCF_ALLCLASSES);
    if (set == INVALID_HANDLE_VALUE) return PM_ERROR;
    enum pm_device result = PM_ABSENT;
    SP_DEVINFO_DATA dev = { .cbSize = sizeof(dev) };
    for (DWORD i=0;;i++) {
        if (!SetupDiEnumDeviceInfo(set,i,&dev)) {
            if (GetLastError()!=ERROR_NO_MORE_ITEMS) result=PM_ERROR;
            break;
        }
        WCHAR name[MAX_DEVICE_ID_LEN];
        if (CM_Get_Device_IDW(dev.DevInst,name,MAX_DEVICE_ID_LEN,0)!=CR_SUCCESS) {
            result=PM_ERROR;
            break;
        }
        if (_wcsnicmp(name,SERVICE_ID,wcslen(SERVICE_ID)) &&
            _wcsnicmp(name,STORAGE_ID,wcslen(STORAGE_ID))) continue;
        WCHAR ids[1026]={0}, service[257]={0};
        ULONG status=0,problem=0;
        if (!SetupDiGetDeviceRegistryPropertyW(set,&dev,SPDRP_HARDWAREID,NULL,
                (BYTE*)ids,sizeof(ids)-4,NULL) ||
            (!SetupDiGetDeviceRegistryPropertyW(set,&dev,SPDRP_SERVICE,NULL,
                (BYTE*)service,sizeof(service)-2,NULL) && GetLastError()!=ERROR_INVALID_DATA) ||
            CM_Get_DevNode_Status(&status,&problem,dev.DevInst,0)!=CR_SUCCESS) {
            result=PM_ERROR;
            break;
        }
        enum pm_device kind=pm_identify(ids,service,(status & DN_HAS_PROBLEM) ? problem : 0);
        if (kind==PM_ABSENT) continue;
        if (result!=PM_ABSENT) { result=PM_MULTIPLE; break; }
        result=kind;
        if (selected) *selected=dev.DevInst;
    }
    SetupDiDestroyDeviceInfoList(set);
    return result;
}
#endif
