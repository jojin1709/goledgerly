# GoLedgerly Verified Backend API Contract (Phase 2)

Inspected directly from `backend/internal/server/router.go`, `backend/internal/handlers/*.go`, `backend/internal/models/models.go`, `backend/internal/company/company.go`, `backend/internal/party/party.go`, `backend/internal/inventory/catalog.go`, `backend/internal/billing/invoice.go`, `backend/internal/billing/payment.go`, and `backend/internal/auth/auth.go`.

- **Base Path**: `/api/v1`
- **Monetary Values**: Integer `int64` in **paise** (`1 INR = 100 paise`).
- **GST Rates**: Integer `int64` in **basis points** (`1800 = 18.00%`).
- **Quantities**: Integer `int64` in base units or unit counts.
- **Authentication**:
  - `local` mode (`127.0.0.1:8080`): optional bearer token; if omitted, `company_id = 1`, `user_id = null`.
  - `lan` mode: `Authorization: Bearer <token>` required for all endpoints except `/api/v1/health`, `/api/v1/version`, and `/api/v1/auth/login`.
- **Error Envelope**:
  ```json
  {
    "error": {
      "code": "validation_error",
      "message": "human-readable message"
    }
  }
  ```

---

## 1. System & Authentication

### `GET /api/v1/health`
Response (`200 OK` / `503 Service Unavailable`):
```json
{
  "status": "healthy",
  "database": "ok",
  "mode": "local",
  "timestamp": "2026-12-08T18:00:00Z"
}
```

### `GET /api/v1/version`
Response (`200 OK`):
```json
{
  "app": "GoLedgerly",
  "version": "0.1.0-phase1",
  "go_version": "go1.23.6",
  "mode": "local"
}
```

### `POST /api/v1/auth/login`
Request:
```json
{
  "company_id": 1,
  "username": "admin",
  "password": "your-password"
}
```
Response (`200 OK`):
```json
{
  "token": "<base64url-payload>.<base64url-hmac-sha256>",
  "expires_at": 1796796000,
  "user": {
    "id": 1,
    "company_id": 1,
    "username": "admin",
    "full_name": "Administrator",
    "role": "admin",
    "is_active": true,
    "created_at": "2026-12-08T18:00:00Z",
    "updated_at": "2026-12-08T18:00:00Z"
  }
}
```
Error (`401 Unauthorized`): `{"error":{"code":"invalid_credentials","message":"invalid username or password"}}`

---

## 2. Company & GST Settings

### `GET /api/v1/company`
Response (`200 OK`):
```json
{
  "id": 1,
  "name": "My Electrical & Hardware Store",
  "trade_name": "",
  "gstin": "",
  "state_code": "27",
  "address": "",
  "phone": "",
  "email": "",
  "fy_start_month": 4,
  "invoice_prefix": "INV-",
  "default_invoice_terms": "",
  "bank_account_details": "",
  "upi_id": "",
  "allow_negative_stock": false,
  "purchase_accounting_policy": "inventory",
  "created_at": "2026-12-08T18:00:00Z",
  "updated_at": "2026-12-08T18:00:00Z"
}
```

### `PUT /api/v1/company` (RBAC: `admin`)
Request:
```json
{
  "name": "Shree Ganesh Electricals",
  "trade_name": "SGE",
  "gstin": "27AABCS1429B1Z5",
  "state_code": "27",
  "address": "Lohar Chawl, Mumbai",
  "phone": "9876543210",
  "email": "billing@sge.in",
  "fy_start_month": 4,
  "invoice_prefix": "SGE-",
  "default_invoice_terms": "Subject to Mumbai jurisdiction",
  "bank_account_details": "HDFC Bank A/C 123456",
  "upi_id": "sge@hdfcbank",
  "allow_negative_stock": false,
  "purchase_accounting_policy": "inventory"
}
```
`purchase_accounting_policy` enum: `"inventory"` | `"purchase"`.

---

## 3. Parties

### `POST /api/v1/parties` (RBAC: `admin`, `manager`, `cashier`)
Request:
```json
{
  "party_type": "CUSTOMER",
  "name": "Aarti Traders",
  "gstin": "27AAACA1234A1Z5",
  "state_code": "27",
  "phone": "+91 98200-11223",
  "email": "aarti@example.com",
  "billing_address": "Mumbai",
  "credit_limit_paise": 500000,
  "opening_balance_paise": 25000,
  "opening_balance_type": "DR",
  "opening_date": "2026-04-01"
}
```
- `party_type` input: `"CUSTOMER"` | `"SUPPLIER"` | `"BOTH"` (persisted/returned lowercase: `"customer"` | `"supplier"` | `"both"`).
- `opening_balance_type`: `"DR"` | `"CR"` (returned lowercase: `"dr"` | `"cr"` | `""`).

### `GET /api/v1/parties`
Query params: `q`, `party_type`, `page` (default `1`), `page_size` (default `20`, max `100`).
Response (`200 OK`):
```json
{
  "items": [
    {
      "id": 1,
      "company_id": 1,
      "party_type": "customer",
      "name": "Aarti Traders",
      "gstin": "27AAACA1234A1Z5",
      "state_code": "27",
      "address": "Mumbai",
      "phone": "9820011223",
      "email": "aarti@example.com",
      "credit_limit_paise": 500000,
      "opening_balance_paise": 25000,
      "opening_balance_type": "dr",
      "is_active": true,
      "outstanding_paise": 25000,
      "balance_type": "DR"
    }
  ],
  "total": 1,
  "page": 1,
  "page_size": 20
}
```

