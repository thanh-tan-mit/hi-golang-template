// Package mysqlstore persists orders with GORM on the caller's transaction.
package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

// Repository is the GORM adapter for orders.
type Repository struct {
	read *gorm.DB
}

// Open binds GORM to an existing pool. The pool is not closed by the repository.
func Open(db *sql.DB) (*Repository, error) {
	gormDB, err := openOn(db)
	if err != nil {
		return nil, err
	}
	return &Repository{read: gormDB}, nil
}

// FindOrder loads one order. A missing row is domain.ErrNotFound.
func (r *Repository) FindOrder(ctx context.Context, id string) (domain.Order, error) {
	return take(r.read.WithContext(ctx), id, false)
}

// FindOrderForUpdate locks the row for the rest of tx.
func (r *Repository) FindOrderForUpdate(ctx context.Context, tx *sql.Tx, id string) (domain.Order, error) {
	db, err := openOn(tx)
	if err != nil {
		return domain.Order{}, err
	}
	return take(db.WithContext(ctx), id, true)
}

// InsertOrder writes a new order on tx.
func (r *Repository) InsertOrder(ctx context.Context, tx *sql.Tx, order domain.Order) error {
	db, err := openOn(tx)
	if err != nil {
		return err
	}
	if err := db.WithContext(ctx).Create(rowFrom(order)).Error; err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	return nil
}

// UpdateOrder saves a cancellation only while the row is still created, so two
// cancellations cannot both succeed.
func (r *Repository) UpdateOrder(ctx context.Context, tx *sql.Tx, order domain.Order) error {
	db, err := openOn(tx)
	if err != nil {
		return err
	}
	result := db.WithContext(ctx).Model(&orderRow{}).
		Where("id = ? AND status = ?", order.ID, string(domain.StatusCreated)).
		Updates(map[string]any{
			"status":     string(order.Status),
			"updated_at": order.UpdatedAt,
		})
	if result.Error != nil {
		return fmt.Errorf("update order: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return domain.ErrCannotCancel
	}
	return nil
}

func take(db *gorm.DB, id string, lock bool) (domain.Order, error) {
	query := db
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var row orderRow
	err := query.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Order{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("find order: %w", err)
	}
	return row.toDomain()
}

type orderRow struct {
	ID            string          `gorm:"primaryKey;column:id"`
	OwnerID       string          `gorm:"column:owner_id"`
	BaseCurrency  string          `gorm:"column:base_currency"`
	QuoteCurrency string          `gorm:"column:quote_currency"`
	AmountBase    decimal.Decimal `gorm:"column:amount_base"`
	Rate          decimal.Decimal `gorm:"column:rate"`
	AmountQuote   decimal.Decimal `gorm:"column:amount_quote"`
	RateSource    string          `gorm:"column:rate_source"`
	Status        string          `gorm:"column:status"`
	CreatedAt     time.Time       `gorm:"column:created_at"`
	UpdatedAt     time.Time       `gorm:"column:updated_at"`
}

func (orderRow) TableName() string { return "orders" }

func rowFrom(order domain.Order) *orderRow {
	return &orderRow{
		ID:            order.ID,
		OwnerID:       order.OwnerID,
		BaseCurrency:  order.BaseCurrency,
		QuoteCurrency: order.QuoteCurrency,
		AmountBase:    order.AmountBase,
		Rate:          order.Rate,
		AmountQuote:   order.AmountQuote,
		RateSource:    order.RateSource,
		Status:        string(order.Status),
		CreatedAt:     order.CreatedAt,
		UpdatedAt:     order.UpdatedAt,
	}
}

func (row orderRow) toDomain() (domain.Order, error) {
	status := domain.Status(row.Status)
	if status != domain.StatusCreated && status != domain.StatusCancelled {
		return domain.Order{}, fmt.Errorf("order %s has status %q", row.ID, row.Status)
	}
	return domain.Order{
		ID:            row.ID,
		OwnerID:       row.OwnerID,
		BaseCurrency:  row.BaseCurrency,
		QuoteCurrency: row.QuoteCurrency,
		AmountBase:    row.AmountBase,
		Rate:          row.Rate,
		AmountQuote:   row.AmountQuote,
		RateSource:    row.RateSource,
		Status:        status,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}
