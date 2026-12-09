# Changelog

## [1.2.1] — 2026-12-09

### Added
- **OpenAPI 3.0 / Swagger JSON**: Embedded `openapi.json` served at `GET /api/v1/openapi.json` and `GET /api/v1/swagger.json` (plus `docs/swagger.json`).

## [1.2.0] — 2026-12-09

### Changed & Fixed
- **True AMOLED Black Dark Mode**: Switched dark theme surface palette to `#000000` / `#09090B` with neutral `#242428` borders.
- **Build-Time Version Injection**: Injected `config.AppVersion` and Inno Setup `MyAppVersion` directly from the release tag in `build.ps1` and `release.yml`.
- **GitHub Pages & README**: Updated download links and feature documentation to match `v1.2.0`.

## [1.1.0] — 2026-12-09

### Added
- **Native Windows Desktop Window (WebView2)**: Hosted the embedded React UI inside a dedicated WebView2 window (`CGO_ENABLED=0`) without launching external browsers.
- **Centralized Process Lifecycle & Shutdown**: Idempotent `shutdownManager` with `sync.WaitGroup` worker draining, Windows Job Object child cleanup (`KILL_ON_JOB_CLOSE`), and synchronous TCP port binding.
- **Settings, Auto-Updater & Policies**: Added Light/Dark/System theme switcher, storage/permission paths, GitHub Releases in-app auto-updater, Terms & Conditions, Privacy Policy, Security Policy, and Developer Connect links.

## [1.0.0] — 2026-12-09

### Added
- **Backend Core**: Pure Go `net/http` REST API with `modernc.org/sqlite` (WAL mode, foreign keys, versioned migrations, immutability triggers).
- **GST & Accounting Engine**: Integer paise & basis-points GST calculations (CGST/SGST/IGST, inclusive/exclusive, rounding policies), double-entry journals, reversals, and idempotent COA seeding.
- **Inventory & Billing**: Multi-unit conversions, immutable `stock_movements`, draft/finalized/cancelled invoice lifecycle, transactional `document_sequences`, and payment allocations.
- **Reports**: Dashboard KPIs, GST Summary (GSTR-1/3B + HSN), Party Ledger Statement (Print + CSV), and Stock Valuation Summary (CSV).
- **React Desktop UI**: Embedded `//go:embed` frontend with keyboard-first billing, `Ctrl+K` command bar, A4 GST printouts, and backup management.
- **Windows Packaging**: Gopher Accountant multi-res `.ico`, embedded `.syso` metadata, native Windows system tray (`fyne.io/systray`), safe `%USERPROFILE%\Documents\GoLedgerly` storage with legacy DB migration, and Inno Setup 6 installer (`GoLedgerly-Setup-1.0.0.exe`).
