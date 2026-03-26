package parser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// lidlDealParser parses offer data from Lidl flyer API JSON.
type lidlDealParser struct{}

// NewLidlParser creates a new Lidl parser instance.
func NewLidlParser() OfferParser {
	return &lidlDealParser{}
}

type lidlFlyerData struct {
	Title     string `json:"title"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
	Pages     []struct {
		PageNumber int    `json:"pageNumber"`
		Keywords   string `json:"keywords"`
		AltText    string `json:"altText"`
		ImageURL   string `json:"imageURL"`
	} `json:"pages"`
}

var (
	// "NNN-" = whole kronor price (e.g., "159-" = 159 kr, "28-" = 28 kr)
	lidlWholeKrPrice = regexp.MustCompile(`\b(\d{2,3})-\b`)
	// Percentage discount: "-36%", "-28%"
	lidlDiscountPct = regexp.MustCompile(`-(\d{1,2})%`)
	// "Jfr NNNN" = comparison price per kg/l (to be ignored as retail price)
	lidlJfrPrice = regexp.MustCompile(`(?i)\bJfr\b`)
	// Öre prices: 4-5 digit numbers that aren't years or Jfr prices
	lidlOrePrice = regexp.MustCompile(`\b(\d{4,5})\b`)
)

// ParseRawOffers extracts raw offer data from Lidl flyer JSON.
func (p *lidlDealParser) ParseRawOffers(ctx context.Context, reader io.Reader) ([]RawOffer, error) {
	var data lidlFlyerData
	if err := json.NewDecoder(reader).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to decode Lidl flyer data: %w", err)
	}

	var rawOffers []RawOffer
	seen := make(map[string]bool)

	for _, page := range data.Pages {
		altText := sanitizeUTF8(page.AltText)
		keywords := sanitizeUTF8(page.Keywords)

		if altText == "" || isNonFoodPage(strings.ToLower(altText)) {
			continue
		}

		// Extract product names from altText
		productNames := extractProductNames(altText)

		// Parse keyword blocks to find prices and discounts
		priceMap := parseKeywordPrices(keywords, productNames)

		for i, name := range productNames {
			key := strings.ToLower(name)
			if seen[key] || len(name) < 3 {
				continue
			}
			seen[key] = true

			info := priceMap[key]
			var dealText, origText string

			if info.price > 0 && info.discount > 0 {
				// Have both: set price as deal, compute original from discount
				dealText = fmt.Sprintf("%.2f kr", info.price)
				origPrice := info.price / (1.0 - float64(info.discount)/100.0)
				origText = fmt.Sprintf("Ord.pris %.2f", origPrice)
			} else if info.price > 0 {
				dealText = fmt.Sprintf("%.2f kr", info.price)
			} else if info.discount > 0 {
				dealText = fmt.Sprintf("-%d%%", info.discount)
			}

			// Compute vertical position on the page based on keyword order.
			// Encode as a URL fragment so the frontend can crop the image.
			// Products are roughly evenly distributed down the page.
			yPercent := 0
			if len(productNames) > 1 {
				yPercent = (i * 100) / len(productNames)
			}
			imageURL := fmt.Sprintf("%s#ypos=%d", page.ImageURL, yPercent)

			rawOffers = append(rawOffers, RawOffer{
				PromotionID:  "",
				Name:         name,
				Brand:        "",
				ImageURL:     imageURL,
				OriginalText: origText,
				DealText:     dealText,
				ValidFrom:    data.StartDate,
				ValidTo:      data.EndDate,
			})
		}
	}

	if len(rawOffers) > 0 {
		log.Printf("Lidl parser: Extracted %d offers from flyer '%s'", len(rawOffers), data.Title)
	}

	return rawOffers, nil
}

type priceInfo struct {
	price    float64
	discount int
}

// parseKeywordPrices tries to associate prices/discounts from the keyword text
// with known product names. It scans the full keyword context around each product
// name for both prices and discounts.
func parseKeywordPrices(keywords string, productNames []string) map[string]priceInfo {
	result := make(map[string]priceInfo)
	kwLower := strings.ToLower(keywords)

	for _, name := range productNames {
		nameLower := strings.ToLower(name)

		// Find product in keywords
		idx := strings.Index(kwLower, nameLower)
		if idx == -1 {
			for _, w := range strings.Fields(nameLower) {
				if len(w) >= 4 {
					idx = strings.Index(kwLower, w)
					if idx >= 0 {
						break
					}
				}
			}
		}
		if idx == -1 {
			continue
		}

		// Look at text before (30 chars) and after (150 chars) the product name
		ctxStart := idx - 30
		if ctxStart < 0 {
			ctxStart = 0
		}
		ctxEnd := idx + len(name) + 150
		if ctxEnd > len(keywords) {
			ctxEnd = len(keywords)
		}
		context := keywords[ctxStart:ctxEnd]

		// Also look at just the text after the product name (closer = more relevant)
		afterStart := idx + len(name)
		if afterStart > len(keywords) {
			afterStart = len(keywords)
		}
		afterEnd := afterStart + 80
		if afterEnd > len(keywords) {
			afterEnd = len(keywords)
		}
		after := keywords[afterStart:afterEnd]

		info := priceInfo{}

		// Look for percentage discount in the nearby context
		if dm := lidlDiscountPct.FindStringSubmatch(context); len(dm) > 1 {
			info.discount, _ = strconv.Atoi(dm[1])
		}

		// Look for whole-kronor price ("159-", "28-") — prefer closer match
		if wm := lidlWholeKrPrice.FindAllStringSubmatch(after, -1); len(wm) > 0 {
			for _, m := range wm {
				val, _ := strconv.Atoi(m[1])
				if val >= 10 && val <= 999 {
					info.price = float64(val)
					break
				}
			}
		}

		// If no whole-kr price, try öre prices in the close context (skip Jfr prices)
		if info.price == 0 {
			oreMatches := lidlOrePrice.FindAllStringSubmatchIndex(after, -1)
			for _, loc := range oreMatches {
				matchStr := after[loc[2]:loc[3]]
				val, _ := strconv.Atoi(matchStr)

				if val >= 2020 && val <= 2030 {
					continue
				}

				prefixStart := loc[2] - 10
				if prefixStart < 0 {
					prefixStart = 0
				}
				prefix := strings.ToLower(after[prefixStart:loc[2]])
				if strings.Contains(prefix, "jfr") {
					continue
				}

				price := float64(val) / 100.0
				if price >= 5 && price <= 150 {
					info.price = price
					break
				}
			}
		}

		result[strings.ToLower(name)] = info
	}

	return result
}

// isNonFoodPage checks if a page is about non-food items.
func isNonFoodPage(altLower string) bool {
	nonFoodKeywords := []string{
		"leksak", "sparkcykel", "träleksak", "lego", "hot wheels",
		"jacka", "jeans", "byxor", "t-shirt", "armbandsur",
		"trädgårdsverktyg", "kedjesåg", "grästrimmer", "gräsklippare",
		"taklampa", "kubhyll", "sängkläd", "dra-på-lakan",
		"blodtrycksmätare", "fotbubbelbad", "promenadkäpp",
		"magnolia", "klätterväxt", "vårblomm",
		"solcellslampa", "bistroset", "blomstertrappa",
		"avlastningsbord", "dekorationskorg",
		"hållbarhetsrapport",
	}
	for _, kw := range nonFoodKeywords {
		if strings.Contains(altLower, kw) {
			return true
		}
	}
	return false
}

// extractProductNames parses product names from altText.
func extractProductNames(altText string) []string {
	// Remove "samt information om..." suffixes
	re := regexp.MustCompile(`(?i),?\s*samt\s+information\s+om.*$`)
	altText = re.ReplaceAllString(altText, "")

	// Find product list after "erbjudanden på"
	reProducts := regexp.MustCompile(`(?i)erbjudanden\s+på\s+(?:matvaror\s+som\s+|delikatesser\s+som\s+)?(.+?)\.?\s*$`)
	matches := reProducts.FindAllStringSubmatch(altText, -1)

	var products []string
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		list := match[1]
		list = strings.ReplaceAll(list, " och ", ", ")
		parts := strings.Split(list, ", ")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			p = strings.TrimSuffix(p, ".")
			if p != "" && len(p) >= 3 {
				products = append(products, capitalizeFirst(p))
			}
		}
	}

	return products
}

// capitalizeFirst capitalizes the first letter of a string.
func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)
	runes[0] = []rune(strings.ToUpper(string(runes[0])))[0]
	return string(runes)
}

// sanitizeUTF8 removes invalid UTF-8 bytes from a string.
func sanitizeUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	v := make([]rune, 0, len(s))
	for i, r := range s {
		if r == utf8.RuneError {
			_, size := utf8.DecodeRuneInString(s[i:])
			if size == 1 {
				continue
			}
		}
		v = append(v, r)
	}
	return string(v)
}
