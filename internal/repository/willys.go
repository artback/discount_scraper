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
	// Willys uses a React-based SPA. Offers are rendered as product cards in a grid.
	WILLYS_OFFER_CARD_SELECTOR       = ".Product"
	WILLYS_OFFERS_CONTAINER_SELECTOR = ".ProductsGrid, .PromotionList, [data-testid='product-grid'], main"
)

// WillysRepository fetches rendered HTML from Willys store pages.
type WillysRepository struct {
	Client *http.Client
}

// NewWillysRepository creates and returns a new Willys repository instance.
func NewWillysRepository() *WillysRepository {
	return &WillysRepository{
		Client: &http.Client{},
	}
}

func (r *WillysRepository) Fetch(ctx context.Context, url string) (io.Reader, error) {
	return headless.FetchRenderedContent(ctx, url, WillysOfferWaitStrategy, WILLYS_OFFERS_CONTAINER_SELECTOR)
}

// WillysOfferWaitStrategy waits for Willys offers to load.
// Willys uses client-side rendering, so we need to wait for product cards to appear.
func WillysOfferWaitStrategy(ctx context.Context, url string) error {
	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Evaluate(`Object.defineProperty(navigator, 'webdriver', {get: () => false, configurable: true});`, nil),
		// Accept cookies if the banner appears
		chromedp.Evaluate(`
			(function() {
				const btn = document.querySelector('[data-testid="cookie-accept-all"], .cookie-consent__accept, button[id*="accept"]');
				if (btn) btn.click();
			})();
		`, nil),
	)
	if err != nil {
		return fmt.Errorf("could not navigate to Willys page '%s': %w", url, err)
	}

	// Wait for product cards to render - try multiple selectors
	selectors := []string{
		WILLYS_OFFER_CARD_SELECTOR,
		"[data-testid='product']",
		".ProductTeaser",
		".Offers article",
		"article",
	}

	for _, sel := range selectors {
		err := chromedp.Run(ctx,
			chromedp.WaitVisible(sel, chromedp.ByQuery),
		)
		if err == nil {
			log.Printf("Willys strategy: Found offers using selector %q", sel)
			return nil
		}
	}

	return fmt.Errorf("timed out waiting for Willys offers to render at '%s'", url)
}
