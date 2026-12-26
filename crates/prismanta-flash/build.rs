fn main() {
    println!("cargo:rerun-if-env-changed=PRISMANTA_USB_CAT");
    println!("cargo:rustc-check-cfg=cfg(usb_catalog)");
    if let Some(cat) = std::env::var_os("PRISMANTA_USB_CAT") {
        println!("cargo:rerun-if-changed={}", cat.to_string_lossy());
        println!("cargo:rustc-cfg=usb_catalog");
    }
}
