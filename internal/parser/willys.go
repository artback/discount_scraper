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

// willysDealParser parses offer data from Willys HTML.
type willysDealParser struct{}

// NewWillysParser creates a new Willys parser instance.
func NewWillysParser() OfferParser {
	return &willysDealParser{}
}

// ParseRawOffers extracts raw offer data from Willys rendered HTML.
// Willys uses various product card structures. We try multiple selector patterns.
func (p *willysDealParser) ParseRawOffers(ctx context.Context, reader io.Reader) ([]RawOffer, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Willys HTML: %w", err)
	}

	gDoc := goquery.NewDocumentFromNode(doc)
	var rawOffers []RawOffer

	// Try primary selectors for Willys product cards
	cardSelectors := []struct {
		card     string
		name     string
		price    string
		origText string
		brand    string
		link     string
	}{
		{
			card:     ".Product, .ProductTeaser",
			name:     ".Product__name, .ProductTeaser__name, [data-testid='product-name']",
			price:    ".Product__price, .ProductTeaser__price, [data-testid='product-price']",
			origText: ".Product__originalPrice, .ProductTeaser__originalPrice, [data-testid='product-original-price']",
			brand:    ".Product__brand, .ProductTeaser__brand, [data-testid='product-brand']",
			link:     "a",
		},
		{
			card:     "[data-testid='product']",
			name:     "[data-testid='product-name'], .product-name, h3, h2",
			price:    "[data-testid='product-price'], .product-price, .price",
			origText: "[data-testid='product-original-price'], .original-price",
			brand:    "[data-testid='product-brand'], .product-brand, .brand",
			link:     "a",
		},
		{
			card:     "article",
			name:     "h3, h2, .title, [class*='name'], [class*='title']",
			price:    "[class*='price'], .sale-price, .campaign-price",
			origText: "[class*='original'], [class*='ordinary'], .old-price",
			brand:    "[class*='brand'], .brand",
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
			log.Printf("Willys parser: Found %d offers using selector %q", len(rawOffers), sel.card)
			break
		}
	}

	return rawOffers, nil
}
