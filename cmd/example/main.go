package main

import (
	"context"
	"log"

	"github.com/prashunchitkr/nepse-go/pkg/nepse"
)

func main() {
	ctx := context.Background()

	client, err := nepse.NewClient()
	if err != nil {
		log.Fatalln("error initializing client:", err)
	}

	indices, err := client.GetNepseIndex(ctx)
	if err != nil {
		log.Fatalln("error getting indices:", err)
	}
	for _, index := range indices {
		log.Printf("%s: %.2f", index.Index, index.CurrentValue)
	}

	securities, err := client.GetSecurities(ctx, true)
	if err != nil {
		log.Fatalln("error getting securities:", err)
	}
	log.Printf("%d listed securities", len(securities))

	price, err := client.GetLivePrice(ctx, "NABIL")
	if err != nil {
		log.Fatalln("error getting live price:", err)
	}
	log.Printf("%s: LTP %.2f (%+.2f%%) as of %s",
		price.Symbol, price.LastTradedPrice, price.PercentageChange, price.LastUpdatedDateTime)
}
