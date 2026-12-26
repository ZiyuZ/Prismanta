//! Per-install catalog signature. No persistent key container, exported key or shared CA.
use std::{
    io,
    ptr::{null, null_mut},
};
use windows_sys::{Win32::Security::Cryptography::*, core::w};

fn ok(value: i32) -> io::Result<()> {
    if value == 0 {
        Err(io::Error::last_os_error())
    } else {
        Ok(())
    }
}

struct SigningContext {
    provider: usize,
    key: usize,
    cert: *mut CERT_CONTEXT,
}
impl Drop for SigningContext {
    fn drop(&mut self) {
        unsafe {
            if !self.cert.is_null() {
                CertFreeCertificateContext(self.cert);
            }
            if self.key != 0 {
                NCryptFreeObject(self.key);
            }
            if self.provider != 0 {
                NCryptFreeObject(self.provider);
            }
        }
    }
}

pub fn sign_catalog() -> io::Result<(Vec<u8>, Vec<u8>)> {
    let mut ctx = SigningContext {
        provider: 0,
        key: 0,
        cert: null_mut(),
    };
    // SAFETY: all input buffers live through the synchronous calls. Only the encoded
    // public certificate leaves this function. An unnamed CNG key is ephemeral.
    unsafe {
        let status = |hr: i32| {
            if hr < 0 {
                Err(io::Error::from_raw_os_error(hr))
            } else {
                Ok(())
            }
        };
        status(NCryptOpenStorageProvider(
            &mut ctx.provider,
            MS_KEY_STORAGE_PROVIDER,
            0,
        ))?;
        status(NCryptCreatePersistedKey(
            ctx.provider,
            &mut ctx.key,
            BCRYPT_RSA_ALGORITHM,
            null(),
            0,
            0,
        ))?;
        status(NCryptSetProperty(
            ctx.key,
            NCRYPT_LENGTH_PROPERTY,
            2048u32.to_le_bytes().as_ptr(),
            4,
            0,
        ))?;
        status(NCryptFinalizeKey(ctx.key, 0))?;
        let mut name = [0u8; 256];
        let mut subject = CRYPT_INTEGER_BLOB {
            cbData: name.len() as u32,
            pbData: name.as_mut_ptr(),
        };
        ok(CertStrToNameW(
            X509_ASN_ENCODING,
            w!("CN=Prismanta G100D WinUSB (local installation)"),
            CERT_X500_NAME_STR,
            null(),
            subject.pbData,
            &mut subject.cbData,
            null_mut(),
        ))?;
        let algorithm = CRYPT_ALGORITHM_IDENTIFIER {
            pszObjId: szOID_RSA_SHA256RSA.cast_mut(),
            ..Default::default()
        };
        // DER: ExtendedKeyUsage ::= SEQUENCE { id-kp-codeSigning }.
        let mut eku = [0x30u8, 10, 6, 8, 43, 6, 1, 5, 5, 7, 3, 3];
        let mut ext = CERT_EXTENSION {
            pszObjId: szOID_ENHANCED_KEY_USAGE.cast_mut(),
            fCritical: 0,
            Value: CRYPT_INTEGER_BLOB {
                cbData: eku.len() as u32,
                pbData: eku.as_mut_ptr(),
            },
        };
        let extensions = CERT_EXTENSIONS {
            cExtension: 1,
            rgExtension: &mut ext,
        };

        ctx.cert = CertCreateSelfSignCertificate(
            ctx.key,
            &subject,
            CERT_CREATE_SELFSIGN_NO_KEY_INFO,
            null(),
            &algorithm,
            null(),
            null(),
            &extensions,
        );
        if ctx.cert.is_null() {
            return Err(io::Error::last_os_error());
        }
        let mut signer = CMSG_SIGNER_ENCODE_INFO {
            cbSize: size_of::<CMSG_SIGNER_ENCODE_INFO>() as u32,
            pCertInfo: (*ctx.cert).pCertInfo,
            Anonymous: CMSG_SIGNER_ENCODE_INFO_0 {
                hNCryptKey: ctx.key,
            },
            dwKeySpec: CERT_NCRYPT_KEY_SPEC,
            HashAlgorithm: CRYPT_ALGORITHM_IDENTIFIER {
                pszObjId: szOID_NIST_sha256.cast_mut(),
                ..Default::default()
            },
            ..Default::default()
        };
        let mut encoded = CRYPT_INTEGER_BLOB {
            pbData: (*ctx.cert).pbCertEncoded,
            cbData: (*ctx.cert).cbCertEncoded,
        };
        let info = CMSG_SIGNED_ENCODE_INFO {
            cbSize: size_of::<CMSG_SIGNED_ENCODE_INFO>() as u32,
            cSigners: 1,
            rgSigners: &mut signer,
            cCertEncoded: 1,
            rgCertEncoded: &mut encoded,
            ..Default::default()
        };
        let encoding = X509_ASN_ENCODING | PKCS_7_ASN_ENCODING;
        let ctl = CertCreateCTLContext(encoding, super::CAT.as_ptr(), super::CAT.len() as u32);
        if ctl.is_null() {
            return Err(io::Error::last_os_error());
        }
        let sign = |out, n| {
            ok(CryptMsgSignCTL(
                encoding,
                (*ctl).pbCtlContent,
                (*ctl).cbCtlContent,
                &info,
                0,
                out,
                n,
            ))
        };
        let mut n = 0;
        let result = sign(null_mut(), &mut n).and_then(|_| {
            let mut bytes = vec![0; n as usize];
            sign(bytes.as_mut_ptr(), &mut n)?;
            bytes.truncate(n as usize);
            Ok(bytes)
        });
        CertFreeCTLContext(ctl);
        let bytes = result?;
        #[cfg(test)]
        {
            let signed = CertCreateCTLContext(encoding, bytes.as_ptr(), bytes.len() as u32);
            assert!(!signed.is_null());
            let verified = ok(CryptMsgControl(
                (*signed).hCryptMsg,
                0,
                CMSG_CTRL_VERIFY_SIGNATURE,
                (*ctx.cert).pCertInfo.cast(),
            ));
            CertFreeCTLContext(signed);
            verified?;
        }
        Ok((
            bytes,
            std::slice::from_raw_parts(encoded.pbData, encoded.cbData as usize).to_vec(),
        ))
    }
}
// Never replace or remove an existing certificate. Deletion consumes the context.
pub struct TemporaryTrust(*mut CERT_CONTEXT);
impl TemporaryTrust {
    pub fn add(store_name: &[u16], cert: &[u8]) -> io::Result<Self> {
        unsafe {
            let store = CertOpenStore(
                CERT_STORE_PROV_SYSTEM_W,
                0,
                0,
                CERT_SYSTEM_STORE_LOCAL_MACHINE | CERT_STORE_OPEN_EXISTING_FLAG,
                store_name.as_ptr().cast(),
            );
            if store.is_null() {
                return Err(io::Error::last_os_error());
            }
            let mut context = null_mut();
            let result = ok(CertAddEncodedCertificateToStore(
                store,
                X509_ASN_ENCODING,
                cert.as_ptr(),
                cert.len() as u32,
                CERT_STORE_ADD_NEW,
                &mut context,
            ));
            CertCloseStore(store, 0);
            result.map(|_| Self(context))
        }
    }

    pub fn remove(&mut self) -> io::Result<()> {
        let context = std::mem::replace(&mut self.0, null_mut());
        if !context.is_null() {
            unsafe {
                ok(CertDeleteCertificateFromStore(context))?;
            }
        }
        Ok(())
    }
}
impl Drop for TemporaryTrust {
    fn drop(&mut self) {
        let _ = self.remove();
    }
}
