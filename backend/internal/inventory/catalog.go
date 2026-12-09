package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goledgerly/internal/db"
	"goledgerly/internal/models"
	"strings"
	"time"
)

// ErrDuplicateItem indicates a conflicting SKU or barcode.
var ErrDuplicateItem = errors.New("duplicate item")

// CreateItemInput defines fields for creating a product and optional alternate unit + opening stock.
type CreateItemInput struct {
	CompanyID           int64              `json:"-"`
	SKU                 string             `json:"sku"`
	Barcode             string             `json:"barcode"`
	Name                string             `json:"name"`
	Category            string             `json:"category"`
	HSNCode             string             `json:"hsn_code"`
	BaseUnitName        string             `json:"base_unit_name"`
	AltUnitName         string             `json:"alt_unit_name"`
	ConversionFactor    int64              `json:"conversion_factor"`
	PurchasePricePaise  models.Paise       `json:"purchase_price_paise"`
	SalePricePaise      models.Paise       `json:"sale_price_paise"`
	MRPPaise            models.Paise       `json:"mrp_paise"`
	GSTRateBPS          models.BasisPoints `json:"gst_rate_bps"`
	ReorderLevelBaseQty models.BaseQty     `json:"reorder_level_base_qty"`
	OpeningStockBaseQty models.BaseQty     `json:"opening_stock_base_qty"`
	CreatedByUserID     *int64             `json:"-"`
}

// UpdateItemInput defines mutable catalog fields (stock balances are never edited here).
type UpdateItemInput struct {
	SKU                 string             `json:"sku"`
	Barcode             string             `json:"barcode"`
	Name                string             `json:"name"`
	Category            string             `json:"category"`
	HSNCode             string             `json:"hsn_code"`
	BaseUnitName        string             `json:"base_unit_name"`
	AltUnitName         string             `json:"alt_unit_name"`
	ConversionFactor    int64              `json:"conversion_factor"`
	PurchasePricePaise  models.Paise       `json:"purchase_price_paise"`
	SalePricePaise      models.Paise       `json:"sale_price_paise"`
	MRPPaise            models.Paise       `json:"mrp_paise"`
	GSTRateBPS          models.BasisPoints `json:"gst_rate_bps"`
	ReorderLevelBaseQty models.BaseQty     `json:"reorder_level_base_qty"`
	IsActive            *bool              `json:"is_active"`
}

// AdjustStockInput defines a manual stock adjustment request.
type AdjustStockInput struct {
	AdjustmentType string `json:"adjustment_type"` // "IN" or "OUT"
	UnitName       string `json:"unit_name"`
	Quantity       int64  `json:"quantity"`
	Reason         string `json:"reason"`
	Timestamp      string `json:"timestamp"`
	UserID         *int64 `json:"-"`
}

// ItemFilter filters and paginates item searches.
type ItemFilter struct {
	CompanyID int64
	Query     string
	Category  string
	LowStock  bool
	Page      int
	PageSize  int
}

// StockBreakdown presents stock in both base units and alternate units.
type StockBreakdown struct {
	BaseQty          models.BaseQty `json:"base_qty"`
	BaseUnitName     string         `json:"base_unit_name"`
	AltUnitName      string         `json:"alt_unit_name,omitempty"`
	ConversionFactor int64          `json:"conversion_factor,omitempty"`
	AltWholeUnits    int64          `json:"alt_whole_units,omitempty"`
	AltRemainderBase models.BaseQty `json:"alt_remainder_base,omitempty"`
}

// ItemDetail includes item metadata, alternate units, stock breakdown, and recent movements.
type ItemDetail struct {
	models.Item
	Units           []models.ItemUnit      `json:"units"`
	Stock           StockBreakdown         `json:"stock"`
	RecentMovements []models.StockMovement `json:"recent_movements,omitempty"`
}

