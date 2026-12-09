package inventory

import (
	"context"
	"database/sql"
	"goledgerly/internal/db"
	"goledgerly/internal/models"
	"path/filepath"
	"testing"
)

func TestConvertUnits(t *testing.T) {
	base, err := ConvertToBaseUnits(2, 12)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if base != 24 {
		t.Fatalf("expected 24 base units, got %d", base)
	}

	boxes, rem, err := ConvertFromBaseUnits(19, 12)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if boxes != 1 || rem != 7 {
		t.Fatalf("expected 1 Box + 7 Pieces, got %d + %d", boxes, rem)
	}

	if _, err := ConvertToBaseUnits(0, 12); err == nil {
		t.Fatal("expected error for zero unit quantity")
	}
	if _, err := ConvertToBaseUnits(2, 0); err == nil {
		t.Fatal("expected error for zero conversion factor")
	}
	if _, err := ConvertToBaseUnits(-1, 12); err == nil {
		t.Fatal("expected error for negative unit quantity")
	}
}

func TestMultiUnitStockLedgerWorkflow(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, db.Options{Path: filepath.Join(t.TempDir(), "inv.db")})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	_, err = conn.ExecContext(ctx, `
		INSERT INTO companies (id, name, state_code) VALUES (1, 'Apex Electricals', '27');
		INSERT INTO items (id, company_id, sku, name, base_unit_name, gst_rate_bps)
		VALUES (1, 1, 'SW-001', 'Modular Switch 6A', 'Piece', 1800);
		INSERT INTO item_units (item_id, unit_name, conversion_factor, is_default_sale)
		VALUES (1, 'Box', 12, 1);
	`)
	if err != nil {
		t.Fatalf("seed item: %v", err)
	}

	svc := NewService(conn)

	// Buy 2 Boxes (1 Box = 12 Pieces -> +24 Pieces).
	if err := db.WithTx(ctx, conn, func(tx *sql.Tx) error {
		_, err := svc.RecordMovementTx(ctx, tx, MovementInput{
			CompanyID:        1,
			ItemID:           1,
			MovementType:     models.MovementPurchase,
			UnitQty:          2,
			ConversionFactor: 12,
			UnitCostPaise:    4500,
			ReferenceType:    "purchase_invoice",
			ReferenceID:      101,
		})
		return err
	}); err != nil {
		t.Fatalf("purchase failed: %v", err)
	}

	// Sell 5 Pieces -> 24 - 5 = 19 Pieces.
	if err := db.WithTx(ctx, conn, func(tx *sql.Tx) error {
		_, err := svc.RecordMovementTx(ctx, tx, MovementInput{
			CompanyID:        1,
			ItemID:           1,
			MovementType:     models.MovementSale,
			UnitQty:          5,
			ConversionFactor: 1,
			UnitCostPaise:    6000,
			ReferenceType:    "sale_invoice",
			ReferenceID:      201,
		})
		return err
	}); err != nil {
		t.Fatalf("sale failed: %v", err)
	}

	bal, err := svc.GetStockBalance(ctx, 1, 1)
	if err != nil {
		t.Fatalf("get balance: %v", err)
	}
	if bal != 19 {
		t.Fatalf("expected 19 Pieces remaining, got %d", bal)
	}

	// Attempt to sell 20 Pieces -> must fail due to insufficient stock.
	err = db.WithTx(ctx, conn, func(tx *sql.Tx) error {
		_, err := svc.RecordMovementTx(ctx, tx, MovementInput{
			CompanyID:        1,
			ItemID:           1,
			MovementType:     models.MovementSale,
			UnitQty:          20,
			ConversionFactor: 1,
		})
		return err
	})
	if err == nil {
		t.Fatal("expected insufficient stock error when selling 20 out of 19")
	}
}