### `GET /api/v1/parties/{id}`
Returns `PartyWithBalance` plus `ledger_summary` (`total_debit_paise`, `total_credit_paise`, `net_balance_paise`, `balance_type`) and `recent_invoices`.

### `PUT /api/v1/parties/{id}` (RBAC: `admin`, `manager`, `cashier`)
Updates mutable profile fields (`party_type`, `name`, `gstin`, `state_code`, `phone`, `email`, `billing_address`, `credit_limit_paise`, `is_active`). Opening balance is immutable.

---

## 4. Items & Inventory

### `POST /api/v1/items` (RBAC: `admin`, `manager`, `cashier`)
Request:
```json
{
  "sku": "MCB-16A",
  "barcode": "8901234567890",
  "name": "MCB 16A Single Pole",
  "category": "Switchgear",
  "hsn_code": "8536",
  "base_unit_name": "PCS",
  "alt_unit_name": "BOX",
  "conversion_factor": 12,
  "purchase_price_paise": 10000,
  "sale_price_paise": 15000,
  "mrp_paise": 18000,
  "gst_rate_bps": 1800,
  "reorder_level_base_qty": 10,
  "opening_stock_base_qty": 24
}
```

### `GET /api/v1/items`
Query params: `q`, `category`, `low_stock=true`, `page`, `page_size`.
Returns `{ "items": [ItemDetail], "total": int, "page": int, "page_size": int }`.
Each `ItemDetail` contains item fields + `units` (`ItemUnit[]`) + `stock` (`base_qty`, `base_unit_name`, `alt_unit_name`, `conversion_factor`, `alt_whole_units`, `alt_remainder_base`).

### `GET /api/v1/items/{id}`
Returns `ItemDetail` including `recent_movements` (`StockMovement[]`).

### `PUT /api/v1/items/{id}` (RBAC: `admin`, `manager`, `cashier`)
Updates catalog metadata and optional alternate unit without modifying stock history.

### `POST /api/v1/items/{id}/adjust-stock` (RBAC: `admin`, `manager`)
Request:
```json
{
  "adjustment_type": "IN",
  "unit_name": "BOX",
  "quantity": 1,
  "reason": "Physical stock count correction",
  "timestamp": "2026-12-08T18:00:00Z"
}
```
`adjustment_type`: `"IN"` | `"OUT"`.

---

## 5. Invoices (Sales & Purchase)

### `POST /api/v1/invoices` (RBAC: `admin`, `manager`, `cashier`)
Creates a `draft` invoice with sequential number and persisted GST breakdown.
Request:
```json
{
  "party_id": 1,
  "invoice_type": "SALES",
  "invoice_date": "2026-04-04",
  "place_of_supply_state": "27",
  "supply_treatment": "taxable",
  "force_inter_state": false,
  "is_tax_inclusive": false,
  "invoice_discount_paise": 0,
  "rounding_policy": "none",
  "payment_mode": "CREDIT",
  "notes": "",
  "terms": "",
  "lines": [
    {
      "item_id": 1,
      "unit_name": "BOX",
      "unit_qty": 1,
      "unit_price_paise": 180000,
      "discount_paise": 0,
      "gst_rate_bps": 1800
    }
  ]
}
```
Enums:
- `invoice_type`: `"SALES"` | `"PURCHASE"` (returned lowercase `"sale"` | `"purchase"`)
- `payment_mode`: `"CREDIT"` | `"CASH"` | `"UPI"` | `"BANK_TRANSFER"` | `"CHEQUE"` (returned lowercase)
- `supply_treatment`: `"taxable"` | `"zero_rated"` | `"exempt"`
- `rounding_policy`: `"none"` | `"nearest_rupee"`
- `status` (returned): `"draft"` | `"finalized"` | `"cancelled"`
- `payment_status` (returned): `"unpaid"` | `"partially_paid"` | `"paid"`

### `GET /api/v1/invoices`
Query params: `invoice_type`, `status`, `party_id`, `page`, `page_size`.
Returns `{ "items": [InvoiceDetail], "total": int, "page": int, "page_size": int }`.

### `GET /api/v1/invoices/{id}`
Returns `InvoiceDetail` with full `items` (`InvoiceItem[]`).

### `POST /api/v1/invoices/{id}/finalize` (RBAC: `admin`, `manager`, `cashier`)
Empty body. Transitions `draft -> finalized`, posts stock movements and double-entry journal.

### `POST /api/v1/invoices/{id}/cancel` (RBAC: `admin`, `manager`)
Request: `{"reason": "Customer cancelled"}`. Idempotent for already-cancelled invoices.

---

## 6. Payments & Receipts

### `POST /api/v1/payments` (RBAC: `admin`, `manager`, `cashier`)
Request:
```json
{
  "party_id": 1,
  "direction": "RECEIPT",
  "payment_date": "2026-04-05",
  "mode": "UPI",
  "amount_paise": 100000,
  "reference_no": "UPI-111",
  "notes": "Part payment",
  "allocations": [
    { "invoice_id": 1, "allocated_paise": 100000 }
  ]
}
```
Enums:
- `direction`: `"RECEIPT"` | `"PAYOUT"` (returned lowercase `"receipt"` | `"payout"`)
- `mode`: `"CASH"` | `"UPI"` | `"BANK_TRANSFER"` | `"CHEQUE"` (returned lowercase)

### `GET /api/v1/payments`
Query params: `party_id`, `direction`, `page`, `page_size`.

### `GET /api/v1/payments/{id}`
Returns `PaymentDetail` including `allocated_paise`, `unallocated_paise`, and `allocations`.
