// Package main classification: an API for retrieving scraped data.
//
// Terms Of Service:
//
// there are no TOS at this moment, use at your own risk we take no responsibility
//
//	Schemes: http
//	Host: localhost:8080
//	BasePath: /
//	Version: 2.0.0
//	License: MIT http://opensource.org/licenses/MIT
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
// swagger:meta
package main

import (
	"context"
	"encoding/json"
	"grocery_scraper/internal/config"
	"grocery_scraper/internal/repository"
	"log"
	"net/http"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// initDatabase establishes a connection and initializes the repository.
func initDatabase(dsn string) repository.OfferRepository {
	var offerRepo repository.OfferRepository
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Fatal Error: Could not connect to the database: %v", err)
	}
	log.Println("Successfully connected to PostgreSQL for API server.")

	offerRepo = repository.NewPostgresOfferRepository(db)

	if err := offerRepo.Init(context.Background()); err != nil {
		log.Fatalf("Fatal Error: Database migration failed: %v", err)
	}
	return offerRepo
}

type OfferApi struct {
	offerRepository repository.OfferRepository
}

// swagger:operation GET /api/offers offers listOffers
//
// Returns a list of currently active offers.
//
// ---
// tags:
// - offers
// produces:
// - application/json
// responses:
//
//	'200':
//	  description: An array of offers
//	  schema:
//	    type: array
//	    items:
//	      $ref: "#/definitions/Offer"
func (o OfferApi) offersHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	offers, err := o.offerRepository.GetAllOffers(ctx)
	if err != nil {
		http.Error(w, "Could not retrieve data from the database", http.StatusInternalServerError)
		log.Printf("Error fetching offers: %v", err)
		return
	}

	if err := json.NewEncoder(w).Encode(offers); err != nil {
		http.Error(w, "Could not send JSON data", http.StatusInternalServerError)
		log.Printf("Error encoding JSON: %v", err)
	}
}

// swagger:operation GET /api/offers/history offers getOfferHistory
//
// Returns historical offers for a product.
//
// ---
// tags:
// - offers
// parameters:
// - name: name
//   in: query
//   description: Product name to search for (partial match)
//   required: true
//   type: string
// produces:
// - application/json
// responses:
//
//	'200':
//	  description: An array of historical offers
//	  schema:
//	    type: array
//	    items:
//	      $ref: "#/definitions/Offer"
func (o OfferApi) historyHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	productName := r.URL.Query().Get("name")
	if productName == "" {
		http.Error(w, `{"error": "query parameter 'name' is required"}`, http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	offers, err := o.offerRepository.GetOfferHistory(ctx, productName)
	if err != nil {
		http.Error(w, "Could not retrieve historical data", http.StatusInternalServerError)
		log.Printf("Error fetching history: %v", err)
		return
	}

	if err := json.NewEncoder(w).Encode(offers); err != nil {
		http.Error(w, "Could not send JSON data", http.StatusInternalServerError)
		log.Printf("Error encoding JSON: %v", err)
	}
}

// swagger:operation GET /api/offers/compare offers compareOffers
//
// Returns similar products for comparison across stores and brands.
//
// ---
// tags:
// - offers
// parameters:
// - name: q
//   in: query
//   description: Search query for similar products (e.g., "pasta", "mjölk")
//   required: true
//   type: string
// produces:
// - application/json
// responses:
//
//	'200':
//	  description: An array of similar offers grouped for comparison
//	  schema:
//	    type: array
//	    items:
//	      $ref: "#/definitions/Offer"
func (o OfferApi) compareHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	query := r.URL.Query().Get("q")
	if query == "" {
		http.Error(w, `{"error": "query parameter 'q' is required"}`, http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	offers, err := o.offerRepository.FindSimilarOffers(ctx, query)
	if err != nil {
		http.Error(w, "Could not find similar products", http.StatusInternalServerError)
		log.Printf("Error finding similar offers: %v", err)
		return
	}

	if err := json.NewEncoder(w).Encode(offers); err != nil {
		http.Error(w, "Could not send JSON data", http.StatusInternalServerError)
		log.Printf("Error encoding JSON: %v", err)
	}
}

// indexHandler serves the main page for any non-API route (SPA catch-all).
func indexHandler(w http.ResponseWriter, r *http.Request) {
	// Serve static files from web/ if they exist, otherwise serve index.html
	if r.URL.Path != "/" && r.URL.Path != "" {
		// Don't interfere with /api routes
		if len(r.URL.Path) > 4 && r.URL.Path[:4] == "/api" {
			http.NotFound(w, r)
			return
		}
	}
	http.ServeFile(w, r, "web/index.html")
}

func main() {
	ctx := context.Background()
	const port = "8080"
	conf := config.Init()

	database := initDatabase(conf.DBConn)
	api := OfferApi{database}

	http.HandleFunc("/", indexHandler)
	http.HandleFunc("/api/offers", api.offersHandler)
	http.HandleFunc("/api/offers/history", api.historyHandler)
	http.HandleFunc("/api/offers/compare", api.compareHandler)

	count, err := database.CountOffers(ctx)
	if err != nil {
		log.Fatalf("Error counting offers: %v", err)
	}
	log.Printf("Serving %d offers", count)
	log.Printf("API endpoints: /api/offers, /api/offers/history?name=X, /api/offers/compare?q=X")
	log.Printf("Server starting on http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
