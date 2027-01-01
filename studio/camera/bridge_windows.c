#include "bridge.h"
#include <winusb.h>
#include <winioctl.h>
#include <shellapi.h>
#include <commctrl.h>
#include <dbt.h>

// Top-level windows already receive volume broadcasts. Ignore other PnP
// traffic, including the camera's engineering interface.
static LRESULT CALLBACK volume_change(HWND window,UINT msg,WPARAM event,LPARAM data,
                                      UINT_PTR id,DWORD_PTR notify) {
    if (msg==WM_DEVICECHANGE && (event==DBT_DEVICEARRIVAL || event==DBT_DEVICEREMOVECOMPLETE)) {
        const DEV_BROADCAST_HDR *header=(const DEV_BROADCAST_HDR *)data;
        if (header && header->dbch_devicetype==DBT_DEVTYP_VOLUME)
            ((void (CALLBACK *)(void))notify)();
    } else if (msg==WM_NCDESTROY) {
        RemoveWindowSubclass(window,volume_change,id);
    }
    return DefSubclassProc(window,msg,event,data);
}

BOOL pm_watch_volumes(UINT_PTR window,UINT_PTR notify) {
    return SetWindowSubclass((HWND)window,volume_change,1,notify);
}

enum pm_device pm_state(void) { return pm_detect(NULL); }
int pm_classify(WCHAR *ids,WCHAR *service,ULONG code) { return pm_identify(ids,service,code); }

struct pm_usb {
    HANDLE file;
    HANDLE event;
    WINUSB_INTERFACE_HANDLE handle;
    UCHAR in,out;
    USHORT packet;
};

USHORT pm_packet(pm_usb *usb) { return usb->packet; }
UCHAR pm_ep_in(pm_usb *usb) { return usb->in; }
UCHAR pm_ep_out(pm_usb *usb) { return usb->out; }

void pm_close(pm_usb *usb) {
    if (!usb) return;
    if (usb->handle) WinUsb_Free(usb->handle);
    if (usb->event) CloseHandle(usb->event);
    if (usb->file && usb->file!=INVALID_HANDLE_VALUE) CloseHandle(usb->file);
    free(usb);
}

static BOOL timeout(pm_usb *usb,UCHAR pipe,ULONG ms) {
    return WinUsb_SetPipePolicy(usb->handle,pipe,PIPE_TRANSFER_TIMEOUT,sizeof(ms),&ms);
}

static DWORD finish_overlapped(pm_usb *usb,OVERLAPPED *ov,BOOL ok,ULONG ms,ULONG *n) {
    if (ok) {
        if (WinUsb_GetOverlappedResult(usb->handle,ov,n,TRUE)) return 0;
        DWORD err=GetLastError();
        return err==ERROR_SEM_TIMEOUT ? ERROR_TIMEOUT : err;
    }
    DWORD err=GetLastError();
    if (err!=ERROR_IO_PENDING) {
        return err==ERROR_SEM_TIMEOUT ? ERROR_TIMEOUT : err;
    }
    DWORD wait=WaitForSingleObject(ov->hEvent,ms);
    if (wait==WAIT_OBJECT_0) {
        if (WinUsb_GetOverlappedResult(usb->handle,ov,n,FALSE)) return 0;
        err=GetLastError();
        return err==ERROR_SEM_TIMEOUT ? ERROR_TIMEOUT : err;
    }
    DWORD wait_err=wait==WAIT_TIMEOUT ? ERROR_TIMEOUT : GetLastError();
    CancelIoEx(usb->file,ov);
    // Always reap the overlapped IRP before returning so the kernel stops
    // touching the caller's buffer, and preserve any completed/partial bytes.
    if (WinUsb_GetOverlappedResult(usb->handle,ov,n,TRUE)) return 0;
    err=GetLastError();
    if (wait==WAIT_TIMEOUT &&
        (err==ERROR_OPERATION_ABORTED || err==ERROR_REQUEST_ABORTED || err==ERROR_SEM_TIMEOUT)) {
        return ERROR_TIMEOUT;
    }
    if (wait!=WAIT_TIMEOUT && wait_err) return wait_err;
    return err==ERROR_SEM_TIMEOUT ? ERROR_TIMEOUT : err;
}

