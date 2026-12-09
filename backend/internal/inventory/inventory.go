package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/models"
	"math"
)

// ConvertToBaseUnits converts a unit quantity into integer base units using
// a strictly positive conversion factor, guarding against integer overflow.
func ConvertToBaseUnits(unitQty int64, conversionFactor int64) (models.BaseQty, error) {
	if unitQty <= 0 {
		return 0, errors.New("unit quantity must be positive")
	}
	if conversionFactor <= 0 {
		return 0, errors.New("conversion factor must be positive")
	}
	if unitQty > math.MaxInt64/conversionFactor {
		return 0, errors.New("quantity conversion overflows int64")
	}
	return unitQty * conversionFactor, nil
}

// ConvertFromBaseUnits decomposes base units into whole secondary units and
// remaining base units (e.g., 19 Pieces with factor 12 -> 1 Box + 7 Pieces).
func ConvertFromBaseUnits(baseQty models.BaseQty, conversionFactor int64) (wholeUnits int64, remainderBase models.BaseQty, err error) {
	if baseQty < 0 {
		return 0, 0, errors.New("base quantity cannot be negative")
	}
	if conversionFactor <= 0 {
		return 0, 0, errors.New("conversion factor must be positive")
	}
	return baseQty / conversionFactor, baseQty % conversionFactor, nil
}

// MovementInput describes a stock ledger entry to be appended.
type MovementInput struct {
	CompanyID        int64
	ItemID           int64
	MovementType     models.MovementType
	UnitQty          int64
	ConversionFactor int64
	UnitCostPaise    models.Paise
	ReferenceType    string
	ReferenceID      int64
	Notes            string
	CreatedByUserID  *int64
	AllowNegative    bool
}

// Service manages multi-unit stock movements and stock balance queries.
type Service struct {
	db *sql.DB
}

// NewService constructs an inventory Service backed by SQLite.
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// GetStockBalance computes the current base-unit stock balance from the
// immutable stock_movements ledger.
func (s *Service) GetStockBalance(ctx context.Context, companyID, itemID int64) (models.BaseQty, error) {
	var bal models.BaseQty
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(quantity_delta), 0) FROM stock_movements WHERE company_id = ? AND item_id = ?`,
		companyID, itemID,
	).Scan(&bal)
	if err != nil {
		return 0, fmt.Errorf("query stock balance: %w", err)
	}
	return bal, nil
}

// RecordMovementTx validates and appends a stock movement inside an existing transaction.
func (s *Service) RecordMovementTx(ctx context.Context, tx *sql.Tx, in MovementInput) (int64, error) {
	if in.CompanyID <= 0 || in.ItemID <= 0 {
		return 0, errors.New("company_id and item_id must be positive")
	}
	if in.UnitCostPaise < 0 {
		return 0, errors.New("unit_cost_paise cannot be negative")
	}

	baseQty, err := ConvertToBaseUnits(in.UnitQty, in.ConversionFactor)
	if err != nil {
		return 0, err
	}

	var delta models.BaseQty
	switch in.MovementType {
	case models.MovementOpening, models.MovementPurchase, models.MovementSaleReturn:
		delta = baseQty
	case models.MovementSale, models.MovementPurchReturn:
		delta = -baseQty
	case models.MovementAdjustment:
		// Explicit adjustment defaults to positive; callers needing negative adjustment
		// can use MovementPurchReturn/Sale or pass negative via dedicated adjustment method.
		delta = baseQty
	default:
		return 0, fmt.Errorf("unsupported movement type %q", in.MovementType)
	}

	if !in.AllowNegative && delta < 0 {
		var current models.BaseQty
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(quantity_delta), 0) FROM stock_movements WHERE company_id = ? AND item_id = ?`,
			in.CompanyID, in.ItemID,
		).Scan(&current); err != nil {
			return 0, fmt.Errorf("check current stock: %w", err)
		}
		if current+delta < 0 {
			return 0, fmt.Errorf("insufficient stock for item %d: have %d base units, need %d", in.ItemID, current, -delta)
		}
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO stock_movements (
			company_id, item_id, movement_type, quantity_delta,
			unit_cost_paise, reference_type, reference_id, notes, created_by_user_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.CompanyID, in.ItemID, string(in.MovementType), delta,
		in.UnitCostPaise, in.ReferenceType, in.ReferenceID, in.Notes, in.CreatedByUserID,
	)
	if err != nil {
		return 0, fmt.Errorf("insert stock movement: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("last insert id: %w", err)
	}
	return id, nil
}

// RecordAdjustmentTx appends a positive ('in') or negative ('out') manual stock
// adjustment inside tx, enforcing negative-stock policy unless allowNegative is true.
func (s *Service) RecordAdjustmentTx(ctx context.Context, tx *sql.Tx, companyID, itemID int64, direction string, unitQty, conversionFactor int64, unitCostPaise models.Paise, reason string, userID *int64, allowNegative bool) (int64, error) {
	if companyID <= 0 || itemID <= 0 {
		return 0, errors.New("company_id and item_id must be positive")
	}
	if unitCostPaise < 0 {
		return 0, errors.New("unit_cost_paise cannot be negative")
	}
	baseQty, err := ConvertToBaseUnits(unitQty, conversionFactor)
	if err != nil {
		return 0, err
	}

	var delta models.BaseQty
	switch direction {
	case "in", "IN", "increase":
		delta = baseQty
	case "out", "OUT", "decrease":
		delta = -baseQty
	default:
		return 0, fmt.Errorf("invalid adjustment_type %q: must be IN or OUT", direction)
	}

	if !allowNegative && delta < 0 {
		var current models.BaseQty
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(quantity_delta), 0) FROM stock_movements WHERE company_id = ? AND item_id = ?`,
			companyID, itemID,
		).Scan(&current); err != nil {
			return 0, fmt.Errorf("check current stock: %w", err)
		}
		if current+delta < 0 {
			return 0, fmt.Errorf("insufficient stock for item %d: have %d base units, need %d", itemID, current, -delta)
		}
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO stock_movements (
			company_id, item_id, movement_type, quantity_delta,
			unit_cost_paise, reference_type, reference_id, notes, created_by_user_id
		) VALUES (?, ?, ?, ?, ?, 'manual_adjustment', 0, ?, ?)`,
		companyID, itemID, string(models.MovementAdjustment), delta,
		unitCostPaise, reason, userID,
	)
	if err != nil {
		return 0, fmt.Errorf("insert stock adjustment: %w", err)
	}
	return res.LastInsertId()
}
