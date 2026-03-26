package service

import (
	"context"
	"fmt"
	"grocery_scraper/internal/models"
	"grocery_scraper/internal/parser"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Base URLs for each store chain
const (
	ICA_BASE_URL    = "https://www.ica.se/erbjudanden"
	WILLYS_BASE_URL = "https://www.willys.se/erbjudanden"
	LIDL_BASE_URL   = "https://www.lidl.se/erbjudanden"
)

// Fetcher defines a generic contract for fetching rendered HTML from a store.
type Fetcher interface {
	Fetch(ctx context.Context, url string) (io.Reader, error)
}

// OfferService defines the business logic contract.
type OfferService interface {
	GetStoreOffers(ctx context.Context, store models.Store) ([]models.Offer, error)
}

// offerService is the concrete service implementation.
type offerService struct {
	Fetchers    map[string]Fetcher       // keyed by chain name
	Parsers     map[string]parser.OfferParser // keyed by chain name
	Categorizer Categorizer
}

// NewOfferService creates a new service instance with dependencies.
func NewOfferService(fetchers map[string]Fetcher, parsers map[string]parser.OfferParser, categorizer Categorizer) OfferService {
	return &offerService{
		Fetchers:    fetchers,
		Parsers:     parsers,
		Categorizer: categorizer,
	}
}

// --- Regular Expressions (Business Logic/Transformation) ---
var (
	originalPriceRegex = regexp.MustCompile(`(?i)(?:ord\.?\s*pris|ordinarie\s*pris|jfr\.?\s*pris)\s*([\d:,.-]+)`)
	singlePriceRegex   = regexp.MustCompile(`(\d+[\.,]?\d*)\s*(?:[-:\/]|kr|st|kg)*`)
	multibuyRegex      = regexp.MustCompile(`(\d+)\s*(?:för|st)\s*([\d\s:,\.]+)`)
	percentageRegex    = regexp.MustCompile(`(\d+)%`)
	// "Köp 3 betala för 2" — buy X pay for Y pattern
	buyPayRegex = regexp.MustCompile(`(?i)köp\s*(\d+)\s*betala\s*för\s*(\d+)`)
)

// cleanAndParse removes currency separators and whitespace to prepare for float conversion.
// Swedish prices use ":" as decimal separator (e.g., "17:90" = 17.90 kr).
func cleanAndParse(priceStr string) float64 {
	cleanStr := strings.ReplaceAll(priceStr, ":", ".")
	cleanStr = strings.ReplaceAll(cleanStr, ",", ".")
	reStrip := regexp.MustCompile(`[^\d\.\s]`)
	cleanStr = reStrip.ReplaceAllString(cleanStr, "")
	cleanStr = strings.ReplaceAll(cleanStr, " ", "")

	price, err := strconv.ParseFloat(cleanStr, 64)
	if err != nil {
		return 0
	}
	return price
}

// parsePrice handles single prices, price ranges (X-Y), and returns the average for a range.
func parsePrice(priceString string) float64 {
	if priceString == "" {
		return 0
	}
	if strings.Contains(priceString, "-") {
		reRange := regexp.MustCompile(`[\d:,\.]+`)
		matches := reRange.FindAllString(priceString, 2)

		if len(matches) == 2 {
			priceMin := cleanAndParse(matches[0])
			priceMax := cleanAndParse(matches[1])

			if priceMin > 0 && priceMax > 0 {
				return (priceMin + priceMax) / 2
			}
		}
	}
	return cleanAndParse(priceString)
}

// calculateDiscount computes the discount percentage based on the offer type.
func calculateDiscount(offer models.Offer) float64 {
	if offer.Type == "percentage" {
		return float64(offer.Discount)
	}

	var originalTotal float64
	var saleTotal float64

	switch offer.Type {
	case "single":
		originalTotal = offer.OriginalPrice
		saleTotal = offer.SalePrice
	case "multibuy":
		originalTotal = offer.OriginalPrice * float64(offer.SaleQuantity)
		saleTotal = offer.SalePriceTotal
	default:
		return 0
	}

	if originalTotal == 0 {
		return 0.0
	}

	discount := ((originalTotal - saleTotal) / originalTotal) * 100
	roundedDiscount := math.Round(discount*100) / 100

	return roundedDiscount
}

// getValidityPeriod returns the start (Monday) and end (Sunday) of the current week.
func getValidityPeriod() (time.Time, time.Time) {
	now := time.Now()
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	daysToSubtract := weekday - 1

	start := now.AddDate(0, 0, -daysToSubtract)
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location())

	end := start.AddDate(0, 0, 6)
	end = time.Date(end.Year(), end.Month(), end.Day(), 23, 59, 59, 999999999, end.Location())

	return start, end
}

// buildStoreURL constructs the full URL for a store based on its chain.
func buildStoreURL(store models.Store) string {
	switch store.Chain {
	case "willys":
		if store.URLSlug != "" {
			// Willys uses StoreID query parameter for store-specific offers
			return fmt.Sprintf("%s/butik?StoreID=%s", WILLYS_BASE_URL, store.URLSlug)
		}
		return WILLYS_BASE_URL
	case "lidl":
		// Lidl uses a flyer API. URLSlug can be a flyer_identifier or empty for auto-discovery.
		return store.URLSlug
	default: // "ica"
		return fmt.Sprintf("%s/%s", ICA_BASE_URL, store.URLSlug)
	}
}

