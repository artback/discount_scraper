package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	LIDL_FLYER_API      = "https://endpoints.leaflets.schwarz/v4/flyer"
	LIDL_REKLAMBLAD_URL = "https://www.lidl.se/c/reklamblad/s10018018"
)

type LidlRepository struct {
	Client *http.Client
}

func NewLidlRepository() *LidlRepository {
	return &LidlRepository{Client: &http.Client{}}
}

type LidlFlyerResponse struct {
	Flyer struct {
		Title          string `json:"title"`
		OfferStartDate string `json:"offerStartDate"`
		OfferEndDate   string `json:"offerEndDate"`
		Pages          []struct {
			ID       string `json:"id"`
			Number   int    `json:"number"`
			KeyWords string `json:"keyWords"`
			AltText  string `json:"altText"`
			Image    string `json:"image"`
		} `json:"pages"`
	} `json:"flyer"`
}

type PageData struct {
	PageNumber int    `json:"pageNumber"`
	Keywords   string `json:"keywords"`
	AltText    string `json:"altText"`
	ImageURL   string `json:"imageURL"`
}

type LidlFlyerOutput struct {
	Title     string     `json:"title"`
	StartDate string     `json:"startDate"`
	EndDate   string     `json:"endDate"`
	Pages     []PageData `json:"pages"`
}

// Fetch discovers all current Lidl flyers, filters to only those active today,
// and returns combined page data from all active flyers.
func (r *LidlRepository) Fetch(ctx context.Context, url string) (io.Reader, error) {
	flyerIDs, err := r.discoverAllFlyers(ctx)
	if err != nil {
		return nil, fmt.Errorf("could not discover Lidl flyers: %w", err)
	}

	today := time.Now().Format("2006-01-02")
	var allPages []PageData
	var activeTitle string
	var activeStart, activeEnd string

	for _, id := range flyerIDs {
		flyerData, err := r.fetchFlyer(ctx, id)
		if err != nil {
			log.Printf("Lidl: Warning: failed to fetch flyer %s: %v", id, err)
			continue
		}

		// Check if this flyer is currently active
		if flyerData.Flyer.OfferEndDate < today {
			log.Printf("Lidl: Skipping expired flyer '%s' (ended %s)", flyerData.Flyer.Title, flyerData.Flyer.OfferEndDate)
			continue
		}
		if flyerData.Flyer.OfferStartDate > today {
			log.Printf("Lidl: Skipping future flyer '%s' (starts %s)", flyerData.Flyer.Title, flyerData.Flyer.OfferStartDate)
			continue
		}

		log.Printf("Lidl: Active flyer '%s' (%s to %s) — %d pages",
			flyerData.Flyer.Title, flyerData.Flyer.OfferStartDate, flyerData.Flyer.OfferEndDate, len(flyerData.Flyer.Pages))

		// Use the first active flyer's dates as the validity period
		if activeTitle == "" {
			activeTitle = flyerData.Flyer.Title
			activeStart = flyerData.Flyer.OfferStartDate
			activeEnd = flyerData.Flyer.OfferEndDate
		} else {
			activeTitle += " + " + flyerData.Flyer.Title
			// Expand the date range to cover all active flyers
			if flyerData.Flyer.OfferStartDate < activeStart {
				activeStart = flyerData.Flyer.OfferStartDate
			}
			if flyerData.Flyer.OfferEndDate > activeEnd {
				activeEnd = flyerData.Flyer.OfferEndDate
			}
		}

		for _, p := range flyerData.Flyer.Pages {
			if p.KeyWords == "" && p.AltText == "" {
				continue
			}
			allPages = append(allPages, PageData{
				PageNumber: p.Number,
				Keywords:   p.KeyWords,
				AltText:    p.AltText,
				ImageURL:   p.Image,
			})
		}
	}

	if len(allPages) == 0 {
		return nil, fmt.Errorf("no active Lidl flyers found for today (%s)", today)
	}

	output := LidlFlyerOutput{
		Title:     activeTitle,
		StartDate: activeStart,
		EndDate:   activeEnd,
		Pages:     allPages,
	}

	jsonBytes, err := json.Marshal(output)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal page data: %w", err)
	}

	log.Printf("Lidl: Total %d pages from active flyers '%s'", len(allPages), activeTitle)
	return strings.NewReader(string(jsonBytes)), nil
}

// fetchFlyer fetches a single flyer by identifier from the API.
func (r *LidlRepository) fetchFlyer(ctx context.Context, flyerID string) (*LidlFlyerResponse, error) {
	apiURL := fmt.Sprintf("%s?flyer_identifier=%s&region_id=0&region_code=0", LIDL_FLYER_API, flyerID)

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")

	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	var flyerResp LidlFlyerResponse
	if err := json.NewDecoder(resp.Body).Decode(&flyerResp); err != nil {
		return nil, err
	}

	return &flyerResp, nil
}

// discoverAllFlyers fetches the reklamblad page and extracts all flyer identifiers.
func (r *LidlRepository) discoverAllFlyers(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", LIDL_REKLAMBLAD_URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "sv-SE,sv;q=0.9,en;q=0.8")

	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	body := string(bodyBytes)

	// Find all flyer identifiers — only "erbjudanden" flyers (food offers), skip mittgången etc.
	flyerPattern := regexp.MustCompile(`/l/sv/reklamblad/(gaeller-[^/"]+)/`)
	matches := flyerPattern.FindAllStringSubmatch(body, -1)

	seen := make(map[string]bool)
	var ids []string
	for _, m := range matches {
		id := m[1]
		if seen[id] {
			continue
		}
		// Only include food offer flyers (contain "erbjudanden"), skip mittgången/other
		if !strings.Contains(id, "erbjudanden") {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}

	if len(ids) == 0 {
		return nil, fmt.Errorf("no erbjudanden flyer links found on reklamblad page")
	}

	log.Printf("Lidl: Discovered %d erbjudanden flyer(s)", len(ids))
	return ids, nil
}
