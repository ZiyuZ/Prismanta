<div align="center">

<img src="docs/assets/Prismanta-symbol.svg" alt="Prismanta Logo" width="140" />

# Prismanta

**An open-source shooting enhancement suite & native desktop studio for Panasonic LUMIX G100D.**

**English** · [简体中文](README.zh-CN.md)

<p>
  <img src="docs/assets/badges/status-wip.svg" alt="Status: WIP" />
  <img src="docs/assets/badges/target-g100d.svg" alt="Target: LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="Firmware: C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-gpui.svg" alt="Studio: Rust + GPUI Kit 1.0" />
  <img src="docs/assets/badges/license-mit.svg" alt="License: MIT" />
</p>

</div>

## Overview

Prismanta brings a modern shooting experience to the **Panasonic LUMIX G100D**, paired with **Prismanta Studio**—a native desktop app for LUT management and guided installation.

### Planned Capabilities

- **On-Camera Experience**: Modernized UI, real-time film simulation and LUT quick switching, favorites and custom ordering, unified custom key mapping, and clean configuration management.
- **Prismanta Studio**: Native desktop workbench built with Rust and GPUI Kit for importing/previewing `.cube` LUTs, packing SD card resources, safe RAM/Flash installation, and running the live camera UI simulator—with zero Python runtime required.

## Repository Layout

```text
Prismanta/
├── docs/assets/               # Logos and visual assets
├── firmware/                  # C11 + minimal ARM ASM (camera core, HAL, G100D target, sim DLL)
├── crates/                    # Rust workspace (LUT tools, flasher, simulator host, Prismanta Studio)
├── CMakeLists.txt             # Firmware & simulator DLL build definition
├── Cargo.toml                 # Rust workspace manifest
└── ARCHITECTURE.md            # Technical architecture & hardware constraints
```

## Development

```shell
# Check the Rust workspace (CLI & Prismanta Studio)
cargo check

# Launch Prismanta Studio
cargo run -p prismanta-studio
```

## License & Acknowledgments

- Prismanta source code is licensed under the **MIT License**.
- Built-in film simulation LUT tables (`crates/prismanta-lut/assets/builtin_films.nlut`) are derived from **t3mujinpack** (MIT) and **NOVA** (`frxncyyy/nova`, MIT + Commons Clause — non-commercial use only).
- Sample reference photographs are provided under the Unsplash License for preview purposes.
