<p align="center">
  <img src="assets/logo.png" width="120" height="120" alt="GoLedgerly Logo" />
</p>

<h1 align="center">GoLedgerly</h1>

<p align="center"><em>Fast, offline-first Indian GST billing, inventory &amp; double-entry accounting.</em></p>

<p align="center"><em>A native Windows desktop &amp; LAN-ready accounting application for Indian electrical and hardware wholesalers, built in pure Go, SQLite &amp; React.</em></p>

<p align="center">
  <a href="https://jojin1709.github.io/goledgerly/"><img src="https://img.shields.io/badge/Website-jojin1709.github.io%2Fgoledgerly-047857?style=flat-square" alt="Website"></a>
  <a href="https://github.com/jojin1709/goledgerly/releases/latest"><img src="https://img.shields.io/github/v/release/jojin1709/goledgerly?style=flat-square&color=047857" alt="Latest Release"></a>
  <a href="https://github.com/jojin1709/goledgerly/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/jojin1709/goledgerly/release.yml?branch=main&style=flat-square&label=build" alt="Build"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-047857?style=flat-square" alt="License: GPL-3.0"></a>
  <a href="https://go.dev"><img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22+"></a>
  <a href="https://react.dev"><img src="https://img.shields.io/badge/React-TypeScript-2563EB?style=flat-square&logo=react&logoColor=white" alt="React + TypeScript"></a>
  <br>
  <a href="https://github.com/jojin1709/goledgerly"><img src="https://img.shields.io/github/stars/jojin1709/goledgerly?style=social" alt="GitHub stars"></a>
  <a href="https://github.com/sponsors/jojin1709"><img src="https://img.shields.io/github/sponsors/jojin1709?style=social&label=Sponsor" alt="GitHub Sponsors"></a>
</p>

<p align="center">Single-Binary Go + Embedded React · Zero Electron Overhead · Integer Paise GST Engine · Local SQLite WAL</p>

<p align="center">
  <a href="https://jojin1709.github.io/goledgerly/">Website</a> ·
  <a href="https://github.com/jojin1709/goledgerly/releases/latest">Download</a> ·
  <a href="web-ui/API_CONTRACT.md">API Contract</a> ·
  <a href="https://jojin1709.github.io/goledgerly/swagger.html">Swagger UI</a> ·
  <a href="https://jojin1709.github.io/goledgerly/swagger.json">swagger.json</a> ·
  <a href="web-ui/API_GAPS.md">API Gaps</a> ·
  <a href="https://github.com/jojin1709/goledgerly/issues">Issues</a>
</p>

<p align="center">Made in India 🇮🇳 by <a href="https://github.com/jojin1709">JOJIN JOHN</a> · <a href="https://github.com/sponsors/jojin1709">❤️ Sponsor me</a> · <a href="https://www.linkedin.com/in/jojin-john/">LinkedIn</a></p>

---

## Why GoLedgerly

- **Native Windows Desktop Window (WebView2)** — Single `~11 MB` Windows executable (`GoLedgerly.exe`) with the compiled React frontend embedded via `//go:embed`, a native WebView2 desktop window, AMOLED Black Dark Mode, Windows system tray integration, and in-app GitHub Releases auto-updates. Never opens Chrome or Edge separately.
- **Exact Integer Accounting** — All currency values are stored as `int64` paise (`1 INR = 100 paise`) and GST rates in basis points (`1800 = 18.00%`). No `float64` arithmetic is used for financial or stock calculations.
- **Indian GST Billing Engine** — Deterministic CGST + SGST (intra-state), IGST (inter-state / SEZ), 5%/12%/18%/28%/zero-rated/exempt slabs, tax-exclusive & tax-inclusive pricing, and A4 GST invoice printouts.
- **Multi-Unit Inventory Ledger** — Convert between base and alternate units (e.g., `1 Box = 12 Pieces`) with immutable `stock_movements`, reorder alerts, and historical cost valuation.
- **Double-Entry Accounting** — Balanced journal posting (`Total Debits = Total Credits`), database triggers protecting finalized invoices and posted journals, and reversal entries on cancellation.
- **Safe Data Storage & Online Backups** — Stores accounting data safely in `%USERPROFILE%\Documents\GoLedgerly` (separate from program files), migrates legacy databases cleanly via `VACUUM INTO`, and verifies online backups with `PRAGMA integrity_check` + SHA-256.

---

## Download & Install (Windows)