static pm_usb *open_interface(const WCHAR *path) {
    pm_usb *usb=calloc(1,sizeof(*usb));
    if (!usb) return NULL;
    usb->file=CreateFileW(path,GENERIC_READ|GENERIC_WRITE,
                          FILE_SHARE_READ|FILE_SHARE_WRITE,NULL,OPEN_EXISTING,
                          FILE_ATTRIBUTE_NORMAL|FILE_FLAG_OVERLAPPED,NULL);
    usb->event=CreateEventW(NULL,TRUE,FALSE,NULL);
    USB_INTERFACE_DESCRIPTOR descriptor;
    if (usb->file==INVALID_HANDLE_VALUE || !usb->event ||
        !WinUsb_Initialize(usb->file,&usb->handle) ||
        !WinUsb_QueryInterfaceSettings(usb->handle,0,&descriptor)) goto fail;
    for (UCHAR i=0;i<descriptor.bNumEndpoints;i++) {
        WINUSB_PIPE_INFORMATION pipe;
        if (!WinUsb_QueryPipe(usb->handle,0,i,&pipe)) goto fail;
        if (pipe.PipeType!=UsbdPipeTypeBulk) continue;
        if (pipe.PipeId & 0x80) {
            if (!usb->in) { usb->in=pipe.PipeId; usb->packet=pipe.MaximumPacketSize; }
        } else if (!usb->out) usb->out=pipe.PipeId;
    }
    // Leave bulk pipe policies at WinUSB defaults (including timeout=0) like
    // nusb and manage bulk timeouts explicitly with OVERLAPPED + CancelIoEx.
    if (usb->in && usb->out && usb->packet && timeout(usb,0,3000)) return usb;
fail:
    pm_close(usb);
    return NULL;
}

static pm_usb *try_guid(GUID *guid,WCHAR *instance) {
    ULONG size=0;
    if (CM_Get_Device_Interface_List_SizeW(&size,guid,instance,0)!=CR_SUCCESS ||
        size<2 || size>65536) return NULL;
    WCHAR *list=calloc(size+1,sizeof(WCHAR));
    if (!list) return NULL;
    pm_usb *usb=NULL;
    if (CM_Get_Device_Interface_ListW(guid,instance,list,size,0)==CR_SUCCESS) {
        for (WCHAR *p=list; *p && !usb; p+=wcslen(p)+1) usb=open_interface(p);
    }
    free(list);
    return usb;
}

pm_usb *pm_open(void) {
    DEVINST node;
    WCHAR instance[MAX_DEVICE_ID_LEN];
    if (pm_detect(&node)!=PM_WINUSB ||
        CM_Get_Device_IDW(node,instance,MAX_DEVICE_ID_LEN,0)!=CR_SUCCESS) return NULL;
    // Use the installed INF's interface GUIDs, including existing Zadig bindings.
    HKEY key;
    pm_usb *usb=NULL;
    if (CM_Open_DevNode_Key(node,KEY_QUERY_VALUE,0,RegDisposition_OpenExisting,
                            &key,CM_REGISTRY_HARDWARE)==CR_SUCCESS) {
        WCHAR names[1026]={0};
        DWORD bytes=sizeof(names)-4;
        if (RegGetValueW(key,NULL,L"DeviceInterfaceGUIDs",RRF_RT_REG_MULTI_SZ|RRF_RT_REG_SZ,
                         NULL,names,&bytes)==ERROR_SUCCESS) {
            for (WCHAR *p=names; *p && !usb; p+=wcslen(p)+1) {
                GUID guid;
                if (SUCCEEDED(CLSIDFromString(p,&guid))) usb=try_guid(&guid,instance);
            }
        }
        RegCloseKey(key);
    }
    GUID standard={0xa5dcbf10,0x6530,0x11d2,{0x90,0x1f,0,0xc0,0x4f,0xb9,0x51,0xed}};
    return usb ? usb : try_guid(&standard,instance);
}

DWORD pm_setup(pm_usb *usb,USHORT index) {
    WINUSB_SETUP_PACKET setup={.RequestType=0x40,.Index=index};
    UCHAR dummy=0;
    ULONG n=0;
    if (!ResetEvent(usb->event)) return GetLastError();
    OVERLAPPED ov={.hEvent=usb->event};
    BOOL ok=WinUsb_ControlTransfer(usb->handle,setup,&dummy,0,NULL,&ov);
    return finish_overlapped(usb,&ov,ok,3000,&n);
}
DWORD pm_write(pm_usb *usb,BYTE *data,ULONG size) {
    ULONG n=0;
    if (!ResetEvent(usb->event)) return GetLastError();
    OVERLAPPED ov={.hEvent=usb->event};
    BOOL ok=WinUsb_WritePipe(usb->handle,usb->out,data,size,NULL,&ov);
    DWORD err=finish_overlapped(usb,&ov,ok,5000,&n);
    if (err) return err;
    return n==size ? 0 : ERROR_WRITE_FAULT;
}
DWORD pm_read(pm_usb *usb,BYTE *data,ULONG size,ULONG ms,ULONG *n) {
    *n=0;
    if (!ResetEvent(usb->event)) return GetLastError();
    OVERLAPPED ov={.hEvent=usb->event};
    BOOL ok=WinUsb_ReadPipe(usb->handle,usb->in,data,size,NULL,&ov);
    return finish_overlapped(usb,&ov,ok,ms,n);
}

