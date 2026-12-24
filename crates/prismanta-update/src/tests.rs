use super::*;

#[test]
fn response_limit_accepts_exact_size_and_rejects_extra_data() {
    let limit = 83_791;
    for size in [limit - 1, limit, limit + 1, limit + 2] {
        let mut body = ureq::Body::builder().data(vec![0u8; size]);
        let result = read_body(&mut body, limit as u64);
        if size <= limit {
            assert_eq!(result.unwrap().len(), size);
        } else {
            assert!(result.is_err());
        }
    }
}

fn listing(p: Product, s: &str, preview: bool) -> Listing {
    let version = Version::parse(s).unwrap();
    Listing {
        tag_name: format!("{}{s}", p.prefix()),
        draft: false,
        prerelease: preview,
        assets: vec![Asset {
            name: p.archive(&version),
            size: 1,
            digest: Some(format!("sha256:{}", "12".repeat(32))),
            state: "uploaded".into(),
        }],
    }
}

#[test]
fn channels_and_semver_are_independent() {
    let mut stable = Updates::default();
    let mut alpha = Updates::default();
    for (result, v) in [(&mut stable, "0.1.0"), (&mut alpha, "0.1.0-alpha.1")] {
        let current = Version::parse(v).unwrap();
        let mut draft = listing(Product::Studio, "9.0.0", false);
        draft.draft = true;
        let mut wrong = listing(Product::Firmware, "9.0.0", false);
        wrong.tag_name = "firmware-gx80-v9.0.0".into();
        let mut invalid = listing(Product::Firmware, "8.0.0", false);
        invalid.assets[0].digest = None;
        for l in [
            draft,
            wrong,
            invalid,
            listing(Product::Firmware, "0.1.10", true),
            listing(Product::Firmware, "0.1.9", false),
            listing(Product::Studio, "0.2.0-alpha.11", true),
            listing(Product::Studio, "0.2.0-alpha.2", true),
            listing(Product::Studio, "0.1.0", false),
        ] {
            result.consider(l, &current);
        }
    }
    assert!(stable.studio.is_none());
    assert_eq!(stable.firmware.unwrap().version.to_string(), "0.1.9");
    assert_eq!(alpha.studio.unwrap().version.to_string(), "0.2.0-alpha.11");
    assert_eq!(alpha.firmware.unwrap().version.to_string(), "0.1.10");
}

#[test]
fn card_presence_does_not_imply_a_newer_version() {
    let card = CardFirmware::Version("0.1.9".into());
    assert!(newer_than_card(Some("0.1.10"), Some(&card)));
    assert!(!newer_than_card(Some("0.1.9"), Some(&card)));
    assert!(would_downgrade(Some("0.1.8"), Some(&card)));
    assert!(would_downgrade(None, Some(&card)));
    assert!(!would_downgrade(Some("0.1.10"), Some(&card)));
    assert!(!newer_than_card(
        Some("0.1.10"),
        Some(&CardFirmware::Missing)
    ));
}

#[test]
fn package_roundtrip_rejects_wrong_target_version_and_corruption() -> Result<()> {
    let work = tempfile::tempdir()?;
    let dir = work.path();
    let loader = b"G100testPrismanta v0.1.6\0PRISM:PMS2F\0";
    for name in archive::FILES {
        fs::write(dir.join(name), b"MZtest")?
    }
    fs::write(dir.join("G100DLDR.BIN"), loader)?;
    fs::write(
        dir.join("G100DLDR.BIN.version"),
        format!("0.1.6 {}", hex::encode(Sha256::digest(loader))),
    )?;
    fs::write(dir.join("private.log"), b"omit")?;
    for (product, v) in [
        (Product::Firmware, "0.1.6"),
        (Product::Studio, "0.1.0-alpha.1"),
    ] {
        let version = Version::parse(v)?;
        bundle(product, &version, dir, dir)?;
        let bytes = fs::read(dir.join(product.archive(&version)))?;
        let mut r = Release {
            product,
            version,
            size: bytes.len() as u64,
            digest: Sha256::digest(&bytes).into(),
        };
        let stage = tempfile::tempdir()?;
        r.verify_download(&bytes, stage.path())?;
        assert!(!stage.path().join("private.log").exists());
        assert_eq!(
            stage.path().join(archive::APP).exists(),
            product == Product::Studio
        );
        if product == Product::Firmware {
            let path = dir.join(CACHE);
            fs::write(&path, [&r.digest[..], &bytes].concat())?;
            assert_eq!(cached(dir)?.version(), Some("0.1.6"));
            fs::write(path, &bytes)?;
            assert!(cached(dir).is_err());
        }
        let wrong = tempfile::tempdir()?;
        r.digest[0] ^= 1;
        assert!(r.verify_download(&bytes, wrong.path()).is_err());
        assert_eq!(fs::read_dir(wrong.path())?.count(), 0);
        r.digest[0] ^= 1;
        r.version.patch += 1;
        assert!(r.verify_download(&bytes, wrong.path()).is_err());
        assert!(
            archive::verify(&bytes, Product::Studio, None, tempfile::tempdir()?.path()).is_err()
        );
    }
    fs::write(dir.join("G100DLDR.BIN.version"), "0.1.6 wrong")?;
    assert!(bundle(Product::Firmware, &Version::new(0, 1, 6), dir, dir).is_err());
    Ok(())
}
