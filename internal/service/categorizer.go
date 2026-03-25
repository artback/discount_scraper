package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

// ProductClassification holds AI-generated metadata for a product.
type ProductClassification struct {
	Categories  []string `json:"categories"`
	DietaryTags []string `json:"dietary_tags"`
	Brand       string   `json:"brand"`
}

// Categorizer defines the interface for categorizing products.
type Categorizer interface {
	Categorize(ctx context.Context, products []string) (map[string]ProductClassification, error)
}

// AICategorizer implements Categorizer using Google Generative AI.
type AICategorizer struct {
	client *genai.Client
	model  *genai.GenerativeModel
}

// NewAICategorizer creates a new AICategorizer.
func NewAICategorizer(ctx context.Context, apiKey string) (*AICategorizer, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required for AICategorizer")
	}

	client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create genai client: %w", err)
	}

	model := client.GenerativeModel("gemini-2.5-flash-lite")
	model.ResponseMIMEType = "application/json"

	return &AICategorizer{
		client: client,
		model:  model,
	}, nil
}

// Close closes the underlying client.
func (c *AICategorizer) Close() {
	c.client.Close()
}

// Categorize classifies a list of products with categories, dietary tags, and brand.
func (c *AICategorizer) Categorize(ctx context.Context, products []string) (map[string]ProductClassification, error) {
	if len(products) == 0 {
		return nil, nil
	}

	batchSize := 50
	allClassifications := make(map[string]ProductClassification)

	for i := 0; i < len(products); i += batchSize {
		end := i + batchSize
		if end > len(products) {
			end = len(products)
		}

		batch := products[i:end]
		cls, err := c.classifyBatch(ctx, batch)
		if err != nil {
			log.Printf("Error classifying batch %d-%d: %v", i, end, err)
			continue
		}

		for k, v := range cls {
			allClassifications[k] = v
		}
	}

	return allClassifications, nil
}

func (c *AICategorizer) classifyBatch(ctx context.Context, products []string) (map[string]ProductClassification, error) {
	prompt := fmt.Sprintf(`You are a Swedish grocery product classifier. For each product, determine:

1. **categories**: Standard Swedish grocery categories. Use these: Frukt & Grönt, Mejeri, Kött, Fågel, Fisk, Chark, Skafferi, Dryck, Bröd & Kakor, Frys, Hem & Hushåll, Hälsa & Skönhet, Barn, Husdjur. A product can have multiple categories.

2. **dietary_tags**: Classify dietary suitability based on the product name and known brand information. Use these tags where applicable:
   - "vegan" — contains NO animal products at all (no meat, dairy, eggs, honey). Plant-based milks, tofu, vegetables, fruits, grains, plant-based meat alternatives (e.g., Oatly, Hälsans Kök, Anamma) are vegan.
   - "vegetarian" — contains no meat or fish but may contain dairy or eggs. All vegan products are also vegetarian.
   - "laktosfri" — lactose-free (including all plant-based products and specifically labeled lactose-free dairy)
   - "glutenfri" — gluten-free (fruits, vegetables, rice, potatoes, meat, fish, dairy are naturally gluten-free)

   IMPORTANT RULES for dietary tags:
   - Meat (kött, fläsk, nöt, kyckling, bacon, korv, skinka, köttbullar, färs), fish (fisk, lax, räkor, tonfisk, sill), and poultry products are NEVER vegan or vegetarian.
   - Dairy products (mjölk, ost, grädde, smör, yoghurt, kvarg, créme fraîche) from animals are vegetarian but NOT vegan.
   - Plant-based alternatives (havremjölk, sojamjölk, växtbaserad, Oatly, Alpro) ARE vegan.
   - Known vegan brands: Oatly, Anamma, Hälsans Kök, Astrid och Aporna, Quorn (most products).
   - Eggs (ägg) are vegetarian but NOT vegan.
   - If uncertain, do NOT add vegan/vegetarian tags — only tag when confident.

3. **brand**: Extract the brand name if identifiable from the product name. Common Swedish grocery brands include: ICA, Garant, Eldorado, Felix, Scan, Arla, Oatly, Barilla, Panzani, Findus, Gorton's, Abba, Kalles, Fazer, Pågen. If no brand is identifiable, use an empty string "".

Return ONLY a JSON object where keys are product names and values are objects with "categories", "dietary_tags", and "brand" fields.
Do not include markdown formatting.

Products:
%s`, strings.Join(products, "\n"))

	resp, err := c.model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("failed to generate content: %w", err)
	}

	if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
		return nil, fmt.Errorf("no content generated")
	}

	var result map[string]ProductClassification
	for _, part := range resp.Candidates[0].Content.Parts {
		if txt, ok := part.(genai.Text); ok {
			cleanTxt := strings.TrimSpace(string(txt))
			cleanTxt = strings.TrimPrefix(cleanTxt, "```json")
			cleanTxt = strings.TrimPrefix(cleanTxt, "```")
			cleanTxt = strings.TrimSuffix(cleanTxt, "```")

			if err := json.Unmarshal([]byte(cleanTxt), &result); err != nil {
				return nil, fmt.Errorf("failed to unmarshal JSON response: %w. Response: %s", err, cleanTxt)
			}
			break
		}
	}

	return result, nil
}
