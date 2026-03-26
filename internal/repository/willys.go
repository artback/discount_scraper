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
	return headless.FetchRenderedContent(ctx, url, WillysOfferWaitStrategy, "main")
}

// WillysOfferWaitStrategy waits for Willys offers to load.
func WillysOfferWaitStrategy(ctx context.Context, url string) error {
	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Evaluate(`Object.defineProperty(navigator, 'webdriver', {get: () => false, configurable: true});`, nil),
	)
	if err != nil {
		return fmt.Errorf("could not navigate to Willys page '%s': %w", url, err)
	}

	// Wait for product cards to render
	err = chromedp.Run(ctx,
		chromedp.WaitVisible(`[data-testid="product"]`, chromedp.ByQuery),
	)
	if err != nil {
		return fmt.Errorf("timed out waiting for Willys offers at '%s': %w", url, err)
	}

	// Scroll to load more products (lazy loading)
	chromedp.Run(ctx,
		chromedp.Evaluate(`window.scrollTo(0, document.body.scrollHeight)`, nil),
		chromedp.Sleep(2e9), // 2 seconds
	)

	log.Printf("Willys strategy: Found offers at %s", url)
	return nil
}
