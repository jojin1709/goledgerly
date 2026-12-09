# Contributing to GoLedgerly

Thank you for your interest in contributing to **GoLedgerly**!

## Development Setup

1. **Backend (Go 1.22+)**:
   ```powershell
   cd backend
   go test -race -count=1 ./...
   ```
2. **Frontend (Node.js 20+ / npm)**:
   ```powershell
   cd web-ui
   npm install
   npm test
   npm run build
   ```

## Guidelines

- Keep all financial values in integer `int64` paise and GST rates in basis points (`int64`). Never introduce `float64` for money or stock quantities.
- Preserve immutability of finalized invoices, posted journal entries, and stock movements.
- Add unit/integration tests for any new business rule or API endpoint.
- All contributions are licensed under the **GNU General Public License v3.0 (GPL-3.0)**.
