package services

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pipthablack/dilionpet/internal/models"
	"github.com/pipthablack/dilionpet/internal/pagination"
)

var (
	ErrEmptyCart       = errors.New("cart is empty")
	ErrTooManyItems    = errors.New("too many cart lines")
	ErrOutOfStock      = errors.New("not enough stock")
	ErrProductMissing  = errors.New("product not found")
	ErrPriceMismatch   = errors.New("price mismatch")
	ErrInvalidVariant  = errors.New("cart contains an invalid product option")
	ErrOrderNotFound   = errors.New("order not found")
	ErrOrderNotPending = errors.New("only pending orders can be deleted")
)

// maxCheckoutLines bounds the work a single checkout request can trigger. The
// browser cart is unbounded, so this also protects the database from a huge
// hand-crafted cart_items payload.
const maxCheckoutLines = 100

type OrderService struct {
	pool *pgxpool.Pool
}

func NewOrderService(pool *pgxpool.Pool) *OrderService {
	return &OrderService{pool: pool}
}

type CheckoutInput struct {
	Name        string
	Email       string
	Phone       string
	Address     string
	ClientTotal float64
	Items       []CheckoutItem
}

type CheckoutItem struct {
	ProductID   string             `json:"id"`
	Size        string             `json:"size"`
	Flavor      string             `json:"flavor"`
	Color       string             `json:"color"`
	Quantity    int                `json:"qty"`
	Cans        int                `json:"cans"`        // 0 = single unit; >0 = cans per pack
	Weight      float64            `json:"weight"`      // 0 = single unit; >0 = kg per option
	WeightLabel string             `json:"weightLabel"` // bag name when the customer picked a bag pack
	VolumeML    int                `json:"volumeML"`
	Extras      []models.ExtraPick `json:"extras"`
}

