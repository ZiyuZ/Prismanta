<div align="center">

<img src="docs/assets/Prismanta-symbol.svg" alt="Prismanta Logo" width="140" />

# Prismanta

**面向松下 LUMIX G100D 的开源拍摄增强固件与原生桌面工作台。**

[English](README.md) · **简体中文**

<p>
  <img src="docs/assets/badges/status-wip.svg" alt="状态: 开发中" />
  <img src="docs/assets/badges/target-g100d.svg" alt="支持机型: LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="固件: C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-gpui.svg" alt="桌面端: Rust + GPUI Kit 1.0" />
  <img src="docs/assets/badges/license-mit.svg" alt="协议: MIT" />
</p>

</div>

## 简介

Prismanta 致力于为 **Panasonic LUMIX G100D** 提供更现代化的拍摄体验，并配套原生桌面工作台 **Prismanta Studio**，让 LUT 管理与固件安装更简单直观。

### 规划中的核心功能

- **相机端增强**：现代化菜单与界面、实时胶片模拟与 LUT 快捷切换、收藏与自定义排序、统一输入与自定义按键、清晰的配置管理。
- **Prismanta Studio（桌面工作台）**：基于 Rust 与 GPUI Kit 打造的原生桌面应用，集成 `.cube` LUT 导入与预览、SD 卡资源打包、安全引导式安装/恢复，以及实时相机 UI 模拟器，普通用户开箱即用，无需安装 Python 环境。

## 目录结构

```text
Prismanta/
├── docs/assets/               # 项目 Logo 与视觉资源
├── firmware/                  # C11 + 最小 ARM 汇编（相机核心、HAL、G100D 适配与模拟器 DLL）
├── crates/                    # Rust 工作区（LUT 工具、刷机、模拟器宿主与 Prismanta Studio）
├── CMakeLists.txt             # 固件与模拟器 DLL 构建配置
├── Cargo.toml                 # Rust 工作区清单
└── ARCHITECTURE.md            # 技术架构与硬件约束说明
```

## 本地开发

```shell
# 检查 Rust 工作区（CLI 与 Prismanta Studio）
cargo check

# 启动 Prismanta Studio
cargo run -p prismanta-studio
```

## 开源协议与致谢

- Prismanta 本体源代码基于 **MIT 协议**开源。
- 内置胶片模拟 LUT 数据（`crates/prismanta-lut/assets/builtin_films.nlut`）源自 **t3mujinpack**（MIT）与 **NOVA**（`frxncyyy/nova`，MIT + Commons Clause 非商用协议），在此致谢。
- 内置参考样片采用 Unsplash 免费许可，仅用于色彩效果预览。
