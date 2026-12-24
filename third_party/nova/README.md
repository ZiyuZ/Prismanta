# NOVA film canister renderer

The C renderer is adapted from
[NOVA](https://github.com/frxncyyy/nova/tree/a9cc1b0e83dbb9e46ed2e8461c1ce703b6fa3fb1/developer/src)
by frxncyyy and the NOVA contributors. [LICENSE](LICENSE) contains the
upstream MIT terms and Commons Clause restriction on selling the software.
NOVA credits [M-Film](https://github.com/HNGSeries/mfilm-canon-film-simulation)
for the cylinder, lighting and label designs.

- `canister.c` adapts the geometry, shading, paint and text routines in
  `can.c` and `gfx.c` to a caller-owned premultiplied RGBA surface.
  `canister.h` exposes a single draw call with a shared workspace.
- `stocks.h` maps Prismanta NLUT names to the 21 corresponding stock
  descriptions from `filmdb.c` and three GR labels designed for Prismanta. Unknown records get the generic card label.
- `label_font.h` contains the Barlow Condensed glyph data and metrics
  from `assets.c`. See [OFL-Barlow.txt](OFL-Barlow.txt).

Both sizes use zero rotation, light and leader at 256, filtering enabled
and no floor reflection. Studio draws at scale 256 on a transparent
172 × 196 surface. With `PM_STUDIO_LABEL_AA`, the desktop renderer keeps
the original 4-bit glyph coverage through the lighting pass and blends
the two ink colours after shading. Studio downsamples the premultiplied
result before caching the requested card (86 × 98) or slot (43 × 49) size.
The simulator draws at scale 98 in a 65 × 75 area of its framebuffer.
Neither build requires a NOVA checkout or pre-rendered canister images.
