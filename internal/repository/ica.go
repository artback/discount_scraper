package repository

import (
	"context"
	"fmt"
	"github.com/chromedp/chromedp"
	"grocery_scraper/pkg/headless"
	"io"
	"log"
	"net/http"
	"strconv"
)

const (
	ICA_OFFER_CARD_SELECTOR       = "article"
	ICA_LIST_LENGTH_ATTR          = "data-promotion-list-length"
	ICA_OFFERS_CONTAINER_SELECTOR = ".offers__container"
)

// ICARepository fetches rendered HTML from ICA store pages.
type ICARepository struct {
	Client *http.Client
}

// NewICARepository creates and returns a new ICA repository instance.
func NewICARepository() *ICARepository {
	return &ICARepository{
		Client: &http.Client{},
	}
}

func (r *ICARepository) Fetch(ctx context.Context, url string) (io.Reader, error) {
	return headless.FetchRenderedContent(ctx, url, ICAOfferWaitStrategy, ICA_OFFERS_CONTAINER_SELECTOR)
}

// ICAOfferWaitStrategy implements the specific logic for the ICA site.
func ICAOfferWaitStrategy(ctx context.Context, url string) error {
	var listLengthStr string

	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Evaluate(`Object.defineProperty(navigator, 'webdriver', {get: () => false, configurable: true});`, nil),
		chromedp.WaitVisible(ICA_OFFER_CARD_SELECTOR, chromedp.ByQuery),
		chromedp.AttributeValue(ICA_OFFER_CARD_SELECTOR, ICA_LIST_LENGTH_ATTR, &listLengthStr, nil),
	)

	if err != nil {
		return fmt.Errorf("could not navigate or read list length from '%s': %w", url, err)
	}

	listLength, err := strconv.Atoi(listLengthStr)
	if err != nil || listLength <= 0 {
		return fmt.Errorf("could not parse valid list length from attribute value '%s'", listLengthStr)
	}

	log.Printf("ICA strategy: Waiting for %d offers to render.", listLength)

	lastItemSelector := fmt.Sprintf("%s:nth-child(%d)", ICA_OFFER_CARD_SELECTOR, listLength)

	waitTask := chromedp.Tasks{
		chromedp.WaitVisible(lastItemSelector, chromedp.ByQuery),
	}

	if err = chromedp.Run(ctx, waitTask); err != nil {
		return fmt.Errorf("timed out waiting for the last offer (selector: %s): %w", lastItemSelector, err)
	}

	return nil
}
