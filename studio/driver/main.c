// Elevated driver setup accepts no paths or arguments. All inputs are resources.
#include "../camera/g100d.h"
#include <newdev.h>
#include "report.h"

static pm_report report;
static volatile pm_report *output;

static void phase(DWORD stage) {
    report.phase=stage;
    if (output) *output=report;
}
static void failure(DWORD code) {
    report.failure=report.phase;
    report.raw=code;
    if (output) *output=report;
}

#include <shlobj.h>
#ifndef SIGNED_CAT
#include "sign.h"
#endif

static const BYTE *resource(int id,DWORD *size) {
    HRSRC r=FindResourceW(NULL,MAKEINTRESOURCEW(id),MAKEINTRESOURCEW(10));
    if (!r || !(*size=SizeofResource(NULL,r))) return NULL;
    return LockResource(LoadResource(NULL,r));
}
#ifndef DRIVER_TEST
static BOOL write_new(const WCHAR *path,const BYTE *data,DWORD size) {
    HANDLE file=CreateFileW(path,GENERIC_WRITE,0,NULL,CREATE_NEW,FILE_ATTRIBUTE_NORMAL,NULL);
    if (file==INVALID_HANDLE_VALUE) { failure(GetLastError()); return FALSE; }
    DWORD written=0;
    BOOL ok=WriteFile(file,data,size,&written,NULL);
    if (!ok || written!=size) failure(ok ? ERROR_WRITE_FAULT : GetLastError());
    if (!CloseHandle(file) && !report.failure) failure(GetLastError());
    return !report.failure;
}
#ifndef SIGNED_CAT
static PCCERT_CONTEXT add_cert(const WCHAR *name,PCCERT_CONTEXT cert) {
    HCERTSTORE store=CertOpenStore(CERT_STORE_PROV_SYSTEM_W,0,0,
        CERT_SYSTEM_STORE_LOCAL_MACHINE|CERT_STORE_OPEN_EXISTING_FLAG,name);
    PCCERT_CONTEXT added=NULL;
    if (store) {
        if (!CertAddCertificateContextToStore(store,cert,CERT_STORE_ADD_NEW,&added)) failure(GetLastError());
        CertCloseStore(store,0);
    }
    else failure(GetLastError());
    return added;
}
#endif
static DWORD install(const WCHAR *inf,const WCHAR *cat,const BYTE *data,DWORD size) {
    DWORD result=ERROR_GEN_FAILURE;
    BOOL reboot=FALSE;
#ifdef SIGNED_CAT
    phase(PM_CAT);
    if (!write_new(cat,data,size)) return ERROR_WRITE_FAULT;
#else
    BYTE *signed_data=NULL;
    DWORD length=0;
    PCCERT_CONTEXT root=NULL,publisher=NULL,cert=sign_catalog(data,size,&signed_data,&length);
    if (cert) phase(PM_CAT);
    if (cert && write_new(cat,signed_data,length)) {
        phase(PM_ROOT);
        root=add_cert(L"ROOT",cert);
        if (root) { phase(PM_PUBLISHER); publisher=add_cert(L"TrustedPublisher",cert); }
    }
    free(signed_data);
    if (cert) CertFreeCertificateContext(cert);
    if (publisher)
#endif
    {
        phase(PM_CHECK_DEVICE);
        if (pm_detect(NULL)!=PM_DRIVER) result=ERROR_NOT_FOUND;
        else {
            phase(PM_UPDATE);
            if (!UpdateDriverForPlugAndPlayDevicesW(NULL,SERVICE_ID,inf,INSTALLFLAG_FORCE,&reboot)) {
                DWORD code=GetLastError();
                failure(code);
                result=code ? code : ERROR_GEN_FAILURE;
                // Diagnostic only. Verify while the original package and trust are still present.
                phase(PM_VERIFY);
                SP_INF_SIGNER_INFO_W si={.cbSize=sizeof(si)};
                report.verify=SetupVerifyInfFileW(inf,NULL,&si) ? 0 : GetLastError();
                report.verified=1;
            } else result=reboot ? ERROR_SUCCESS_REBOOT_REQUIRED : 0;
        }
    }
#ifndef SIGNED_CAT
    phase(PM_CLEAN);
    if (publisher && !CertDeleteCertificateFromStore(publisher)) {
        report.publisher_cleanup=GetLastError();
        result=0xe0010001u;
    }
    if (root && !CertDeleteCertificateFromStore(root)) {
        report.root_cleanup=GetLastError();
        result=0xe0010001u;
    }
#endif
    return result;
}
#endif

