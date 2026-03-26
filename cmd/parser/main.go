package main

import (
	"context"
	"fmt"
	"grocery_scraper/internal/config"
	"grocery_scraper/internal/parser"
	"grocery_scraper/internal/repository"
	"grocery_scraper/internal/service"
	"log"

	"golang.org/x/sync/errgroup"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	// 1. Load configuration
	appConfig := config.Init()
	dsn := appConfig.DBConn
	targetStores := appConfig.Stores

	if len(targetStores) == 0 {
		log.Fatal("No target stores configured. Please add stores to config.yaml or check defaults.")
	}

	// 2. Database Connection (using GORM)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		PrepareStmt: true,
	})
	if err != nil {
		log.Fatalf("Error connecting to database with GORM using DSN '%s': %v", dsn, err)
	}
	log.Println("Successfully connected to PostgreSQL using GORM!")

	// 3. Dependency Injection: Initialize components
	offerRepo := repository.NewPostgresOfferRepository(db)

	// 4. Database Migration
	ctx := context.Background()
	if err := offerRepo.Init(ctx); err != nil {
		log.Fatalf("Failed to run database auto-migration: %v", err)
	}
	log.Println("Database structure verified/migrated successfully.")

	// Initialize AI Categorizer
	var categorizer service.Categorizer
	if appConfig.AIAPIKey != "" {
		var err error
		categorizer, err = service.NewAICategorizer(ctx, appConfig.AIAPIKey)
		if err != nil {
			log.Printf("Warning: Failed to initialize AI Categorizer: %v. Categorization will be skipped.", err)
		} else {
			log.Println("AI Categorizer initialized successfully.")
			if aiCat, ok := categorizer.(*service.AICategorizer); ok {
				defer aiCat.Close()
			}
		}
	} else {
		log.Println("No AI API key provided. Categorization will be skipped.")
	}

	// 5. Register fetchers and parsers for each store chain
	fetchers := map[string]service.Fetcher{
		"ica":    repository.NewICARepository(),
		"willys": repository.NewWillysRepository(),
		"lidl":   repository.NewLidlRepository(),
	}

	parsers := map[string]parser.OfferParser{
		"ica":    parser.NewICAParser(),
		"willys": parser.NewWillysParser(),
		"lidl":   parser.NewLidlParser(),
	}

	offerService := service.NewOfferService(fetchers, parsers, categorizer)

	// Log which chains are configured
	chainCounts := make(map[string]int)
	for _, store := range targetStores {
		chainCounts[store.Chain]++
	}
	for chain, count := range chainCounts {
		log.Printf("Registered %d %s store(s)", count, chain)
	}

	// 6. Execution Loop: Scrape and Save in parallel
	// Use a plain errgroup (not WithContext) so one store's failure doesn't cancel others.
	var g errgroup.Group

	for _, store := range targetStores {
		g.Go(func() error {
			log.Printf("Starting scrape for: %s (%s)", store.Name, store.Chain)

			offers, err := offerService.GetStoreOffers(ctx, store)
			if err != nil {
				log.Printf("Warning: error scraping %s: %v", store.Name, err)
				return nil // don't fail the group
			}

			log.Printf("Successfully processed %d offers from %s. Starting insertion...", len(offers), store.Name)
			insertedOrUpdatedCount, err := offerRepo.InsertOffers(ctx, offers)
			if err != nil {
				log.Printf("Warning: error inserting offers for %s: %v", store.Name, err)
				return nil
			}

			log.Printf("Successfully inserted/updated %d offers from %s", insertedOrUpdatedCount, store.Name)
			return nil
		})
	}

	// 7. Wait for all goroutines to complete.
	g.Wait()

	// 8. Final Output
	totalCount, err := offerRepo.CountOffers(ctx)
	if err != nil {
		log.Printf("Warning: Could not get final offer count from DB: %v", err)
	}

	fmt.Printf("\n--- SCRAPE AND PERSISTENCE COMPLETE (via GORM) ---\n")
	fmt.Printf("Successfully scraped and saved/updated a total of %d offers to PostgreSQL.\n", totalCount)
}
