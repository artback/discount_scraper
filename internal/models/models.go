package models

import (
	"database/sql/driver"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// StringArray is a custom type to handle []string mapping to Postgres text[]
type StringArray []string

// Scan implements the sql.Scanner interface
func (a *StringArray) Scan(value interface{}) error {
	if value == nil {
		*a = nil
		return nil
	}

	var strVal string
	switch v := value.(type) {
	case []byte:
		strVal = string(v)
	case string:
		strVal = v
	default:
		return errors.New("failed to scan StringArray: value is not string or []byte")
	}

	strVal = strings.Trim(strVal, "{}")
	if strVal == "" {
		*a = []string{}
		return nil
	}

	parts := strings.Split(strVal, ",")
	for i, part := range parts {
		parts[i] = strings.Trim(part, "\"")
	}
	*a = StringArray(parts)
	return nil
}

// Value implements the driver.Valuer interface
func (a StringArray) Value() (driver.Value, error) {
	if len(a) == 0 {
		return nil, nil
	}

	var parts []string
	for _, s := range a {
		escaped := strings.ReplaceAll(s, "\\", "\\\\")
		escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
		parts = append(parts, "\""+escaped+"\"")
	}

	return "{" + strings.Join(parts, ",") + "}", nil
}

// Store struct holds the display name, unique URL slug, and store chain identifier.
type Store struct {
	Name    string `mapstructure:"name"`
	URLSlug string `mapstructure:"url_slug"`
	Chain   string `mapstructure:"chain"` // "ica", "lidl", "willys"
}

// Offer represents an offer for a product.
//
// swagger:model Offer
type Offer struct {
	gorm.Model

	// the name of the store
	StoreName string `json:"storeName" gorm:"type:varchar(100);uniqueIndex:idx_store_product_period"`
	// the store chain (ica, lidl, willys)
	StoreChain string `json:"storeChain" gorm:"type:varchar(50);index"`
	// the name of the product
	Name string `json:"name" gorm:"type:varchar(255);uniqueIndex:idx_store_product_period"`
	// the brand of the product (e.g. Barilla, ICA, Oatly)
	Brand string `json:"brand" gorm:"type:varchar(100);index"`
	// the url of the product
	ProductURL string `json:"productURL" gorm:"type:varchar(2048)"`
	// the url of the product image/thumbnail
	ImageURL string `json:"imageURL" gorm:"type:varchar(2048)"`
	// the type of the offer
	Type string `json:"type" gorm:"type:varchar(50)"`

	// the original price of the product
	OriginalPrice float64 `json:"originalPrice" gorm:"type:numeric(12, 2)"`
	// the sale price of the product
	SalePrice float64 `json:"salePrice" gorm:"type:numeric(12, 2);not null"`
	// the quantity of the product for the sale price
	SaleQuantity int `json:"saleQuantity"`
	// the total price of the sale
	SalePriceTotal float64 `json:"salePriceTotal" gorm:"type:numeric(12, 2)"`
	// the discount of the product
	Discount int `json:"discount"`
	// the discount percentage of the product
	DiscountPercentage float64 `json:"discountPercentage" gorm:"type:numeric(7, 2)"`

	// Categories for the product (e.g. Mejeri, Frukt & Grönt)
	Categories StringArray `json:"categories" gorm:"type:text[]"`
	// Dietary tags (e.g. vegan, vegetarian, laktosfri, glutenfri)
	DietaryTags StringArray `json:"dietaryTags" gorm:"type:text[]"`

	// Validity period of the offer - included in unique index for historical data
	ValidFrom time.Time `json:"validFrom" gorm:"index;uniqueIndex:idx_store_product_period"`
	ValidTo   time.Time `json:"validTo" gorm:"index"`
}