static DWORD run(void) {
    phase(PM_RESOURCE);
    DWORD inf_size=0,cat_size=0;
    const BYTE *inf=resource(1,&inf_size), *cat=resource(2,&cat_size);
    if (!inf || !cat) return ERROR_INVALID_DATA;
#ifdef DRIVER_TEST
    // This test binary has no setup, device enumeration or trust-store code path.
#ifndef SIGNED_CAT
    BYTE *data=NULL;
    DWORD size=0;
    PCCERT_CONTEXT cert=sign_catalog(cat,cat_size,&data,&size);
    PCCTL_CONTEXT ctl=cert ? CertCreateCTLContext(X509_ASN_ENCODING|PKCS_7_ASN_ENCODING,data,size) : NULL;
    BOOL ok=ctl && CryptMsgControl(ctl->hCryptMsg,0,CMSG_CTRL_VERIFY_SIGNATURE,cert->pCertInfo);
    if (ctl) CertFreeCTLContext(ctl);
    if (cert) CertFreeCertificateContext(cert);
    free(data);
    if (!ok) return ERROR_INVALID_DATA;
#endif
    return 0;
#else
    phase(PM_CHECK_DEVICE);
    if (pm_detect(NULL)!=PM_DRIVER) return ERROR_NOT_FOUND;
    phase(PM_DIR);
    WCHAR *base=NULL,dir[MAX_PATH],inf_path[MAX_PATH],cat_path[MAX_PATH],name[40];
    GUID guid;
    HRESULT hr=SHGetKnownFolderPath(&FOLDERID_ProgramFiles,0,NULL,&base);
    if (FAILED(hr)) { failure((DWORD)hr); return ERROR_PATH_NOT_FOUND; }
    BOOL valid=SUCCEEDED(CoCreateGuid(&guid)) && StringFromGUID2(&guid,name,40) &&
        wcslen(base)+80<MAX_PATH;
    if (valid) swprintf(dir,MAX_PATH,L"%ls\\Prismanta-%ls",base,name);
    CoTaskMemFree(base);
    if (!valid || !CreateDirectoryW(dir,NULL)) {
        failure(valid ? GetLastError() : ERROR_INVALID_NAME);
        return ERROR_ACCESS_DENIED;
    }
    phase(PM_INF);
    swprintf(inf_path,MAX_PATH,L"%ls\\prismanta.inf",dir);
    swprintf(cat_path,MAX_PATH,L"%ls\\prismanta.cat",dir);
    DWORD status=write_new(inf_path,inf,inf_size) ? install(inf_path,cat_path,cat,cat_size) : ERROR_WRITE_FAULT;
    DeleteFileW(cat_path);
    DeleteFileW(inf_path);
    RemoveDirectoryW(dir);
    return status;
#endif
}

int main(int argc,char **argv) {
    (void)argv;
    if (argc!=1 || !SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32))
        return ERROR_INVALID_PARAMETER;
    WCHAR path[MAX_PATH];
    DWORD n=GetModuleFileNameW(NULL,path,MAX_PATH);
    HANDLE channel=n && n<MAX_PATH ? pm_channel(path,FALSE) : NULL;
    if (channel) {
        output=MapViewOfFile(channel,FILE_MAP_WRITE,0,0,sizeof(report));
        CloseHandle(channel);
    }
    phase(PM_START);
    DWORD code=run();
    if (!report.failure && code && code!=ERROR_SUCCESS_REBOOT_REQUIRED && code!=0xe0010001u)
        failure(code);
    report.returned=code;
    phase(PM_DONE);
    if (output) UnmapViewOfFile((const void *)output);
    return (int)code;
}
