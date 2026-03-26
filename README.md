# Grocery Discount Scraper (Go + headless Chrome + PostgreSQL)

A Go service that scrapes weekly promotions from **ICA**, **Willys**, and **Lidl** stores, normalizes offer data, calculates discount percentages, classifies products with AI-powered dietary tagging (vegan/vegetarian), and persists historical results to PostgreSQL for price tracking and cross-store comparison.

## Features

- **Multi-chain scraping**: ICA, Willys, and Lidl store support with chain-specific parsers
- **AI-powered classification**: Product categorization, brand extraction, and dietary tagging (vegan, vegetarian, laktosfri, glutenfri) via Google Gemini
- **Historical price tracking**: Offers are stored per-week, enabling price history lookups
- **Product comparison**: Compare similar products across stores and brands (e.g., Barilla vs ICA brand pasta)
- Headless, deterministic scraping of dynamic pages using Chrome DevTools
- Site-specific wait strategies to avoid race conditions with dynamic content
- Normalization of offer text into structured fields (single price, multi-buy, percent-off)
- Discount percentage calculation based on extracted data
- Concurrent scraping of multiple stores
- Persistence via GORM with automatic migrations
- Dockerized PostgreSQL for local development
- Web UI with search, dietary filters, price history, and product comparison views

## Architecture at a glance

- **Fetching**: Headless browser navigates to each store's offers page and waits until all items are rendered. Each chain (ICA, Willys, Lidl) has its own wait strategy.
- **Parsing**: Raw HTML is parsed into a lightweight intermediate structure by chain-specific parsers.
- **Transformation**: Deals are normalized and a discount percentage is computed.
- **Classification**: AI categorizes products into grocery categories, extracts brands, and tags dietary suitability (vegan/vegetarian/laktosfri/glutenfri).
- **Persistence**: Structured offers are upserted into PostgreSQL with week-based uniqueness for historical tracking.
- **API**: HTTP server exposes current offers, historical data, and product comparison as JSON.
- **Frontend**: Single-page web UI with tabbed views for offers, price history, and product comparison.

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/` | Web UI |
| `GET` | `/api/offers` | All currently active offers |
| `GET` | `/api/offers/history?name=X` | Historical offers for a product (partial match) |
| `GET` | `/api/offers/compare?q=X` | Similar products for price comparison |

## Prerequisites

- Go 1.25.3+
- Docker and Docker Compose (for PostgreSQL)
- Google Chrome or Chromium installed on the machine
- (Optional) Google Gemini API key for AI-powered classification

## Quick start

1.  Clone the repository

    ```bash
    git clone <YOUR_REPO_URL>
    cd <YOUR_PROJECT_DIR>
    ```

2.  Start PostgreSQL with Docker Compose

    ```bash
    docker compose up -d db
    ```

3.  Configure the application

    ```bash
    cp config.yaml.example config.yaml
    ```

    Update `config.yaml` with your database credentials and stores. Each store needs a `chain` field (`ica`, `willys`, or `lidl`):

    ```yaml
    stores:
      - name: "Maxi ICA Stormarknad Kalmar"
        url_slug: "maxi-ica-stormarknad-kalmar-1004348"
        chain: "ica"
      - name: "Willys Kalmar"
        url_slug: "willys-kalmar"
        chain: "willys"
      - name: "Lidl Kalmar"
        url_slug: ""
        chain: "lidl"
    ```

4.  (Optional) Set the AI API key for product classification

    ```bash
    export APP_AI_API_KEY="your-gemini-api-key"
    ```

5.  Run the scraper

    ```bash
    go run ./cmd/parser
    ```

6.  Run the API server

    ```bash
    go run ./cmd/api
    ```

    The API server will be available at `http://localhost:8080`.

## Configuration

- **Database connection**: Configured in `config.yaml` or via `APP_DB_HOST`, `APP_DB_PORT`, `APP_DB_USER`, `APP_DB_PASSWORD`, `APP_DB_NAME` environment variables.
- **Target stores**: Defined in `config.yaml` with `name`, `url_slug`, and `chain` fields.
- **AI classification**: Set `APP_AI_API_KEY` for dietary tagging and brand extraction. Without it, categorization is skipped gracefully.
- **Timeouts**: The headless browser uses sensible defaults (45s). Adjust in `pkg/headless/fetch.go` if needed.

## Dietary Tagging

When an AI API key is configured, the service automatically classifies products:

- **Vegan**: Products containing no animal products (plant-based milks, tofu, vegetables, etc.)
- **Vegetarian**: Products containing no meat/fish (includes dairy and eggs)
- **Laktosfri**: Lactose-free products
- **Glutenfri**: Gluten-free products

Known vegan brands (Oatly, Anamma, Hälsans Kök, etc.) are recognized automatically.

## Working with the database

- Verify the container is running: `docker ps`
- Connect with: Host `localhost`, Port `5432`, Database `offers_db`
- Tables are created/migrated automatically on startup
- Historical data is preserved with week-based uniqueness (same product, same store, different weeks = separate records)

## Common tasks

```bash
# Run the scraper
go run ./cmd/parser

# Run the API server
go run ./cmd/api

# Run tests
go test ./...

# Lint (optional)
golangci-lint run
```

## Troubleshooting

- **Chrome/Chromium not found**: Ensure Google Chrome or Chromium is installed and on PATH.
- **Database connection refused**: Ensure Docker is running and `docker compose up -d db` succeeded.
- **Willys/Lidl scraping fails**: These sites may update their HTML structure. Check and update CSS selectors in `internal/parser/willys.go` and `internal/parser/lidl.go`.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## Disclaimer

Use this project responsibly and in compliance with the target website's terms of use.