func (s *OrderService) Checkout(ctx context.Context, sessionID string, in CheckoutInput) (*models.Order, error) {
	if len(in.Items) == 0 {
		return nil, ErrEmptyCart
	}
	if len(in.Items) > maxCheckoutLines {
		return nil, ErrTooManyItems
	}
	if math.IsNaN(in.ClientTotal) || math.IsInf(in.ClientTotal, 0) || in.ClientTotal < 0 {
		return nil, ErrPriceMismatch
	}

	type line struct {
		product     models.Product
		qty         int
		stockUnits  float64 // stock consumed per ordered unit (1, pack size or kg)
		packCans    int     // 0 for a single unit, N for an N-can pack
		cageSize    string
		volumeML    int
		flavor      string
		color       string
		weightKg    float64 // 0 for a single unit, N for an N-kg bag size
		weightLabel string  // pack name shown at checkout ("1 bag"), may be empty
		extras      []models.ExtraPick
		unitPrice   float64
		total       float64
	}
	lines := make([]line, 0, len(in.Items))
	var serverTotal float64

	for _, item := range in.Items {
		var weightLabel string
		if item.ProductID == "" || item.Quantity < 1 {
			return nil, ErrProductMissing
		}
		if item.Cans < 0 || item.Weight < 0 || (item.Cans > 0 && item.Weight > 0) {
			return nil, ErrInvalidVariant
		}
		row := s.pool.QueryRow(ctx, productSelect+` WHERE p.id = $1`, item.ProductID)
		p, err := scanProduct(row)
		if err == pgx.ErrNoRows {
			return nil, ErrProductMissing
		}
		if err != nil {
			return nil, err
		}
		if p.HasWeights && item.Weight <= 0 && strings.TrimSpace(item.WeightLabel) == "" {
			return nil, ErrInvalidVariant
		}

		if (item.Size != "" && (item.Cans > 0 || item.Weight > 0)) || (len(p.Sizes) > 0 && item.Size == "") {
			return nil, ErrInvalidVariant
		}
		if (item.VolumeML != 0 && (item.Cans > 0 || item.Weight > 0)) || (len(p.Volumes) > 0 && item.VolumeML <= 0) {
			return nil, ErrInvalidVariant
		}
		flavor := strings.TrimSpace(item.Flavor)
		if len(p.Flavors) == 0 {
			flavor = ""
		} else {
			found := false
			for _, name := range p.Flavors {
				if strings.EqualFold(name, flavor) {
					flavor = name
					found = true
					break
				}
			}
			if !found {
				return nil, ErrInvalidVariant
			}
		}
		color := strings.TrimSpace(item.Color)
		if len(p.Colors) == 0 {
			color = ""
		} else {
			found := false
			for _, name := range p.Colors {
				if strings.EqualFold(name, color) {
					color = name
					found = true
					break
				}
			}
			if !found {
				return nil, ErrInvalidVariant
			}
		}
		pickedExtra := map[string]string{}
		for _, extra := range item.Extras {
			name := strings.ToLower(strings.TrimSpace(extra.Name))
			value := strings.TrimSpace(extra.Value)
			if name != "" && value != "" {
				pickedExtra[name] = value
			}
		}
		var extras []models.ExtraPick
		for _, extra := range p.ExtraChoices {
			if len(extra.Values) == 0 {
				continue
			}
			want := pickedExtra[strings.ToLower(extra.Name)]
			if want == "" && len(extra.Values) == 1 {
				want = extra.Values[0]
			}
			found := ""
			for _, value := range extra.Values {
				if strings.EqualFold(value, want) {
					found = value
					break
				}
			}
			if found == "" {
				return nil, ErrInvalidVariant
			}
			extras = append(extras, models.ExtraPick{Name: extra.Name, Value: found})
		}
		unitPrice := p.SalePrice()
		if item.Size != "" {
			found := false
			for _, size := range p.Sizes {
				if size.Label == item.Size {
					found = true
					unitPrice = p.Discounted(size.Price)
					if size.Quantity < item.Quantity {
						return nil, ErrOutOfStock
					}
					break
				}
			}
			if !found {
				return nil, ErrInvalidVariant
			}
		}
		if item.VolumeML > 0 {
			found := false
			for _, vol := range p.Volumes {
				if vol.ML == item.VolumeML {
					found = true
					unitPrice = p.Discounted(vol.Price)
					if vol.Quantity < item.Quantity {
						return nil, ErrOutOfStock
					}
					break
				}
			}
			if !found {
				return nil, ErrInvalidVariant
			}
		}
		stockUnits := 1.0
		weightKg := 0.0
		if item.Cans > 0 {
			err := s.pool.QueryRow(ctx,
				`SELECT price FROM product_packs WHERE product_id = $1 AND cans = $2`,
				item.ProductID, item.Cans).Scan(&unitPrice)
			if err == pgx.ErrNoRows {
				return nil, ErrInvalidVariant
			}
			if err != nil {
				return nil, err
			}
			unitPrice = p.Discounted(unitPrice)
			stockUnits = float64(item.Cans)
		} else if item.Weight > 0 || strings.TrimSpace(item.WeightLabel) != "" {
			var kg float64
			var label string
			wantLabel := strings.TrimSpace(item.WeightLabel)
			if wantLabel != "" {
				err = s.pool.QueryRow(ctx,
					`SELECT price, kg, label FROM product_weights WHERE product_id = $1 AND lower(label) = lower($2)`,
					item.ProductID, wantLabel).Scan(&unitPrice, &kg, &label)
			} else {
				err = s.pool.QueryRow(ctx,
					`SELECT price, kg, label FROM product_weights WHERE product_id = $1 AND kg = $2 AND label = ''`,
					item.ProductID, item.Weight).Scan(&unitPrice, &kg, &label)
			}
			if err == pgx.ErrNoRows {
				return nil, ErrInvalidVariant
			}
			if err != nil {
				return nil, err
			}
			unitPrice = p.Discounted(unitPrice)
			weightLabel = strings.TrimSpace(label)
			// weightKg is the portion or bag size shown on the order line.
			// Stock is stored in kg: a 3 kg portion removes 3 kg, and a
			// named "Half bag" removes half the product's bag size.
			weightKg = kg
			stockUnits = models.StockKgForWeight(weightLabel, kg, p.BagSizeKg)
		}

		if p.ProductStatus != models.StatusAvailable {
			return nil, ErrOutOfStock
		}
		if weightKg > 0 {
			stockUsed := weightStockNeeded(item.Quantity, stockUnits)
			if p.WeightStockKg+0.000001 < stockUsed {
				return nil, ErrOutOfStock
			}
		} else {
			stockUsed := item.Quantity * int(stockUnits)
			if p.Quantity < stockUsed {
				return nil, ErrOutOfStock
			}
		}
		lineTotal := float64(item.Quantity) * unitPrice
		serverTotal += lineTotal
		lines = append(lines, line{product: *p, qty: item.Quantity, stockUnits: stockUnits, packCans: item.Cans, weightKg: weightKg, weightLabel: weightLabel, extras: extras, cageSize: item.Size, volumeML: item.VolumeML, flavor: flavor, color: color, unitPrice: unitPrice, total: lineTotal})
	}

	if math.Abs(serverTotal-in.ClientTotal) > 1 {
		return nil, ErrPriceMismatch
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	orderID := uuid.NewString()
	now := time.Now()
	ref, err := s.uniqueReference(ctx)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO orders (id, reference, session_id, customer_name, customer_email, customer_phone, delivery_address, total_amount, status, payment_status, placed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'AWAITING_PAYMENT','UNPAID',$9)
	`, orderID, ref, sessionID, in.Name, in.Email, in.Phone, in.Address, serverTotal, now)
	if err != nil {
		return nil, fmt.Errorf("create order: %w", err)
	}

	orderItems := make([]models.OrderItem, 0, len(lines))
	for _, ln := range lines {
		extrasJSON, marshalErr := json.Marshal(ln.extras)
		if marshalErr != nil {
			return nil, marshalErr
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO order_items (order_id, product_id, quantity, pack_cans, weight_kg, weight_label, price_per_item, total_price, cage_size, volume_ml, flavor, color, extras)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		`, orderID, ln.product.ID, ln.qty, ln.packCans, ln.weightKg, ln.weightLabel, ln.unitPrice, ln.total, ln.cageSize, ln.volumeML, ln.flavor, ln.color, extrasJSON)
		if err != nil {
			return nil, err
		}
		var affected int64
		if ln.cageSize != "" {
			tag, updateErr := tx.Exec(ctx, `
				UPDATE products p SET quantity = quantity - $2,
				    sizes = jsonb_set(p.sizes,
				        ARRAY[(SELECT (ordinality - 1)::text
				               FROM jsonb_array_elements(p.sizes) WITH ORDINALITY AS entry(value, ordinality)
				               WHERE value->>'label' = $3), 'quantity'],
				        to_jsonb((SELECT (value->>'quantity')::int - $2
				                  FROM jsonb_array_elements(p.sizes) AS entry(value)
				                  WHERE value->>'label' = $3)))
				WHERE p.id = $1 AND p.product_status = 'AVAILABLE'
				  AND EXISTS (SELECT 1 FROM jsonb_array_elements(p.sizes) AS entry(value)
				              WHERE value->>'label' = $3 AND (value->>'quantity')::int >= $2)
			 `, ln.product.ID, ln.qty, ln.cageSize)
			err = updateErr
			affected = tag.RowsAffected()
		} else if ln.volumeML > 0 {
			tag, updateErr := tx.Exec(ctx, `
				UPDATE products p SET quantity = quantity - $2,
				    volumes = jsonb_set(p.volumes,
				        ARRAY[(SELECT (ordinality - 1)::text
				               FROM jsonb_array_elements(p.volumes) WITH ORDINALITY AS entry(value, ordinality)
				               WHERE (value->>'ml')::int = $3), 'quantity'],
				        to_jsonb((SELECT (value->>'quantity')::int - $2
				                  FROM jsonb_array_elements(p.volumes) AS entry(value)
				                  WHERE (value->>'ml')::int = $3)))
				WHERE p.id = $1 AND p.product_status = 'AVAILABLE'
				  AND EXISTS (SELECT 1 FROM jsonb_array_elements(p.volumes) AS entry(value)
				              WHERE (value->>'ml')::int = $3 AND (value->>'quantity')::int >= $2)
			`, ln.product.ID, ln.qty, ln.volumeML)
			err = updateErr
			affected = tag.RowsAffected()
		} else if ln.weightKg > 0 {
			stockUsed := weightStockNeeded(ln.qty, ln.stockUnits)
			tag, updateErr := tx.Exec(ctx, `
				UPDATE products SET weight_stock_kg = weight_stock_kg - $2,
				    quantity = CEIL(GREATEST(0, weight_stock_kg - $2))::int
				WHERE id = $1 AND weight_stock_kg >= $2 AND product_status = 'AVAILABLE'
			`, ln.product.ID, stockUsed)
			err = updateErr
			affected = tag.RowsAffected()
		} else {
			stockUsed := ln.qty * int(ln.stockUnits)
			tag, updateErr := tx.Exec(ctx, `
				UPDATE products SET quantity = quantity - $2
				WHERE id = $1 AND quantity >= $2 AND product_status = 'AVAILABLE'
			`, ln.product.ID, stockUsed)
			err = updateErr
			affected = tag.RowsAffected()
		}
		if err != nil {
			return nil, err
		}
		if affected == 0 {
			return nil, ErrOutOfStock
		}
		p := ln.product
		orderItems = append(orderItems, models.OrderItem{
			OrderID:      orderID,
			ProductID:    ln.product.ID,
			Quantity:     ln.qty,
			PackCans:     ln.packCans,
			CageSize:     ln.cageSize,
			VolumeML:     ln.volumeML,
			Flavor:       ln.flavor,
			Color:        ln.color,
			WeightKg:     ln.weightKg,
			WeightLabel:  ln.weightLabel,
			Extras:       ln.extras,
			PricePerItem: ln.unitPrice,
			TotalPrice:   ln.total,
			Product:      &p,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &models.Order{
		ID:              orderID,
		Reference:       ref,
		SessionID:       sessionID,
		CustomerName:    in.Name,
		CustomerEmail:   in.Email,
		CustomerPhone:   in.Phone,
		DeliveryAddress: in.Address,
		TotalAmount:     serverTotal,
		Status:          models.OrderAwaitingPayment,
		PaymentStatus:   models.PaymentUnpaid,
		PlacedAt:        now,
		Items:           orderItems,
	}, nil
}

func weightStockNeeded(quantity int, kgPerUnit float64) float64 {
	return math.Round(float64(quantity)*kgPerUnit*1000) / 1000
}

const orderSelect = `
	SELECT id, reference, COALESCE(session_id,''), customer_name, customer_email, customer_phone,
	       delivery_address, total_amount, status, payment_status, placed_at, (payment_reported_at IS NOT NULL)
	FROM orders
`

func scanOrderHeader(row interface{ Scan(dest ...any) error }) (*models.Order, error) {
	var o models.Order
	var status, pay string
	err := row.Scan(
		&o.ID, &o.Reference, &o.SessionID, &o.CustomerName, &o.CustomerEmail, &o.CustomerPhone,
		&o.DeliveryAddress, &o.TotalAmount, &status, &pay, &o.PlacedAt, &o.PaymentReported,
	)
	if err != nil {
		return nil, err
	}
	o.Status = models.OrderStatus(status)
	o.PaymentStatus = models.PaymentStatus(pay)
	return &o, nil
}

func (s *OrderService) uniqueReference(ctx context.Context) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O/1/I
	for attempt := 0; attempt < 12; attempt++ {
		var b strings.Builder
		b.WriteString("DP-")
		for i := 0; i < 6; i++ {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
			if err != nil {
				return "", err
			}
			b.WriteByte(alphabet[n.Int64()])
		}
		ref := b.String()
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE reference = $1)`, ref).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return ref, nil
		}
	}
	return "", fmt.Errorf("could not allocate order reference")
}

func (s *OrderService) GetByID(ctx context.Context, id string) (*models.Order, error) {
	return s.GetByKey(ctx, id)
}

// GetByKey loads an order by public reference (DP-XXXXXX) or internal id.
func (s *OrderService) GetByKey(ctx context.Context, key string) (*models.Order, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, nil
	}
	row := s.pool.QueryRow(ctx, orderSelect+`
		WHERE reference = UPPER($1) OR id = $1
	`, key)
	o, err := scanOrderHeader(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items, err := s.loadItems(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	o.Items = items
	return o, nil
}

func (s *OrderService) ListBySession(ctx context.Context, sessionID string) ([]models.Order, error) {
	if sessionID == "" {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, orderSelect+`
		WHERE session_id = $1
		ORDER BY placed_at DESC
		LIMIT 50
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return s.scanOrderList(ctx, rows)
}

// LookupByEmail returns orders for a checkout email (guest recovery without auth).
func (s *OrderService) LookupByEmail(ctx context.Context, email string) ([]models.Order, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, orderSelect+`
		WHERE LOWER(customer_email) = $1
		ORDER BY placed_at DESC
		LIMIT 50
	`, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return s.scanOrderList(ctx, rows)
}

func (s *OrderService) scanOrderList(ctx context.Context, rows pgx.Rows) ([]models.Order, error) {
	var out []models.Order
	for rows.Next() {
		o, err := scanOrderHeader(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		items, err := s.loadItems(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = items
	}
	return out, nil
}

func (s *OrderService) loadItems(ctx context.Context, orderID string) ([]models.OrderItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT oi.id, oi.order_id, oi.product_id, oi.quantity, oi.pack_cans, oi.weight_kg, oi.weight_label, oi.price_per_item, oi.total_price, oi.cage_size, oi.volume_ml, oi.flavor, oi.color, COALESCE(oi.extras, '[]'::jsonb),
		       p.name, p.per_kg, p.category, `+publicImageSQL+`
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = $1
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []models.OrderItem
	for rows.Next() {
		var item models.OrderItem
		var name, img string
		var perKg bool
		var category models.PetCategory
		var extras []byte
		if err := rows.Scan(&item.ID, &item.OrderID, &item.ProductID, &item.Quantity, &item.PackCans, &item.WeightKg, &item.WeightLabel, &item.PricePerItem, &item.TotalPrice, &item.CageSize, &item.VolumeML, &item.Flavor, &item.Color, &extras, &name, &perKg, &category, &img); err != nil {
			return nil, err
		}
		if len(extras) > 0 {
			_ = json.Unmarshal(extras, &item.Extras)
		}
		item.Product = &models.Product{ID: item.ProductID, Name: name, PerKg: perKg, Category: category, ImageURL: img}
		items = append(items, item)
	}
	return items, rows.Err()
}

type AdminOrderFilter struct {
	Status  string
	Payment string
	Search  string
	Page    int
	PerPage int
}

func (s *OrderService) AdminList(ctx context.Context, f AdminOrderFilter) ([]models.Order, int, error) {
	page := pagination.Normalize(f.Page, f.PerPage, 25, 0)
	f.Page, f.PerPage = page.Number, page.Limit
	where := []string{"status <> 'AWAITING_PAYMENT'"}
	args := []any{}
	i := 1
	if f.Status != "" {
		where = append(where, fmt.Sprintf("status = $%d", i))
		args = append(args, f.Status)
		i++
	}
	if f.Payment != "" {
		where = append(where, fmt.Sprintf("payment_status = $%d", i))
		args = append(args, f.Payment)
		i++
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf(`(
			reference ILIKE $%d OR customer_email ILIKE $%d OR customer_name ILIKE $%d OR customer_phone ILIKE $%d
		)`, i, i, i, i))
		args = append(args, "%"+f.Search+"%")
		i++
	}
	clause := strings.Join(where, " AND ")

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.PerPage, page.Offset())
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`%s
		WHERE %s
		ORDER BY placed_at DESC
		LIMIT $%d OFFSET $%d
	`, orderSelect, clause, i, i+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, err := s.scanOrderList(ctx, rows)
	return list, total, err
}

func (s *OrderService) UpdateStatus(ctx context.Context, key string, status models.OrderStatus) (*models.Order, error) {
	switch status {
	case models.OrderPending, models.OrderAccepted, models.OrderInTransit, models.OrderDelivered:
	default:
		return nil, fmt.Errorf("invalid order status")
	}
	o, err := s.GetByKey(ctx, key)
	if err != nil || o == nil {
		return o, err
	}
	if o.Status == models.OrderAwaitingPayment {
		return nil, fmt.Errorf("customer has not submitted this order yet")
	}
	_, err = s.pool.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1 AND status <> 'AWAITING_PAYMENT'`, o.ID, string(status))
	if err != nil {
		return nil, err
	}
	o.Status = status
	return o, nil
}

func (s *OrderService) UpdatePayment(ctx context.Context, key string, pay models.PaymentStatus) (*models.Order, error) {
	switch pay {
	case models.PaymentUnpaid, models.PaymentPaid, models.PaymentRefunded:
	default:
		return nil, fmt.Errorf("invalid payment status")
	}
	o, err := s.GetByKey(ctx, key)
	if err != nil || o == nil {
		return o, err
	}
	if o.Status == models.OrderAwaitingPayment {
		return nil, fmt.Errorf("customer has not submitted this order yet")
	}
	_, err = s.pool.Exec(ctx, `UPDATE orders SET payment_status = $2 WHERE id = $1 AND status <> 'AWAITING_PAYMENT'`, o.ID, string(pay))
	if err != nil {
		return nil, err
	}
	o.PaymentStatus = pay
	return o, nil
}

// DeletePending permanently removes a pending order and puts its stock back.
// Only PENDING orders are eligible: accepted, shipped, delivered or paid
// orders must not disappear by accident.
func (s *OrderService) DeletePending(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return ErrOrderNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id string
	var status models.OrderStatus
	err = tx.QueryRow(ctx, `
		SELECT id, status FROM orders
		WHERE reference = UPPER($1) OR id = $1
		FOR UPDATE
	`, key).Scan(&id, &status)
	if err == pgx.ErrNoRows {
		return ErrOrderNotFound
	}
	if err != nil {
		return err
	}
	if status != models.OrderPending {
		return ErrOrderNotPending
	}

	type line struct {
		productID   string
		qty         int
		packCans    int
		weightKg    float64
		weightLabel string
		cageSize    string
		volumeML    int
	}
	rows, err := tx.Query(ctx, `
		SELECT product_id, quantity, pack_cans, weight_kg, weight_label, cage_size, volume_ml
		FROM order_items WHERE order_id = $1
	`, id)
	if err != nil {
		return err
	}
	var lines []line
	for rows.Next() {
		var ln line
		if err := rows.Scan(&ln.productID, &ln.qty, &ln.packCans, &ln.weightKg, &ln.weightLabel, &ln.cageSize, &ln.volumeML); err != nil {
			rows.Close()
			return err
		}
		lines = append(lines, ln)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// Mirror the stock updates Checkout made, in reverse.
	for _, ln := range lines {
		switch {
		case ln.weightKg > 0:
			var bagSize float64
			if err := tx.QueryRow(ctx, `SELECT bag_size_kg FROM products WHERE id = $1`, ln.productID).Scan(&bagSize); err != nil {
				return err
			}
			stockUsed := weightStockNeeded(ln.qty, models.StockKgForWeight(ln.weightLabel, ln.weightKg, bagSize))
			_, err = tx.Exec(ctx, `
				UPDATE products SET weight_stock_kg = weight_stock_kg + $2,
				    quantity = CEIL(weight_stock_kg + $2)::int
				WHERE id = $1
			`, ln.productID, stockUsed)
		case ln.cageSize != "":
			_, err = tx.Exec(ctx, `
				UPDATE products p SET quantity = quantity + $2,
				    sizes = jsonb_set(p.sizes,
				        ARRAY[(SELECT (ordinality - 1)::text
				               FROM jsonb_array_elements(p.sizes) WITH ORDINALITY AS entry(value, ordinality)
				               WHERE value->>'label' = $3), 'quantity'],
				        to_jsonb((SELECT (value->>'quantity')::int + $2
				                  FROM jsonb_array_elements(p.sizes) AS entry(value)
				                  WHERE value->>'label' = $3)))
				WHERE p.id = $1
				  AND EXISTS (SELECT 1 FROM jsonb_array_elements(p.sizes) AS entry(value)
				              WHERE value->>'label' = $3)
			`, ln.productID, ln.qty, ln.cageSize)
		case ln.volumeML > 0:
			_, err = tx.Exec(ctx, `
				UPDATE products p SET quantity = quantity + $2,
				    volumes = jsonb_set(p.volumes,
				        ARRAY[(SELECT (ordinality - 1)::text
				               FROM jsonb_array_elements(p.volumes) WITH ORDINALITY AS entry(value, ordinality)
				               WHERE (value->>'ml')::int = $3), 'quantity'],
				        to_jsonb((SELECT (value->>'quantity')::int + $2
				                  FROM jsonb_array_elements(p.volumes) AS entry(value)
				                  WHERE (value->>'ml')::int = $3)))
				WHERE p.id = $1
				  AND EXISTS (SELECT 1 FROM jsonb_array_elements(p.volumes) AS entry(value)
				              WHERE (value->>'ml')::int = $3)
			`, ln.productID, ln.qty, ln.volumeML)
		case ln.packCans > 0:
			_, err = tx.Exec(ctx, `UPDATE products SET quantity = quantity + $2 WHERE id = $1`, ln.productID, ln.qty*ln.packCans)
		default:
			_, err = tx.Exec(ctx, `UPDATE products SET quantity = quantity + $2 WHERE id = $1`, ln.productID, ln.qty)
		}
		if err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM orders WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *OrderService) CountByStatus(ctx context.Context, status models.OrderStatus) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE status = $1`, string(status)).Scan(&n)
	return n, err
}