1. Download **`GoLedgerly-Setup-*.exe`** (Windows Installer) or **`GoLedgerly.exe`** (standalone) from **[GitHub Releases](https://github.com/jojin1709/goledgerly/releases/latest)**.
2. Run `GoLedgerly-Setup-*.exe` (if Windows SmartScreen prompts for new unsigned apps, click **More info → Run anyway**). The installer automatically installs Microsoft Edge WebView2 Runtime if not already present.
3. Launch **GoLedgerly** from your Desktop or Start Menu — it opens directly in its own native desktop window and sits quietly in the Windows system tray.

> **Upgrades & Uninstall Safety:** Installing a new version closes running `GoLedgerly.exe` instances and updates only `{autopf}\GoLedgerly`. Uninstalling removes only program files and shortcuts. Your accounting database, backups, and logs in `%USERPROFILE%\Documents\GoLedgerly` are **never** deleted or overwritten.

---

## Data, Backup & Tray Behavior

| Resource | Default Path |
| --- | --- |
| **Database** | `%USERPROFILE%\Documents\GoLedgerly\data\goledgerly.db` |
| **Backups** | `%USERPROFILE%\Documents\GoLedgerly\backups\` |
| **Logs** | `%USERPROFILE%\Documents\GoLedgerly\logs\goledgerly.log` |

- **System Tray Menu**:
  - **Open GoLedgerly** — Focuses and restores the native GoLedgerly desktop window.
  - **Open Data & Backups Folder** — Opens `%USERPROFILE%\Documents\GoLedgerly` in Windows File Explorer.
  - **Exit GoLedgerly** — Gracefully shuts down the desktop window, HTTP server, background workers, and SQLite.
- **CLI Flags**: `-headless` (run backend without desktop window), `-no-tray` (disable system tray).
- **In-App Updates & Themes**: Switch between Light, **AMOLED Black Dark Mode**, and System themes, inspect local storage paths, read Terms/Privacy/Security policies, and check/install updates directly under **Settings & About**.
- **Legacy Migration**: If `%USERPROFILE%\Documents\GoLedgerly\data\goledgerly.db` does not exist and a single Phase 4 database exists at `./data/goledgerly.db` or `<exe-dir>\data\goledgerly.db`, GoLedgerly checkpoints WAL, snapshots it via `VACUUM INTO`, verifies integrity, and copies legacy `.db` backups without deleting the original files.

---

## Keyboard-First Billing Shortcuts

| Shortcut | Action |
| --- | --- |
| `Ctrl + K` | Open Global Command & Search Bar |
| `F2` | Focus Party Search |
| `F4` | Add New Line Item |
| `Enter` | Move to Next Cell / Auto-Add Row |
| `Shift + Delete` | Remove Active Line Item |
| `Ctrl + Enter` | Finalize Invoice (with Confirmation) |

---

## Architecture

```text
├── assets/                   # Brand icon (goledgerly.ico 16/32/48/256 + logo.svg)
├── backend/
│   ├── cmd/
│   │   ├── genicon/          # Multi-resolution .ico generator
│   │   └── server/           # GUI entrypoint, system tray, .syso metadata
│   └── internal/
│       ├── accounting/       # Double-entry journals, reversals, COA seeding
│       ├── auth/             # Argon2id password hashing & HMAC bearer tokens
│       ├── backup/           # VACUUM INTO online backups, SHA-256, retention, restore
│       ├── billing/          # Integer GST engine, invoices, payments & allocations
│       ├── company/          # Business & GST settings
│       ├── config/           # Documents path resolution, local/LAN config
│       ├── db/               # SQLite WAL, embedded migrations, legacy migration
│       ├── handlers/         # Standard net/http REST JSON handlers
│       ├── inventory/        # Multi-unit catalog & immutable stock_movements
│       ├── middleware/       # slog logging, explicit-allowlist CORS, LAN RBAC
│       ├── party/            # Customers, suppliers, ledger-derived balances
│       ├── reports/          # Dashboard, GST Summary, Party Statement, Stock Valuation
│       └── server/           # Router & //go:embed React UI fallback
├── installer/                # Inno Setup 6 script (GoLedgerly.iss)
├── web-ui/                   # React + TypeScript + Tailwind CSS frontend
└── build.ps1                 # End-to-end Windows executable & installer build script
```

---

## Development & Building from Source

### Run Backend & Frontend in Development

```powershell
# Terminal 1: Go backend (http://127.0.0.1:8080)
cd backend
go mod tidy
go test -race -count=1 ./...
go run ./cmd/server -no-tray -headless

# Terminal 2: React frontend (http://localhost:5173)
cd web-ui
npm.cmd install
npm.cmd test
npm.cmd run dev
```

### Build `dist/GoLedgerly.exe` & Inno Setup Installer

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

If [Inno Setup 6](https://jrsoftware.org/isdl.php) (`ISCC.exe`) is installed, `build.ps1` produces both `dist/GoLedgerly.exe` and `dist/GoLedgerly-Setup-1.0.0.exe`.

### LAN Deployment Mode

```powershell
$env:GOLEDGERLY_MODE = "lan"
$env:GOLEDGERLY_HOST = "0.0.0.0"
$env:GOLEDGERLY_PORT = "8080"
$env:GOLEDGERLY_AUTH_SECRET = "replace-with-strong-32-char-secret"
$env:GOLEDGERLY_ALLOWED_ORIGINS = "http://192.168.1.10:5173"
go run ./cmd/server
```

---

## Sponsors

<p align="center">
  <strong>GoLedgerly</strong> is free and open-source under GPL-3.0. If it helps your business or workflow, please consider sponsoring development.<br>
  Your support helps fund code-signing certificates, GST compliance testing, and new features.
</p>

<p align="center">
  <a href="https://github.com/sponsors/jojin1709"><img src="https://img.shields.io/badge/Sponsor_on_GitHub-%E2%9D%A4-db61a2?style=for-the-badge&logo=githubsponsors&logoColor=white" alt="Sponsor on GitHub"></a>
  <a href="https://buymeacoffee.com/jojin1709"><img src="https://img.shields.io/badge/Buy_me_a_coffee-%E2%98%95-FFDD00?style=for-the-badge&logo=buymeacoffee&logoColor=black" alt="Buy me a coffee"></a>
</p>

---

## License & Credits

GoLedgerly is licensed under the **[GNU General Public License v3.0 (GPL-3.0)](LICENSE)** — derivatives and redistributions must remain open-source under GPL-3.0.

- [LICENSE](LICENSE) · [SECURITY.md](SECURITY.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) · [CHANGELOG.md](CHANGELOG.md)

<p align="center">
  <sub>Developed by <strong>JOJIN JOHN</strong> · <a href="https://www.linkedin.com/in/jojin-john/">LinkedIn</a> · <a href="https://github.com/jojin1709">GitHub</a> · <a href="mailto:jojinn1709@gmail.com">jojinn1709@gmail.com</a></sub>
</p>
