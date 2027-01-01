// Sign the embedded catalog in memory with an unnamed, non-persistent CNG key.
// The key is destroyed before installing or adding any temporary trust.
#include <ncrypt.h>
#include <wincrypt.h>

static PCCERT_CONTEXT sign_catalog(const BYTE *cat, DWORD length, BYTE **out, DWORD *size) {
    NCRYPT_PROV_HANDLE provider=0;
    NCRYPT_KEY_HANDLE key=0;
    PCCERT_CONTEXT cert=NULL;
    PCCTL_CONTEXT ctl=NULL;
    BOOL ok=FALSE;
    // The catalog signer is an end entity. It never issues certificates.
    BYTE name[512], basic[]={0x30,0}, usage[]={3,2,7,0x80};
    BYTE eku[]={0x30,10,6,8,43,6,1,5,5,7,3,3};
    CERT_NAME_BLOB subject={sizeof(name),name};
    CERT_EXTENSION ext[]={
        {szOID_BASIC_CONSTRAINTS2,TRUE,{sizeof(basic),basic}},
        {szOID_KEY_USAGE,TRUE,{sizeof(usage),usage}},
        {szOID_ENHANCED_KEY_USAGE,FALSE,{sizeof(eku),eku}}
    };
    CERT_EXTENSIONS extensions={3,ext};
    CRYPT_ALGORITHM_IDENTIFIER algorithm={.pszObjId=szOID_RSA_SHA256RSA};
    DWORD encoding=X509_ASN_ENCODING|PKCS_7_ASN_ENCODING;
    phase(PM_KEY);
    SECURITY_STATUS status=NCryptOpenStorageProvider(&provider,MS_KEY_STORAGE_PROVIDER,0);
    if (!status) status=NCryptCreatePersistedKey(provider,&key,BCRYPT_RSA_ALGORITHM,NULL,0,0);
    if (!status) status=NCryptFinalizeKey(key,0);
    if (status) { failure((DWORD)status); goto cleanup; }
    phase(PM_CERT);
    if (!CertStrToNameW(X509_ASN_ENCODING,L"CN=Prismanta G100D WinUSB (local installation)",
            CERT_X500_NAME_STR,NULL,name,&subject.cbData,NULL)) goto cleanup;
    cert=CertCreateSelfSignCertificate(key,&subject,CERT_CREATE_SELFSIGN_NO_KEY_INFO,
                                      NULL,&algorithm,NULL,NULL,&extensions);
    if (!cert) goto cleanup;
    phase(PM_SIGN);
    CMSG_SIGNER_ENCODE_INFO signer={.cbSize=sizeof(signer),.pCertInfo=cert->pCertInfo,
        .hNCryptKey=key,.dwKeySpec=CERT_NCRYPT_KEY_SPEC,.HashAlgorithm={.pszObjId=szOID_NIST_sha256}};
    CERT_BLOB blob={cert->cbCertEncoded,cert->pbCertEncoded};
    CMSG_SIGNED_ENCODE_INFO info={.cbSize=sizeof(info),.cSigners=1,.rgSigners=&signer,
                                  .cCertEncoded=1,.rgCertEncoded=&blob};
    ctl=CertCreateCTLContext(encoding,cat,length);
    if (!ctl || !CryptMsgSignCTL(encoding,ctl->pbCtlContent,ctl->cbCtlContent,&info,0,NULL,size))
        goto cleanup;
    *out=malloc(*size);
    if (!*out) { failure(ERROR_OUTOFMEMORY); goto cleanup; }
    ok=CryptMsgSignCTL(encoding,ctl->pbCtlContent,ctl->cbCtlContent,&info,0,*out,size);
cleanup:
    if (!ok && !report.failure) failure(GetLastError());
    if (ctl) CertFreeCTLContext(ctl);
    if (key) NCryptFreeObject(key);
    if (provider) NCryptFreeObject(provider);
    if (!ok && cert) { CertFreeCertificateContext(cert); cert=NULL; }
    return cert;
}
