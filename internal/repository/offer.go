package repository

import (
	"context"
	"fmt"
	"grocery_scraper/internal/models"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OfferRepository defines the interface for persisting offer data.
type OfferRepository interface {
	InsertOffers(ctx context.Context, offers []models.Offer) (int, error)
	CountOffers(ctx context.Context) (int, error)
	GetAllOffers(ctx context.Context) ([]models.Offer, error)
	GetOfferHistory(ctx context.Context, productName string) ([]models.Offer, error)
	FindSimilarOffers(ctx context.Context, query string) ([]models.Offer, error)
	Init(ctx context.Context) error
}

// PostgresOfferRepository implements the OfferRepository interface for PostgreSQL using GORM.
type PostgresOfferRepository struct {
	db *gorm.DB
}

// NewPostgresOfferRepository creates a new instance.
func NewPostgresOfferRepository(db *gorm.DB) *PostgresOfferRepository {
	return &PostgresOfferRepository{
		db: db,
	}
}

// Init handles GORM's automatic table creation/migration.
func (r *PostgresOfferRepository) Init(ctx context.Context) error {
	return r.db.WithContext(ctx).AutoMigrate(&models.Offer{})
}

// InsertOffers uses GORM to perform a bulk UPSERT (Insert or Update) operation.
// The unique index now includes valid_from, so each week's offers are stored separately.
// Offers are deduplicated by (store_name, name, valid_from) before insertion to avoid
// PostgreSQL's "ON CONFLICT DO UPDATE command cannot affect row a second time" error.
func (r *PostgresOfferRepository) InsertOffers(ctx context.Context, offers []models.Offer) (int, error) {
	if len(offers) == 0 {
		return 0, nil
	}

	// Deduplicate: keep the last occurrence for each (store_name, name, valid_from) key.
	type key struct {
		StoreName string
		Name      string
		ValidFrom time.Time
	}
	seen := make(map[key]int, len(offers))
	deduped := make([]models.Offer, 0, len(offers))
	for _, o := range offers {
		k := key{o.StoreName, o.Name, o.ValidFrom}
		if idx, exists := seen[k]; exists {
			deduped[idx] = o // overwrite with latest
		} else {
			seen[k] = len(deduped)
			deduped = append(deduped, o)
		}
	}

	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "store_name"}, {Name: "name"}, {Name: "valid_from"}},
		UpdateAll: true,
	}).CreateInBatches(&deduped, 100)

	if result.Error != nil {
		return 0, fmt.Errorf("gorm bulk upsert failed: %w", result.Error)
	}

	return int(result.RowsAffected), nil
}

// CountOffers returns the total number of offers in the table.
func (r *PostgresOfferRepository) CountOffers(ctx context.Context) (int, error) {
	var count int64
	result := r.db.WithContext(ctx).Model(&models.Offer{}).Count(&count)
	if result.Error != nil {
		return 0, fmt.Errorf("gorm count failed: %w", result.Error)
	}
	return int(count), nil
}

// GetAllOffers returns all currently active offers.
func (r *PostgresOfferRepository) GetAllOffers(ctx context.Context) ([]models.Offer, error) {
	var offers []models.Offer
	now := time.Now()
	result := r.db.WithContext(ctx).Where("valid_from <= ? AND valid_to >= ?", now, now).Find(&offers)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to retrieve offers: %w", result.Error)
	}
	return offers, nil
}

// GetOfferHistory returns all historical offers for a product (by name, case-insensitive partial match).
// Results are ordered by valid_from descending so newest weeks appear first.
func (r *PostgresOfferRepository) GetOfferHistory(ctx context.Context, productName string) ([]models.Offer, error) {
	var offers []models.Offer
	result := r.db.WithContext(ctx).
		Where("LOWER(name) LIKE LOWER(?)", "%"+productName+"%").
		Order("valid_from DESC, store_name ASC").
		Find(&offers)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to retrieve offer history: %w", result.Error)
	}
	return offers, nil
}

// FindSimilarOffers finds current offers matching a query term, useful for comparing
// similar products across stores and brands (e.g., "pasta" returns Barilla and ICA brand pasta).
func (r *PostgresOfferRepository) FindSimilarOffers(ctx context.Context, query string) ([]models.Offer, error) {
	var offers []models.Offer
	now := time.Now()
	result := r.db.WithContext(ctx).
		Where("(LOWER(name) LIKE LOWER(?) OR LOWER(brand) LIKE LOWER(?)) AND valid_from <= ? AND valid_to >= ?",
			"%"+query+"%", "%"+query+"%", now, now).
		Order("name ASC, store_name ASC").
		Find(&offers)

	if result.Error != nil {
		return nil, fmt.Errorf("failed to find similar offers: %w", result.Error)
	}
	return offers, nil
}
