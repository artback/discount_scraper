package parser

import (
	"context"
	"fmt"
	"io"
	"log"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

var willysSparaRegex = regexp.MustCompile(`Spara\s+([\d,\.]+)(?:\s*-\s*([\d,\.]+))?\s*kr`)

// willysDealParser parses offer data from Willys HTML.
type willysDealParser struct{}

// NewWillysParser creates a new Willys parser instance.
func NewWillysParser() OfferParser {
	return &willysDealParser{}
}

// ParseRawOffers extracts raw offer data from Willys rendered HTML.
func (p *willysDealParser) ParseRawOffers(ctx context.Context, reader io.Reader) ([]RawOffer, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Willys HTML: %w", err)
	}

	gDoc := goquery.NewDocumentFromNode(doc)
	var rawOffers []RawOffer

	gDoc.Find("[data-testid=\"product\"]").Each(func(i int, s *goquery.Selection) {
		name := strings.TrimSpace(s.Find("[itemprop=\"name\"]").Text())
		if name == "" {
			return
		}

		brand := strings.TrimSpace(s.Find("[itemprop=\"brand\"]").Text())
		imageURL, _ := s.Find("[itemprop=\"image\"]").Attr("src")

		// Use meta[itemprop="price"] — it has the correct price in kronor (e.g., "109,00").
		var dealText string
		if metaPrice, exists := s.Find("meta[itemprop=\"price\"]").Attr("content"); exists {
			dealText = strings.ToLower(strings.TrimSpace(metaPrice)) + " kr"
		}

		// Extract "Spara X kr" from the card to compute original price.
		// "Spara 16,18 kr" means savings = 16.18, so original = salePrice + savings.
		// For ranges like "Spara 30,00-49,10 kr", use the average.
		var origText string
		s.Find("div, span").Each(func(_ int, el *goquery.Selection) {
			text := strings.TrimSpace(el.Text())
			if origText != "" {
				return
			}
			if matches := willysSparaRegex.FindStringSubmatch(text); len(matches) > 1 {
				savingsStr := strings.ReplaceAll(matches[1], ",", ".")
				savings, err := strconv.ParseFloat(savingsStr, 64)
				if err != nil {
					return
				}
				// If it's a range "30,00-49,10", average them
				if matches[2] != "" {
					highStr := strings.ReplaceAll(matches[2], ",", ".")
					high, err := strconv.ParseFloat(highStr, 64)
					if err == nil {
						savings = (savings + high) / 2
					}
				}
				// Format as "Ord.pris X" so the service's originalPriceRegex picks it up
				origPrice := 0.0
				// Parse the meta price to compute original
				if metaPrice, exists := s.Find("meta[itemprop=\"price\"]").Attr("content"); exists {
					priceStr := strings.ReplaceAll(strings.TrimSpace(metaPrice), ",", ".")
					if p, err := strconv.ParseFloat(priceStr, 64); err == nil {
						origPrice = p + savings
					}
				}
				if origPrice > 0 {
					origText = fmt.Sprintf("Ord.pris %.2f", origPrice)
				}
			}
		})

		// Get product link for promotion ID
		promotionID := ""
		if href, exists := s.Find("a").First().Attr("href"); exists {
			promotionID = href
		}

		rawOffers = append(rawOffers, RawOffer{
			PromotionID:  promotionID,
			Name:         name,
			Brand:        brand,
			ImageURL:     imageURL,
			OriginalText: origText,
			DealText:     dealText,
		})
	})

	if len(rawOffers) > 0 {
		log.Printf("Willys parser: Found %d offers", len(rawOffers))
	}

	return rawOffers, nil
}
