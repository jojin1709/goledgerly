# GoLedgerly API Gaps (Updated for Phase 4)

## Resolved in Phase 4
- **Dashboard Financial Aggregation (`GET /api/v1/reports/dashboard`)**: Implemented. Dashboard now displays live Today's Sales, Today's Cash & UPI Collections, Outstanding Receivables, Outstanding Payables, and Low-Stock count.
- **GST Summary Report (`GET /api/v1/reports/gst-summary`)**: Implemented (GSTR-1, GSTR-3B, HSN breakdown).
- **Party Ledger Statement (`GET /api/v1/reports/party-statement/{id}`)**: Implemented with opening balance, chronological running balance, and closing balance.
- **Stock Valuation Summary (`GET /api/v1/reports/stock-summary`)**: Implemented using the existing historical inbound cost policy.
- **Draft Invoice Editing (`PUT /api/v1/invoices/{id}`)**: Implemented strictly for `draft` invoices; `finalized` and `cancelled` invoices remain immutable.
- **Backup Management (`GET /api/v1/backups`, `POST /api/v1/backups`)**: Implemented and wired into Company & GST Settings.

## Remaining Limitations (Deferred to Future Phases)
1. **Invoice Search & Date-Range Filtering (`q`, `from_date`, `to_date` on `GET /api/v1/invoices`)**:
   - `GET /api/v1/invoices` filters by `invoice_type`, `status`, `party_id`, `page`, and `page_size`.
2. **Server-Side Logout / Token Revocation (`POST /api/v1/auth/logout`)**:
   - Tokens are stateless HMAC-SHA256 bearer tokens; logout clears the locally stored token.
3. **User Management & Backup Restore REST Endpoints**:
   - `POST /api/v1/backups` creates verified backups and `GET /api/v1/backups` lists history, while restore (`RestoreFromBackup`) and user creation remain server-side/CLI operations.
4. **Unified Global Search Endpoint (`GET /api/v1/search`)**:
   - `Ctrl+K` queries `GET /api/v1/parties?q=...` and `GET /api/v1/items?q=...` independently.