// CreateItem creates a product, optional alternate unit, and opening stock movement atomically.
func (s *Service) CreateItem(ctx context.Context, in CreateItemInput) (ItemDetail, error) {
	sku := strings.TrimSpace(in.SKU)
	name := strings.TrimSpace(in.Name)
	baseUnit := strings.TrimSpace(in.BaseUnitName)
	if sku == "" || name == "" || baseUnit == "" {
		return ItemDetail{}, errors.New("sku, name, and base_unit_name are required")
	}
	if in.PurchasePricePaise < 0 || in.SalePricePaise < 0 || in.MRPPaise < 0 {
		return ItemDetail{}, errors.New("prices cannot be negative")
	}
	if in.GSTRateBPS < 0 || in.GSTRateBPS > 10000 {
		return ItemDetail{}, errors.New("gst_rate_bps must be between 0 and 10000")
	}
	if in.ReorderLevelBaseQty < 0 || in.OpeningStockBaseQty < 0 {
		return ItemDetail{}, errors.New("reorder_level_base_qty and opening_stock_base_qty cannot be negative")
	}
	altUnit := strings.TrimSpace(in.AltUnitName)
	if altUnit != "" && in.ConversionFactor <= 0 {
		return ItemDetail{}, errors.New("conversion_factor must be positive when alt_unit_name is provided")
	}

	barcode := strings.TrimSpace(in.Barcode)
	var itemID int64

	err := db.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := checkItemUniquenessTx(ctx, tx, in.CompanyID, 0, sku, barcode); err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO items (
				company_id, sku, barcode, name, category, hsn_code, base_unit_name,
				gst_rate_bps, purchase_price_paise, sale_price_paise, mrp_paise, reorder_level_base_qty
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.CompanyID, sku, barcode, name, strings.TrimSpace(in.Category),
			strings.TrimSpace(in.HSNCode), baseUnit, in.GSTRateBPS,
			in.PurchasePricePaise, in.SalePricePaise, in.MRPPaise, in.ReorderLevelBaseQty,
		)
		if err != nil {
			return fmt.Errorf("insert item: %w", err)
		}
		itemID, err = res.LastInsertId()
		if err != nil {
			return err
		}

		if altUnit != "" {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO item_units (item_id, unit_name, conversion_factor, is_default_sale)
				VALUES (?, ?, ?, 1)`,
				itemID, altUnit, in.ConversionFactor,
			); err != nil {
				return fmt.Errorf("insert item_unit: %w", err)
			}
		}

		if in.OpeningStockBaseQty > 0 {
			if _, err := s.RecordMovementTx(ctx, tx, MovementInput{
				CompanyID:        in.CompanyID,
				ItemID:           itemID,
				MovementType:     models.MovementOpening,
				UnitQty:          in.OpeningStockBaseQty,
				ConversionFactor: 1,
				UnitCostPaise:    in.PurchasePricePaise,
				ReferenceType:    "opening_stock",
				ReferenceID:      itemID,
				Notes:            "Opening stock",
				CreatedByUserID:  in.CreatedByUserID,
			}); err != nil {
				return fmt.Errorf("record opening stock: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return ItemDetail{}, err
	}

	return s.GetItem(ctx, in.CompanyID, itemID)
}

// UpdateItem updates catalog metadata and optional alternate unit without modifying stock history.
func (s *Service) UpdateItem(ctx context.Context, companyID, itemID int64, in UpdateItemInput) (ItemDetail, error) {
	sku := strings.TrimSpace(in.SKU)
	name := strings.TrimSpace(in.Name)
	baseUnit := strings.TrimSpace(in.BaseUnitName)
	if sku == "" || name == "" || baseUnit == "" {
		return ItemDetail{}, errors.New("sku, name, and base_unit_name are required")
	}
	if in.PurchasePricePaise < 0 || in.SalePricePaise < 0 || in.MRPPaise < 0 {
		return ItemDetail{}, errors.New("prices cannot be negative")
	}
	if in.GSTRateBPS < 0 || in.GSTRateBPS > 10000 {
		return ItemDetail{}, errors.New("gst_rate_bps must be between 0 and 10000")
	}
	if in.ReorderLevelBaseQty < 0 {
		return ItemDetail{}, errors.New("reorder_level_base_qty cannot be negative")
	}
	altUnit := strings.TrimSpace(in.AltUnitName)
	if altUnit != "" && in.ConversionFactor <= 0 {
		return ItemDetail{}, errors.New("conversion_factor must be positive when alt_unit_name is provided")
	}

	barcode := strings.TrimSpace(in.Barcode)
	isActive := 1
	if in.IsActive != nil && !*in.IsActive {
		isActive = 0
	}

	err := db.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := checkItemUniquenessTx(ctx, tx, companyID, itemID, sku, barcode); err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, `
			UPDATE items SET
				sku = ?, barcode = ?, name = ?, category = ?, hsn_code = ?,
				base_unit_name = ?, gst_rate_bps = ?, purchase_price_paise = ?,
				sale_price_paise = ?, mrp_paise = ?, reorder_level_base_qty = ?,
				is_active = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND company_id = ?`,
			sku, barcode, name, strings.TrimSpace(in.Category), strings.TrimSpace(in.HSNCode),
			baseUnit, in.GSTRateBPS, in.PurchasePricePaise, in.SalePricePaise,
			in.MRPPaise, in.ReorderLevelBaseQty, isActive, itemID, companyID,
		)
		if err != nil {
			return fmt.Errorf("update item: %w", err)
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return sql.ErrNoRows
		}

		if altUnit != "" {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO item_units (item_id, unit_name, conversion_factor, is_default_sale)
				VALUES (?, ?, ?, 1)
				ON CONFLICT (item_id, unit_name)
				DO UPDATE SET conversion_factor = excluded.conversion_factor`,
				itemID, altUnit, in.ConversionFactor,
			); err != nil {
				return fmt.Errorf("upsert item_unit: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return ItemDetail{}, err
	}

	return s.GetItem(ctx, companyID, itemID)
}

// AdjustStock records an audited manual stock movement in base or alternate units.
func (s *Service) AdjustStock(ctx context.Context, companyID, itemID int64, in AdjustStockInput) (ItemDetail, error) {
	if in.Quantity <= 0 {
		return ItemDetail{}, errors.New("quantity must be positive")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return ItemDetail{}, errors.New("adjustment reason is required")
	}
	if strings.TrimSpace(in.Timestamp) == "" {
		return ItemDetail{}, errors.New("timestamp is required")
	}
	if _, err := time.Parse(time.RFC3339, in.Timestamp); err != nil {
		return ItemDetail{}, errors.New("timestamp must be RFC3339 format")
	}

	err := db.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		var baseUnit string
		var purchasePrice models.Paise
		var allowNegInt int
		err := tx.QueryRowContext(ctx, `
			SELECT i.base_unit_name, i.purchase_price_paise, c.allow_negative_stock
			FROM items i
			JOIN companies c ON c.id = i.company_id
			WHERE i.id = ? AND i.company_id = ?`,
			itemID, companyID,
		).Scan(&baseUnit, &purchasePrice, &allowNegInt)
		if err != nil {
			return err
		}

		factor, err := resolveUnitFactorTx(ctx, tx, itemID, baseUnit, in.UnitName)
		if err != nil {
			return err
		}

		notes := fmt.Sprintf("[%s] %s", in.Timestamp, reason)
		movID, err := s.RecordAdjustmentTx(
			ctx, tx, companyID, itemID, in.AdjustmentType,
			in.Quantity, factor, purchasePrice, notes, in.UserID, allowNegInt == 1,
		)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO audit_logs (company_id, user_id, action, entity_type, entity_id, details)
			VALUES (?, ?, 'stock_adjustment', 'item', ?, ?)`,
			companyID, in.UserID, itemID, fmt.Sprintf("movement_id=%d type=%s qty=%d factor=%d reason=%s", movID, in.AdjustmentType, in.Quantity, factor, reason),
		)
		return err
	})
	if err != nil {
		return ItemDetail{}, err
	}

	return s.GetItem(ctx, companyID, itemID)
}

// GetItem returns item metadata, units, stock breakdown, and recent stock movements.
func (s *Service) GetItem(ctx context.Context, companyID, itemID int64) (ItemDetail, error) {
	item, err := s.scanItem(ctx, companyID, itemID)
	if err != nil {
		return ItemDetail{}, err
	}
	units, err := s.listItemUnits(ctx, itemID)
	if err != nil {
		return ItemDetail{}, err
	}
	bal, err := s.GetStockBalance(ctx, companyID, itemID)
	if err != nil {
		return ItemDetail{}, err
	}
	movements, err := s.listRecentMovements(ctx, companyID, itemID, 20)
	if err != nil {
		return ItemDetail{}, err
	}

	return ItemDetail{
		Item:            item,
		Units:           units,
		Stock:           buildStockBreakdown(item.BaseUnitName, bal, units),
		RecentMovements: movements,
	}, nil
}

// ListItems returns paginated items with stock breakdowns for billing autocomplete and catalog.
func (s *Service) ListItems(ctx context.Context, f ItemFilter) ([]ItemDetail, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}

	where := []string{"i.company_id = ?"}
	args := []any{f.CompanyID}

	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + q + "%"
		where = append(where, "(i.name LIKE ? OR i.sku LIKE ? OR i.barcode LIKE ? OR i.hsn_code LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if cat := strings.TrimSpace(f.Category); cat != "" {
		where = append(where, "lower(i.category) = lower(?)")
		args = append(args, cat)
	}
	if f.LowStock {
		where = append(where, "COALESCE((SELECT SUM(sm.quantity_delta) FROM stock_movements sm WHERE sm.company_id = i.company_id AND sm.item_id = i.id), 0) <= i.reorder_level_base_qty")
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM items i WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)

	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.company_id, i.sku, i.barcode, i.name, i.category, i.hsn_code,
		       i.base_unit_name, i.gst_rate_bps, i.purchase_price_paise, i.sale_price_paise,
		       i.mrp_paise, i.reorder_level_base_qty, i.is_active, i.created_at, i.updated_at,
		       COALESCE((SELECT SUM(sm.quantity_delta) FROM stock_movements sm WHERE sm.company_id = i.company_id AND sm.item_id = i.id), 0) AS bal
		FROM items i
		WHERE `+whereSQL+`
		ORDER BY i.name ASC, i.id ASC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]ItemDetail, 0)
	for rows.Next() {
		var it models.Item
		var activeInt int
		var createdStr, updatedStr string
		var bal models.BaseQty
		if err := rows.Scan(
			&it.ID, &it.CompanyID, &it.SKU, &it.Barcode, &it.Name, &it.Category, &it.HSNCode,
			&it.BaseUnitName, &it.GSTRateBPS, &it.PurchasePricePaise, &it.SalePricePaise,
			&it.MRPPaise, &it.ReorderLevelBaseQty, &activeInt, &createdStr, &updatedStr, &bal,
		); err != nil {
			return nil, 0, err
		}
		it.IsActive = activeInt == 1
		it.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		it.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
		units, _ := s.listItemUnits(ctx, it.ID)
		out = append(out, ItemDetail{
			Item:  it,
			Units: units,
			Stock: buildStockBreakdown(it.BaseUnitName, bal, units),
		})
	}
	return out, total, rows.Err()
}

func checkItemUniquenessTx(ctx context.Context, tx *sql.Tx, companyID, excludeID int64, sku, barcode string) error {
	var dup int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM items WHERE company_id = ? AND sku = ? AND id <> ?`,
		companyID, sku, excludeID,
	).Scan(&dup); err != nil {
		return err
	}
	if dup > 0 {
		return fmt.Errorf("%w: SKU %q already exists", ErrDuplicateItem, sku)
	}
	if barcode != "" {
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM items WHERE company_id = ? AND barcode = ? AND id <> ?`,
			companyID, barcode, excludeID,
		).Scan(&dup); err != nil {
			return err
		}
		if dup > 0 {
			return fmt.Errorf("%w: barcode %q already exists", ErrDuplicateItem, barcode)
		}
	}
	return nil
}

func resolveUnitFactorTx(ctx context.Context, tx *sql.Tx, itemID int64, baseUnit, requestedUnit string) (int64, error) {
	u := strings.TrimSpace(requestedUnit)
	if u == "" || strings.EqualFold(u, baseUnit) {
		return 1, nil
	}
	var factor int64
	err := tx.QueryRowContext(ctx,
		`SELECT conversion_factor FROM item_units WHERE item_id = ? AND lower(unit_name) = lower(?)`,
		itemID, u,
	).Scan(&factor)
	if err != nil {
		return 0, fmt.Errorf("unknown unit %q for item %d", u, itemID)
	}
	return factor, nil
}

func (s *Service) scanItem(ctx context.Context, companyID, itemID int64) (models.Item, error) {
	var it models.Item
	var activeInt int
	var createdStr, updatedStr string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, company_id, sku, barcode, name, category, hsn_code,
		       base_unit_name, gst_rate_bps, purchase_price_paise, sale_price_paise,
		       mrp_paise, reorder_level_base_qty, is_active, created_at, updated_at
		FROM items WHERE id = ? AND company_id = ?`, itemID, companyID,
	).Scan(
		&it.ID, &it.CompanyID, &it.SKU, &it.Barcode, &it.Name, &it.Category, &it.HSNCode,
		&it.BaseUnitName, &it.GSTRateBPS, &it.PurchasePricePaise, &it.SalePricePaise,
		&it.MRPPaise, &it.ReorderLevelBaseQty, &activeInt, &createdStr, &updatedStr,
	)
	if err != nil {
		return models.Item{}, err
	}
	it.IsActive = activeInt == 1
	it.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	it.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedStr)
	return it, nil
}

