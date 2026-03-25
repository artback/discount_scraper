package parser

import (
	"context"
	"fmt"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
	"io"
	"log"
	"strings"
)

// RawOffer is a Data Transfer Object (DTO) used internally to pass the raw,
// unparsed string data from the scraper to the service's business logic.
type RawOffer struct {
	PromotionID  string
	Name         string
	Brand        string // Brand name if extractable from the page
	OriginalText string
	DealText     string
}

// OfferParser defines the contract for scraping and extracting raw offer data
// from the HTML source. It knows how to read the HTML structure.
type OfferParser interface {
	ParseRawOffers(ctx context.Context, reader io.Reader) ([]RawOffer, error)
}

// icaDealParser is the concrete implementation of the scraping logic for ICA.
type icaDealParser struct {
}

// NewICAParser creates a new ICA parser instance.
func NewICAParser() OfferParser {
	return &icaDealParser{}
}

// NewOfferParser creates a new parser instance (alias for NewICAParser for backward compatibility).
func NewOfferParser() OfferParser {
	return NewICAParser()
}

// ParseRawOffers fetches the rendered HTML and extracts only the required string data
// (name, original price text, deal price text) for each offer card.
func (p *icaDealParser) ParseRawOffers(ctx context.Context, reader io.Reader) ([]RawOffer, error) {
	htmlReader := reader

	doc, err := html.Parse(htmlReader)
	if err != nil {
		if closer, ok := htmlReader.(io.Closer); ok {
			closer.Close()
		}
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	var rawOffers []RawOffer
	goquery.NewDocumentFromNode(doc).Find("article").Each(func(i int, sel *goquery.Selection) {
		promotionID, exists := sel.Attr("data-promotion-id")
		if !exists {
			return
		}

		name := strings.TrimSpace(sel.Find(".offer-card__title").Text())
		if name == "" {
			log.Printf("Missing name for promotion ID: %s. Skipping.", promotionID)
			return
		}

		rawOffers = append(rawOffers, RawOffer{
			PromotionID:  promotionID,
			Name:         name,
			OriginalText: sel.Find(".offer-card__text").Text(),
			DealText:     strings.ToLower(sel.Find(".price-splash__text").Text()),
		})
	})

	return rawOffers, nil
}
