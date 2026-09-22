package services

import (
	"context"
	"errors"
	"fmt"
	"math"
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
			       category, COALESCE(image_url,''), featured, created_at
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

	_, err = tx.Exec(ctx, `
		INSERT INTO orders (id, session_id, customer_name, customer_email, customer_phone, delivery_address, total_amount, status, payment_status, placed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'PENDING','UNPAID',$8)
	`, orderID, sessionID, in.Name, in.Email, in.Phone, in.Address, serverTotal, now)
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

func (s *OrderService) GetByID(ctx context.Context, id string) (*models.Order, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, COALESCE(session_id,''), customer_name, customer_email, customer_phone,
		       delivery_address, total_amount, status, payment_status, placed_at
		FROM orders WHERE id = $1
	`, id)
	var o models.Order
	var status, pay string
	err := row.Scan(
		&o.ID, &o.SessionID, &o.CustomerName, &o.CustomerEmail, &o.CustomerPhone,
		&o.DeliveryAddress, &o.TotalAmount, &status, &pay, &o.PlacedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	o.Status = models.OrderStatus(status)
	o.PaymentStatus = models.PaymentStatus(pay)

	rows, err := s.pool.Query(ctx, `
		SELECT oi.id, oi.order_id, oi.product_id, oi.quantity, oi.price_per_item, oi.total_price,
		       p.name, COALESCE(p.image_url,'')
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = $1
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item models.OrderItem
		var name, img string
		if err := rows.Scan(&item.ID, &item.OrderID, &item.ProductID, &item.Quantity, &item.PricePerItem, &item.TotalPrice, &name, &img); err != nil {
			return nil, err
		}
		item.Product = &models.Product{ID: item.ProductID, Name: name, ImageURL: img}
		o.Items = append(o.Items, item)
	}
	return &o, rows.Err()
}
