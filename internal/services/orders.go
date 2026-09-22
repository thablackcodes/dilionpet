package services

import (
	"context"
	"crypto/rand"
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
)

var (
	ErrEmptyCart     = errors.New("cart is empty")
	ErrOutOfStock    = errors.New("not enough stock")
	ErrProductMissing = errors.New("product not found")
	ErrPriceMismatch = errors.New("price mismatch")
)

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
	ProductID string `json:"id"`
	Quantity  int    `json:"qty"`
}

func (s *OrderService) Checkout(ctx context.Context, sessionID string, in CheckoutInput) (*models.Order, error) {
	if len(in.Items) == 0 {
		return nil, ErrEmptyCart
	}

	type line struct {
		product models.Product
		qty     int
		total   float64
	}
	lines := make([]line, 0, len(in.Items))
	var serverTotal float64

	for _, item := range in.Items {
		if item.ProductID == "" || item.Quantity < 1 {
			return nil, ErrProductMissing
		}
		row := s.pool.QueryRow(ctx, `
			SELECT id, name, COALESCE(description,''), product_status, price, quantity,
			       category, COALESCE(image_url,''), featured, created_at,
			       0::float8, 0::int
			FROM products WHERE id = $1
		`, item.ProductID)
		p, err := scanProduct(row)
		if err == pgx.ErrNoRows {
			return nil, ErrProductMissing
		}
		if err != nil {
			return nil, err
		}
		if p.ProductStatus != models.StatusAvailable || p.Quantity < item.Quantity {
			return nil, ErrOutOfStock
		}
		lineTotal := float64(item.Quantity) * p.Price
		serverTotal += lineTotal
		lines = append(lines, line{product: *p, qty: item.Quantity, total: lineTotal})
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
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'PENDING','UNPAID',$9)
	`, orderID, ref, sessionID, in.Name, in.Email, in.Phone, in.Address, serverTotal, now)
	if err != nil {
		return nil, fmt.Errorf("create order: %w", err)
	}

	orderItems := make([]models.OrderItem, 0, len(lines))
	for _, ln := range lines {
		_, err = tx.Exec(ctx, `
			INSERT INTO order_items (order_id, product_id, quantity, price_per_item, total_price)
			VALUES ($1,$2,$3,$4,$5)
		`, orderID, ln.product.ID, ln.qty, ln.product.Price, ln.total)
		if err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE products SET quantity = quantity - $2
			WHERE id = $1 AND quantity >= $2 AND product_status = 'AVAILABLE'
		`, ln.product.ID, ln.qty)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, ErrOutOfStock
		}
		p := ln.product
		orderItems = append(orderItems, models.OrderItem{
			OrderID:      orderID,
			ProductID:    ln.product.ID,
			Quantity:     ln.qty,
			PricePerItem: ln.product.Price,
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
		Status:          models.OrderPending,
		PaymentStatus:   models.PaymentUnpaid,
		PlacedAt:        now,
		Items:           orderItems,
	}, nil
}

const orderSelect = `
	SELECT id, reference, COALESCE(session_id,''), customer_name, customer_email, customer_phone,
	       delivery_address, total_amount, status, payment_status, placed_at
	FROM orders
`

func scanOrderHeader(row interface{ Scan(dest ...any) error }) (*models.Order, error) {
	var o models.Order
	var status, pay string
	err := row.Scan(
		&o.ID, &o.Reference, &o.SessionID, &o.CustomerName, &o.CustomerEmail, &o.CustomerPhone,
		&o.DeliveryAddress, &o.TotalAmount, &status, &pay, &o.PlacedAt,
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
		SELECT oi.id, oi.order_id, oi.product_id, oi.quantity, oi.price_per_item, oi.total_price,
		       p.name, COALESCE(p.image_url,'')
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
		if err := rows.Scan(&item.ID, &item.OrderID, &item.ProductID, &item.Quantity, &item.PricePerItem, &item.TotalPrice, &name, &img); err != nil {
			return nil, err
		}
		item.Product = &models.Product{ID: item.ProductID, Name: name, ImageURL: img}
		items = append(items, item)
	}
	return items, rows.Err()
}