func (s *OrderService) CountByPayment(ctx context.Context, pay models.PaymentStatus) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM orders WHERE payment_status = $1 AND status <> 'AWAITING_PAYMENT'`, string(pay)).Scan(&n)
	return n, err
}

type DayCount struct {
	Day   time.Time
	Count int
}

func (s *OrderService) OrdersLastDays(ctx context.Context, days int) ([]DayCount, error) {
	if days < 1 {
		days = 14
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d::date, COUNT(o.id)::int
		FROM generate_series(
			(CURRENT_DATE - ($1::int - 1) * interval '1 day'),
			CURRENT_DATE,
			interval '1 day'
		) AS d
		LEFT JOIN orders o ON (o.placed_at AT TIME ZONE 'Africa/Lagos')::date = d::date AND o.status <> 'AWAITING_PAYMENT'
		GROUP BY d
		ORDER BY d
	`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DayCount
	for rows.Next() {
		var row DayCount
		if err := rows.Scan(&row.Day, &row.Count); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *OrderService) PaidSummary(ctx context.Context) (count int, revenue float64, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(total_amount), 0)
		FROM orders
		WHERE payment_status = 'PAID'
	`).Scan(&count, &revenue)
	return count, revenue, err
}

func (s *OrderService) Recent(ctx context.Context, limit int) ([]models.Order, error) {
	if limit < 1 {
		limit = 10
	}
	rows, err := s.pool.Query(ctx, orderSelect+`
 WHERE status <> 'AWAITING_PAYMENT'
		ORDER BY placed_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return s.scanOrderList(ctx, rows)
}

// ReportPayment submits a customer's transfer claim for admin review. The
// conditional update ensures repeat clicks do not submit or notify twice.
func (s *OrderService) ReportPayment(ctx context.Context, orderID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
 UPDATE orders SET status = 'PENDING', payment_reported_at = NOW(), placed_at = NOW()
 WHERE id = $1 AND status = 'AWAITING_PAYMENT' AND payment_status = 'UNPAID'
 AND payment_reported_at IS NULL
 `, orderID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