func (s *Service) listItemUnits(ctx context.Context, itemID int64) ([]models.ItemUnit, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, item_id, unit_name, conversion_factor, barcode, is_default_sale
		FROM item_units WHERE item_id = ? ORDER BY id ASC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.ItemUnit, 0)
	for rows.Next() {
		var u models.ItemUnit
		var defInt int
		if err := rows.Scan(&u.ID, &u.ItemID, &u.UnitName, &u.ConversionFactor, &u.Barcode, &defInt); err != nil {
			return nil, err
		}
		u.IsDefaultSale = defInt == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Service) listRecentMovements(ctx context.Context, companyID, itemID int64, limit int) ([]models.StockMovement, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, company_id, item_id, movement_type, quantity_delta, unit_cost_paise,
		       reference_type, reference_id, notes, created_by_user_id, created_at
		FROM stock_movements
		WHERE company_id = ? AND item_id = ?
		ORDER BY id DESC LIMIT ?`, companyID, itemID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.StockMovement, 0)
	for rows.Next() {
		var m models.StockMovement
		var mType, createdStr string
		if err := rows.Scan(
			&m.ID, &m.CompanyID, &m.ItemID, &mType, &m.QuantityDelta, &m.UnitCostPaise,
			&m.ReferenceType, &m.ReferenceID, &m.Notes, &m.CreatedByUserID, &createdStr,
		); err != nil {
			return nil, err
		}
		m.MovementType = models.MovementType(mType)
		m.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		out = append(out, m)
	}
	return out, rows.Err()
}

func buildStockBreakdown(baseUnit string, bal models.BaseQty, units []models.ItemUnit) StockBreakdown {
	sb := StockBreakdown{
		BaseQty:      bal,
		BaseUnitName: baseUnit,
	}
	if len(units) > 0 && bal >= 0 {
		u := units[0]
		if whole, rem, err := ConvertFromBaseUnits(bal, u.ConversionFactor); err == nil {
			sb.AltUnitName = u.UnitName
			sb.ConversionFactor = u.ConversionFactor
			sb.AltWholeUnits = whole
			sb.AltRemainderBase = rem
		}
	}
	return sb
}
