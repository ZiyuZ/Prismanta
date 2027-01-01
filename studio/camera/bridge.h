#include "g100d.h"
typedef struct pm_usb pm_usb;
enum pm_device pm_state(void);
BOOL pm_watch_volumes(UINT_PTR,UINT_PTR);
int pm_classify(WCHAR *,WCHAR *,ULONG);
pm_usb *pm_open(void);
USHORT pm_packet(pm_usb *);
UCHAR pm_ep_in(pm_usb *);
UCHAR pm_ep_out(pm_usb *);
void pm_close(pm_usb *);
DWORD pm_setup(pm_usb *,USHORT);
DWORD pm_write(pm_usb *,BYTE *,ULONG);
DWORD pm_read(pm_usb *,BYTE *,ULONG,ULONG,ULONG *);
DWORD pm_eject(WCHAR *,DWORD *,DWORD *);
#include "../driver/report.h"
DWORD pm_elevate(WCHAR *,pm_report *);
