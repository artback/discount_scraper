package repository

import (
	"context"
	"fmt"
	"grocery_scraper/pkg/headless"
	"io"
	"log"
	"net/http"

	"github.com/chromedp/chromedp"
)

const (
	// Lidl uses a Next.js-based site with server-side + client-side rendering.
	LIDL_OFFER_CARD_SELECTOR       = ".product-item, .ods-tile, .ATheHeroStage__Wrapper article"
	LIDL_OFFERS_CONTAINER_SELECTOR = ".AHeroTeaserGrid, .product-grid, [data-grid], main"
)

// LidlRepository fetches rendered HTML from Lidl store pages.
type LidlRepository struct {
	Client *http.Client
}

// NewLidlRepository creates and returns a new Lidl repository instance.
func NewLidlRepository() *LidlRepository {
	return &LidlRepository{
		Client: &http.Client{},
	}
}

func (r *LidlRepository) Fetch(ctx context.Context, url string) (io.Reader, error) {
	return headless.FetchRenderedContent(ctx, url, LidlOfferWaitStrategy, LIDL_OFFERS_CONTAINER_SELECTOR)
}

// LidlOfferWaitStrategy waits for Lidl offers to load.
func LidlOfferWaitStrategy(ctx context.Context, url string) error {
	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Evaluate(`Object.defineProperty(navigator, 'webdriver', {get: () => false, configurable: true});`, nil),
		// Accept cookies if the banner appears
		chromedp.Evaluate(`
			(function() {
				const btn = document.querySelector('#onetrust-accept-btn-handler, [data-testid="cookie-accept-all"], .cookie-alert-extended-button');
				if (btn) btn.click();
			})();
		`, nil),
	)
	if err != nil {
		return fmt.Errorf("could not navigate to Lidl page '%s': %w", url, err)
	}

	// Wait for product cards to render - try multiple selectors
	selectors := []string{
		".product-item",
		".ods-tile",
		"[data-testid='product-tile']",
		".AProductGridbox__GridTile",
		"article",
	}

	for _, sel := range selectors {
		err := chromedp.Run(ctx,
			chromedp.WaitVisible(sel, chromedp.ByQuery),
		)
		if err == nil {
			log.Printf("Lidl strategy: Found offers using selector %q", sel)
			return nil
		}
	}

	return fmt.Errorf("timed out waiting for Lidl offers to render at '%s'", url)
}
