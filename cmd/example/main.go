// Command example shows a market overview and the details of one scrip.
//
//	go run ./cmd/example -symbol NABIL
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"text/tabwriter"
	"time"

	"github.com/prashunchitkr/nepse-go/pkg/nepse"
)

func main() {
	symbol := flag.String("symbol", "NABIL", "scrip to show details for")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, err := nepse.NewClient()
	if err != nil {
		log.Fatal(err)
	}

	steps := []func(context.Context, *nepse.Client) error{
		printMarketStatus,
		printIndices,
		printSummary,
		printTopMovers,
		func(ctx context.Context, c *nepse.Client) error { return printScrip(ctx, c, *symbol) },
	}
	for _, step := range steps {
		if err := step(ctx, client); err != nil {
			log.Fatal(err)
		}
		fmt.Println()
	}
}

func printMarketStatus(ctx context.Context, c *nepse.Client) error {
	status, err := c.GetMarketStatus(ctx)
	if err != nil {
		return fmt.Errorf("market status: %w", err)
	}

	state := "closed"
	if status.IsOpen() {
		state = "open"
	}
	fmt.Printf("Market is %s (as of %s)\n", state, status.AsOf)
	return nil
}

func printIndices(ctx context.Context, c *nepse.Client) error {
	indices, err := c.GetNepseIndex(ctx)
	if err != nil {
		return fmt.Errorf("indices: %w", err)
	}

	fmt.Println("Indices")
	w := newTable()
	for _, idx := range indices {
		fmt.Fprintf(w, "  %s\t%.2f\t%+.2f%%\n", idx.Index, idx.CurrentValue, idx.PerChange)
	}
	return w.Flush()
}

func printSummary(ctx context.Context, c *nepse.Client) error {
	s, err := c.GetMarketSummary(ctx)
	if err != nil {
		return fmt.Errorf("market summary: %w", err)
	}

	fmt.Println("Summary")
	w := newTable()
	fmt.Fprintf(w, "  Turnover\tRs %.2f crore\n", s.TotalTurnover/1e7)
	fmt.Fprintf(w, "  Traded shares\t%d\n", s.TotalTradedShares)
	fmt.Fprintf(w, "  Transactions\t%d\n", s.TotalTransactions)
	fmt.Fprintf(w, "  Scrips traded\t%d\n", s.TotalScripsTraded)
	return w.Flush()
}

func printTopMovers(ctx context.Context, c *nepse.Client) error {
	gainers, err := c.GetTopGainers(ctx)
	if err != nil {
		return fmt.Errorf("top gainers: %w", err)
	}
	losers, err := c.GetTopLosers(ctx)
	if err != nil {
		return fmt.Errorf("top losers: %w", err)
	}

	const n = 5
	fmt.Println("Top gainers")
	if err := printMovers(gainers[:min(n, len(gainers))]); err != nil {
		return err
	}
	fmt.Println("\nTop losers")
	return printMovers(losers[:min(n, len(losers))])
}

func printMovers(movers []*nepse.TopMover) error {
	w := newTable()
	for _, m := range movers {
		fmt.Fprintf(w, "  %s\t%.2f\t%+.2f%%\n", m.Symbol, m.LastTradedPrice, m.PercentageChange)
	}
	return w.Flush()
}

func printScrip(ctx context.Context, c *nepse.Client, symbol string) error {
	d, err := c.GetSecurityBySymbol(ctx, symbol)
	if err != nil {
		return fmt.Errorf("security %s: %w", symbol, err)
	}

	t := d.Trade
	fmt.Printf("%s: %s (%s)\n", d.Info.Symbol, d.Info.SecurityName, d.Info.Sector)
	w := newTable()
	fmt.Fprintf(w, "  Last traded\t%.2f\t(previous close %.2f)\n", t.LastTradedPrice, t.PreviousClose)
	fmt.Fprintf(w, "  Open / high / low\t%.2f / %.2f / %.2f\n", t.OpenPrice, t.HighPrice, t.LowPrice)
	fmt.Fprintf(w, "  52-week range\t%.2f - %.2f\n", t.FiftyTwoWeekLow, t.FiftyTwoWeekHigh)
	fmt.Fprintf(w, "  Volume\t%d shares in %d trades\n", t.TotalTradeQuantity, t.TotalTrades)
	fmt.Fprintf(w, "  Updated\t%s\n", t.LastUpdatedDateTime)
	return w.Flush()
}

func newTable() *tabwriter.Writer {
	return tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
}