// Eject only a dedicated storage parent whose sole child owns this volume.
static BOOL disk_number(const WCHAR *name,STORAGE_DEVICE_NUMBER *number) {
    HANDLE h=CreateFileW(name,0,FILE_SHARE_READ|FILE_SHARE_WRITE,NULL,OPEN_EXISTING,0,NULL);
    if (h==INVALID_HANDLE_VALUE) return FALSE;
    DWORD n=0;
    BOOL ok=DeviceIoControl(h,IOCTL_STORAGE_GET_DEVICE_NUMBER,NULL,0,number,sizeof(*number),
                            &n,NULL) && n==sizeof(*number);
    CloseHandle(h);
    return ok;
}
DWORD pm_eject(WCHAR *root,DWORD *expected_node,DWORD *expected_disk) {
    DEVINST parent,child,sibling;
    STORAGE_DEVICE_NUMBER volume;
    if (pm_detect(&parent)!=PM_STORAGE ||
        CM_Get_Child(&child,parent,0)!=CR_SUCCESS ||
        CM_Get_Sibling(&sibling,child,0)!=CR_NO_SUCH_DEVNODE ||
        !disk_number(root,&volume) || volume.DeviceType!=FILE_DEVICE_DISK)
        return ERROR_DEVICE_NOT_CONNECTED;
    WCHAR instance[MAX_DEVICE_ID_LEN];
    if (CM_Get_Device_IDW(child,instance,MAX_DEVICE_ID_LEN,0)!=CR_SUCCESS)
        return ERROR_DEVICE_NOT_CONNECTED;
    GUID disk={0x53f56307,0xb6bf,0x11d0,{0x94,0xf2,0,0xa0,0xc9,0x1e,0xfb,0x8b}};
    WCHAR path[1024]={0};
    STORAGE_DEVICE_NUMBER physical;
    if (CM_Get_Device_Interface_ListW(&disk,instance,path,1024,0)!=CR_SUCCESS ||
        !path[0] || path[wcslen(path)+1] || !disk_number(path,&physical) ||
        physical.DeviceType!=volume.DeviceType || physical.DeviceNumber!=volume.DeviceNumber ||
        (*expected_node && (*expected_node!=parent || *expected_disk!=volume.DeviceNumber)))
        return ERROR_DEVICE_NOT_CONNECTED;
    *expected_node=parent;
    *expected_disk=volume.DeviceNumber;
    PNP_VETO_TYPE veto=PNP_VetoTypeUnknown;
    WCHAR name[MAX_PATH];
    CONFIGRET cr=CM_Request_Device_EjectW(parent,&veto,name,MAX_PATH,0);
    if (cr==CR_SUCCESS) return 0;
    // After a card write, exFAT can veto removal as PNP_VetoDevice.
    if ((cr==CR_REMOVE_VETOED || cr==CR_QUERY_VETOED) &&
        (veto==PNP_VetoPendingClose || veto==PNP_VetoOutstandingOpen ||
         veto==PNP_VetoWindowsApp || veto==PNP_VetoWindowsService ||
         veto==PNP_VetoDevice)) return ERROR_BUSY;
    return ERROR_GEN_FAILURE;
}

DWORD pm_elevate(WCHAR *path,pm_report *out) {
    HANDLE channel=pm_channel(path,TRUE);
    SHELLEXECUTEINFOW info={.cbSize=sizeof(info),.fMask=SEE_MASK_NOCLOSEPROCESS|SEE_MASK_NOASYNC,
        .lpVerb=L"runas",.lpFile=path,.nShow=SW_HIDE};
    HRESULT hr=CoInitializeEx(NULL,COINIT_APARTMENTTHREADED);
    DWORD code=ERROR_GEN_FAILURE;
    out->phase=PM_UAC;
    if (!ShellExecuteExW(&info)) code=GetLastError();
    else if (info.hProcess) {
        out->phase=PM_WAIT;
        if (WaitForSingleObject(info.hProcess,INFINITE)!=WAIT_OBJECT_0) code=GetLastError();
        else if (!GetExitCodeProcess(info.hProcess,&code)) code=GetLastError();
        else {
            out->phase=PM_EXIT;
            const pm_report *view=channel ? MapViewOfFile(channel,FILE_MAP_READ,0,0,sizeof(*view)) : NULL;
            if (view) {
                if (view->phase>=PM_START && view->phase<=PM_DONE) *out=*view;
                UnmapViewOfFile(view);
            }
        }
        CloseHandle(info.hProcess);
    }
    if (channel) CloseHandle(channel);
    if (SUCCEEDED(hr)) CoUninitialize();
    return code;
}