// buildProductURL constructs the product detail URL.
func buildProductURL(store models.Store, promotionID string) string {
	switch store.Chain {
	case "willys":
		// Willys promotionID is already a relative path like /erbjudanden/offline-...
		if strings.HasPrefix(promotionID, "/") {
			return "https://www.willys.se" + promotionID
		}
		return fmt.Sprintf("https://www.willys.se/erbjudanden/%s", promotionID)
	case "lidl":
		return "https://www.lidl.se/c/reklamblad/s10018018"
	default: // "ica"
		return fmt.Sprintf("%s/%s?id=%s&action=details", ICA_BASE_URL, store.URLSlug, promotionID)
	}
}

// GetStoreOffers orchestrates the fetching, parsing, transformation, and classification steps.
func (s *offerService) GetStoreOffers(ctx context.Context, store models.Store) ([]models.Offer, error) {
	chain := store.Chain
	if chain == "" {
		chain = "ica"
	}

	fetcher, ok := s.Fetchers[chain]
	if !ok {
		return nil, fmt.Errorf("no fetcher registered for chain %q", chain)
	}

	offerParser, ok := s.Parsers[chain]
	if !ok {
		return nil, fmt.Errorf("no parser registered for chain %q", chain)
	}

	// 1. Fetch HTML content
	storeURL := buildStoreURL(store)
	htmlReader, err := fetcher.Fetch(ctx, storeURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch rendered HTML for %s: %w", store.Name, err)
	}

	if closer, ok := htmlReader.(io.Closer); ok {
		defer closer.Close()
	}

	// 2. Parse Raw Data
	rawDeals, err := offerParser.ParseRawOffers(ctx, htmlReader)
	if err != nil {
		return nil, fmt.Errorf("failed to extract raw offers for %s: %w", store.Name, err)
	}

	// 3. Transform Raw Data into structured Offers
	var productNames []string
	var tempOffers []models.Offer

	defaultFrom, defaultTo := getValidityPeriod()

	for _, rawDeal := range rawDeals {
		originalPrice := 0.0
		if match := originalPriceRegex.FindStringSubmatch(rawDeal.OriginalText); len(match) > 1 {
			originalPrice = parsePrice(match[1])
		}

		// Use offer-specific validity dates if provided, otherwise fall back to default week
		validFrom, validTo := defaultFrom, defaultTo
		if rawDeal.ValidFrom != "" {
			if t, err := time.Parse("2006-01-02", rawDeal.ValidFrom); err == nil {
				validFrom = t
			}
		}
		if rawDeal.ValidTo != "" {
			if t, err := time.Parse("2006-01-02", rawDeal.ValidTo); err == nil {
				validTo = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 999999999, t.Location())
			}
		}

		deal := models.Offer{
			StoreName:     store.Name,
			StoreChain:    chain,
			Name:          rawDeal.Name,
			Brand:         rawDeal.Brand,
			ImageURL:      rawDeal.ImageURL,
			OriginalPrice: originalPrice,
			Type:          "unknown",
			ValidFrom:     validFrom,
			ValidTo:       validTo,
		}

		deal.ProductURL = buildProductURL(store, rawDeal.PromotionID)

		// Determine Offer Type and Extract Sale Details
		if buyPayMatch := buyPayRegex.FindStringSubmatch(rawDeal.DealText); len(buyPayMatch) > 2 {
			// "Köp 3 betala för 2" — buy X pay for Y
			buyQty, _ := strconv.Atoi(buyPayMatch[1])
			payQty, _ := strconv.Atoi(buyPayMatch[2])
			deal.Type = "multibuy"
			deal.SaleQuantity = buyQty
			if originalPrice > 0 && buyQty > 0 {
				deal.SalePriceTotal = originalPrice * float64(payQty)
			}
		} else if percentageMatch := percentageRegex.FindStringSubmatch(rawDeal.DealText); len(percentageMatch) > 1 {
			deal.Type = "percentage"
			deal.Discount, _ = strconv.Atoi(percentageMatch[1])
		} else if multibuyMatch := multibuyRegex.FindStringSubmatch(rawDeal.DealText); len(multibuyMatch) > 2 {
			deal.Type = "multibuy"
			deal.SaleQuantity, _ = strconv.Atoi(multibuyMatch[1])
			deal.SalePriceTotal = parsePrice(multibuyMatch[2])
		} else if singlePriceMatch := singlePriceRegex.FindStringSubmatch(rawDeal.DealText); len(singlePriceMatch) > 1 {
			deal.Type = "single"
			deal.SalePrice = parsePrice(singlePriceMatch[1])
		}

		if originalPrice == 0 {
			deal.OriginalPrice = deal.SalePrice
		}

		deal.DiscountPercentage = calculateDiscount(deal)

		// Skip offers where we know there's no discount:
		// An explicit original price was parsed from the page and equals the sale price.
		hasDiscount := deal.DiscountPercentage > 0 || deal.Discount > 0
		if originalPrice > 0 && !hasDiscount {
			continue
		}

		tempOffers = append(tempOffers, deal)
		productNames = append(productNames, deal.Name)
	}

	// 4. Classify Products (AI Enhancement) - categories, dietary tags, brand
	if s.Categorizer != nil && len(productNames) > 0 {
		classificationsMap, err := s.Categorizer.Categorize(ctx, productNames)
		if err != nil {
			fmt.Printf("Warning: Failed to classify products for %s: %v\n", store.Name, err)
		} else {
			for i := range tempOffers {
				if cls, ok := classificationsMap[tempOffers[i].Name]; ok {
					tempOffers[i].Categories = cls.Categories
					tempOffers[i].DietaryTags = cls.DietaryTags
					// Only override brand if not already set by the parser
					if tempOffers[i].Brand == "" && cls.Brand != "" {
						tempOffers[i].Brand = cls.Brand
					}
				}
			}
		}
	}

	return tempOffers, nil
}
