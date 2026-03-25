package parser

import (
	"context"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// lidlDealParser parses offer data from Lidl HTML.
type lidlDealParser struct{}

// NewLidlParser creates a new Lidl parser instance.
func NewLidlParser() OfferParser {
	return &lidlDealParser{}
}

// ParseRawOffers extracts raw offer data from Lidl rendered HTML.
// Lidl uses various product tile structures. We try multiple selector patterns.
func (p *lidlDealParser) ParseRawOffers(ctx context.Context, reader io.Reader) ([]RawOffer, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Lidl HTML: %w", err)
	}

	gDoc := goquery.NewDocumentFromNode(doc)
	var rawOffers []RawOffer

	// Try multiple selector patterns for Lidl product cards
	cardSelectors := []struct {
		card     string
		name     string
		price    string
		origText string
		brand    string
		link     string
	}{
		{
			card:     ".product-item, .ods-tile",
			name:     ".product-item__title, .ods-tile__title, [data-testid='product-title']",
			price:    ".product-item__price, .ods-tile__price, [data-testid='product-price']",
			origText: ".product-item__old-price, .ods-tile__old-price, [data-testid='product-old-price']",
			brand:    ".product-item__brand, .ods-tile__brand",
			link:     "a",
		},
		{
			card:     ".AProductGridbox__GridTile, [data-testid='product-tile']",
			name:     ".product-title, .tile-title, h3, h2",
			price:    ".product-price, .tile-price, [class*='price']:not([class*='old'])",
			origText: ".old-price, [class*='old-price'], [class*='crossed']",
			brand:    ".product-brand, .tile-brand",
			link:     "a",
		},
		{
			card:     "article, .promotion-card",
			name:     "h3, h2, .title, [class*='name'], [class*='title']",
			price:    "[class*='price']:not([class*='old']):not([class*='original']), .sale-price",
			origText: "[class*='original'], [class*='old'], [class*='crossed']",
			brand:    "[class*='brand']",
			link:     "a",
		},
	}

	for _, sel := range cardSelectors {
		gDoc.Find(sel.card).Each(func(i int, s *goquery.Selection) {
			name := strings.TrimSpace(s.Find(sel.name).First().Text())
			if name == "" {
				return
			}

			dealText := strings.ToLower(strings.TrimSpace(s.Find(sel.price).First().Text()))
			origText := strings.TrimSpace(s.Find(sel.origText).First().Text())
			brand := strings.TrimSpace(s.Find(sel.brand).First().Text())

			promotionID := ""
			if href, exists := s.Find(sel.link).First().Attr("href"); exists {
				promotionID = href
			}
			if id, exists := s.Attr("data-product-id"); exists {
				promotionID = id
			}

			rawOffers = append(rawOffers, RawOffer{
				PromotionID:  promotionID,
				Name:         name,
				Brand:        brand,
				OriginalText: origText,
				DealText:     dealText,
			})
		})

		if len(rawOffers) > 0 {
			log.Printf("Lidl parser: Found %d offers using selector %q", len(rawOffers), sel.card)
			break
		}
	}

	return rawOffers, nil
}
