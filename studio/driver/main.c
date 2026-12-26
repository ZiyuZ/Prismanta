// Elevated driver setup accepts no paths or arguments. All inputs are resources.
#include "../camera/g100d.h"
#include <newdev.h>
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
    if (file==INVALID_HANDLE_VALUE) return FALSE;
    DWORD written=0;
    BOOL ok=WriteFile(file,data,size,&written,NULL) && written==size;
    return CloseHandle(file) && ok;
}
#ifndef SIGNED_CAT
static PCCERT_CONTEXT add_cert(const WCHAR *name,PCCERT_CONTEXT cert) {
    HCERTSTORE store=CertOpenStore(CERT_STORE_PROV_SYSTEM_W,0,0,
        CERT_SYSTEM_STORE_LOCAL_MACHINE|CERT_STORE_OPEN_EXISTING_FLAG,name);
    PCCERT_CONTEXT added=NULL;
    if (store) {
        CertAddCertificateContextToStore(store,cert,CERT_STORE_ADD_NEW,&added);
        CertCloseStore(store,0);
    }
    return added;
}
#endif
static DWORD install(const WCHAR *inf,const WCHAR *cat,const BYTE *data,DWORD size) {
    DWORD result=ERROR_GEN_FAILURE;
    BOOL reboot=FALSE;
#ifdef SIGNED_CAT
    if (!write_new(cat,data,size)) return ERROR_WRITE_FAULT;
#else
    BYTE *signed_data=NULL;
    DWORD length=0;
    PCCERT_CONTEXT root=NULL,publisher=NULL,cert=sign_catalog(data,size,&signed_data,&length);
    if (cert && write_new(cat,signed_data,length)) {
        root=add_cert(L"ROOT",cert);
        if (root) publisher=add_cert(L"TrustedPublisher",cert);
    }
    free(signed_data);
    if (cert) CertFreeCertificateContext(cert);
    if (publisher)
#endif
    {
        if (pm_detect(NULL)!=PM_DRIVER) result=ERROR_NOT_FOUND;
        else if (!UpdateDriverForPlugAndPlayDevicesW(NULL,SERVICE_ID,inf,INSTALLFLAG_FORCE,&reboot))
            result=GetLastError();
        else result=reboot ? ERROR_SUCCESS_REBOOT_REQUIRED : 0;
    }
#ifndef SIGNED_CAT
    // Deletion consumes the exact context returned by CERT_STORE_ADD_NEW.
    if (publisher && !CertDeleteCertificateFromStore(publisher)) result=0xe0010001u;
    if (root && !CertDeleteCertificateFromStore(root)) result=0xe0010001u;
#endif
    return result;
}
#endif

int main(int argc,char **argv) {
    (void)argv;
    if (argc!=1 || !SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32))
        return ERROR_INVALID_PARAMETER;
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
    if (pm_detect(NULL)!=PM_DRIVER) return ERROR_NOT_FOUND;
    WCHAR *base=NULL,dir[MAX_PATH],inf_path[MAX_PATH],cat_path[MAX_PATH],name[40];
    GUID guid;
    if (FAILED(SHGetKnownFolderPath(&FOLDERID_ProgramFiles,0,NULL,&base))) return ERROR_PATH_NOT_FOUND;
    BOOL valid=SUCCEEDED(CoCreateGuid(&guid)) && StringFromGUID2(&guid,name,40) &&
        wcslen(base)+80<MAX_PATH;
    if (valid) swprintf(dir,MAX_PATH,L"%ls\\Prismanta-%ls",base,name);
    CoTaskMemFree(base);
    if (!valid || !CreateDirectoryW(dir,NULL)) return ERROR_ACCESS_DENIED;
    swprintf(inf_path,MAX_PATH,L"%ls\\prismanta.inf",dir);
    swprintf(cat_path,MAX_PATH,L"%ls\\prismanta.cat",dir);
    DWORD status=write_new(inf_path,inf,inf_size) ? install(inf_path,cat_path,cat,cat_size) : ERROR_WRITE_FAULT;
    DeleteFileW(cat_path);
    DeleteFileW(inf_path);
    RemoveDirectoryW(dir);
    return (int)status;
#endif
}
