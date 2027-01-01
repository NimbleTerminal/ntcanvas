# Changelog

## 0.4.0 — 2027-01-01

- Require Go 1.27.
- Update to Bubble Tea v2.4.2 and Lip Gloss v2.1.2. The examples also move to Booba v0.16.1.

## 0.3.1 — 2026-12-13

- Eliminate steady-state per-cell allocations when writing to `GraphemeGrid`
  without pinning caller backing strings. Printable ASCII, Latin-1 supplement,
  `U+FFFD`, and `U+2500..U+28FF` (box drawing, block elements, geometric shapes,
  miscellaneous symbols, dingbats, supplemental arrows, and braille) use shared
  static strings; other clusters are cloned once into a bounded per-grid intern
  table preserved across `Clear` and `Resize`; and `FillRect` resolves its owned
  cluster string once per call. On an `80×24` grid:
  - `SetGrapheme` (ASCII): `1,920 allocs/op` (`1,920 B/op`) → `0 allocs/op` (`0 B/op`)
  - `SetGrapheme` (box drawing): `1,920 allocs/op` (`6,144 B/op`) → `0 allocs/op` (`0 B/op`)
  - `SetGrapheme` (wide rune, 960 cells): `960 allocs/op` (`3,072 B/op`) → `0 allocs/op` (`0 B/op`)
  - `FillRect` (`72×20` with `" "`): `1,440 allocs/op` (`1,440 B/op`) → `0 allocs/op` (`0 B/op`)
  - `SetTextWithStyle` (`80`-column row): `80 allocs/op` (`80 B/op`) → `0 allocs/op` (`0 B/op`)
  - `SetLines` (`24×80` rows): `1,920 allocs/op` (`1,920 B/op`) → `0 allocs/op` (`0 B/op`)
  - `Clear` and unchanged `Resize`: `0 allocs/op` → `0 allocs/op`
- Eliminate per-cell boundary-check allocations in `GraphemeGrid.Render` for
  standalone non-ASCII runes and pre-size its output builder (`80×24` `Render`:
  ASCII `11 allocs/op`, `8,440 B/op` → `1 alloc/op`, `3,072 B/op`; box drawing
  `3,830 allocs/op`, `55,352 B/op` → `1 alloc/op`, `6,912 B/op`; wide rune
  `1,908 allocs/op`, `27,704 B/op` → `1 alloc/op`, `4,096 B/op`).

## 0.3.0 — 2026-12-12

- Update Go dependencies, including Bubble Tea v2.3.0 and booba v0.14.0.
  Browser demos now use upstream Bubble Tea without a separate Go workspace.
- Update development and CI to Go 1.27.5, validate with Node 26.15.0, refresh
  pinned lint and vulnerability tools, and generate browser runtime notices from
  the pinned booba module.

## 0.2.0 — 2026-11-17

- Update Lip Gloss to v2.1.1, bubblezone to v2.0.1, and the examples and
  browser runtime to booba v0.13.0.
- Add `nimbleterminal.dev/ntcanvas/grid` (package `ntcanvasgrid`): `RuneGrid`,
  `GraphemeGrid`, `CellStyle` and its colors and attributes, `Point`,
  `Float64Point` and the coordinate conversions, `RasterLine`, `RasterLineAA`,
  `SanitizeText`, `SizeLimits`, and `ValidateSize`, importing neither Bubble
  Tea, Lip Gloss, nor bubblezone. A program that only fills a grid and renders
  it to a string, such as a renderer or a command-line tool, can import it
  and link none of them. Package `ntcanvas` re-exports all of it under the
  same names, as type aliases and forwarding functions, so existing code is
  unchanged and a grid from either package is the same type.
- The unchecked `RuneGrid` and `GraphemeGrid` constructors and `Resize` now
  guard allocation arithmetic by their own cell size rather than the larger
  `StyledRuneGrid` cell, so they refuse only sizes that would truly overflow.
  `ntcanvas.ValidateSize` and the checked constructors in package `ntcanvas`
  keep the conservative check for all three cell types;
  `ntcanvasgrid.ValidateSize` and the grids' `ResizeChecked` check for the
  larger compact cell, `GraphemeCell`.
- Fix rendered column loss for standalone Unicode marks that attach through
  ZWNJ. Grapheme grids and single-column rune grids render these as replacement
  characters while preserving stored text.

## 0.1.4 — 2026-11-04

- Migrate the examples and browser runtime to `nimbleterminal.dev/booba` v0.12.1
  and update booba web links to `github.com/NimbleTerminal/booba`.

## 0.1.3 — 2026-10-30

- Update the examples to go-booba v0.10.7 for browser terminal box-drawing
  continuity, improved font defaults, and Safari WebTransport connection fixes.

## 0.1.2 — 2026-10-28

- Update example dependencies to go-booba v0.10.5 and the browser-only Bubble
  Tea fork to its latest WASM revision, including browser clipboard, mouse-wheel,
  and GPU color-emoji fixes.
- Refresh native and example dependencies to Bubble Tea v2.1.1 and the latest
  Ultraviolet revision. Update development and CI to Go 1.27.3, validate with
  Node 26.12.1, and refresh pinned Go lint and vulnerability tools.

## 0.1.1 — 2026-10-19

- Ignore key releases in the logo example, document shared mouse-zone IDs in
  model copies, and avoid reallocating grids when dimensions are unchanged.
- Complete public API documentation and correct PgUp/PgDown help labels.
- Test the minimum supported Go version and clarify development requirements.

## 0.1.0 — 2026-10-13

Initial release of ntcanvas, a terminal-cell canvas library for Go extracted
from NTCharts.

- Styled rune, compact rune, and Unicode grapheme grids.
- Bubble Tea viewports with keyboard and mouse panning, including shared grids.
- Cell styling, clipped drawing and copying, resizing, and antialiased lines.
- Native examples and interactive browser demos.
