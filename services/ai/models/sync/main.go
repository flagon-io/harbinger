// Command sync compares the providers' own lists of models with the model registry, for the weekly check
// (.github/workflows/models.yml): models a provider lists that the registry doesn't know, the registry's models a
// provider no longer lists, and deprecated ones retiring soon. It writes what it found as the issue's body, in
// Markdown, on stdout: nothing when there's nothing to do. A provider whose key isn't set is skipped, with a note.
//
// It reads each key only to call its provider, and never prints one.
package main

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/flagon-io/harbinger/services/ai/models"
)

// keys are the settings each provider's list is read with.
var keys = map[string]string{"anthropic": "ANTHROPIC_API_KEY", "openai-compatible": "AI_API_KEY"}

func main() {
	window := flag.Duration("window", 60*24*time.Hour, "how far ahead a retirement is reported")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := run(ctx, os.Stdout, models.Official(), os.Getenv, time.Now().UTC(), *window); err != nil {
		cancel()
		log.Fatal(err) //nolint:gocritic // cancel has run
	}
}

func run(ctx context.Context, out io.Writer, registry *models.Registry, getenv func(string) string, today time.Time,
	window time.Duration,
) error {
	var drifts []models.Drift
	for _, provider := range registry.Providers() {
		url := registry.ListURL(provider)
		if url == "" {
			continue // each installation's own server: nothing to compare with here
		}
		setting := keys[provider]
		key := getenv(setting)
		if key == "" {
			fmt.Fprintf(os.Stderr, "skipping %s: %s is not set\n", provider, setting)
			continue
		}
		listed, err := list(ctx, provider, url, key)
		if err != nil {
			return fmt.Errorf("listing %s's models: %w", provider, err)
		}
		if d := registry.Drift(provider, listed, today, window); !d.Empty() {
			drifts = append(drifts, d)
		}
	}
	if len(drifts) == 0 {
		return nil
	}
	_, err := io.WriteString(out, body(drifts, today))
	return err
}

// list is the IDs of the models provider lists at url.
func list(ctx context.Context, provider, url, key string) ([]string, error) {
	if provider == "anthropic" {
		client := anthropic.NewClient(option.WithAPIKey(key), option.WithBaseURL(strings.TrimSuffix(url, "/v1/models")))
		var ids []string
		pages := client.Models.ListAutoPaging(ctx, anthropic.ModelListParams{Limit: anthropic.Int(1000)})
		for pages.Next() {
			ids = append(ids, pages.Current().ID)
		}
		if err := pages.Err(); err != nil {
			// The status alone: the provider's message isn't ours to repeat.
			if apiErr, ok := errors.AsType[*anthropic.Error](err); ok {
				return nil, fmt.Errorf("status %d", apiErr.StatusCode)
			}
			return nil, errors.New("the request failed")
		}
		return ids, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("the request failed")
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	var page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.UnmarshalRead(io.LimitReader(res.Body, 4<<20), &page); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(page.Data))
	for _, m := range page.Data {
		ids = append(ids, m.ID)
	}
	return ids, nil
}

// body is the issue's body: each provider's drift, and the file to edit.
func body(drifts []models.Drift, today time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The providers' lists of models differ from the model registry, as of %s.\n",
		today.Format(time.DateOnly))
	for _, d := range drifts {
		fmt.Fprintf(&b, "\n## %s\n\nEdit `%s`.\n", d.Provider, models.FileOf(d.Provider))
		if len(d.New) > 0 {
			b.WriteString("\nListed by the provider, not in the registry: add each to `models` with its roles, " +
				"capabilities, prices and limits, or to `ignored` if we don't offer it.\n\n")
			for _, id := range d.New {
				fmt.Fprintf(&b, "- `%s`\n", id)
			}
		}
		if len(d.Unlisted) > 0 {
			b.WriteString("\nIn the registry, no longer listed by the provider: check its deprecation notices, " +
				"then mark each `deprecated` with its `retires_on`, or `retired`.\n\n")
			for _, m := range d.Unlisted {
				fmt.Fprintf(&b, "- `%s` (%s, %s)\n", m.ID, m.Name, m.Status)
			}
		}
		if len(d.Retiring) > 0 {
			b.WriteString("\nDeprecated, retiring soon: make sure no role default or configured setting names " +
				"it, then mark it `retired` once its date passes.\n\n")
			for _, m := range d.Retiring {
				fmt.Fprintf(&b, "- `%s` (%s) retires on %s\n", m.ID, m.Name, cmp.Or(m.RetiresOn, "an unknown date"))
			}
		}
	}
	b.WriteString("\nOpened, and kept up to date, by the weekly models workflow (`.github/workflows/models.yml`). " +
		"Close it once the registry matches; docs/engineering/assistant.md#keeping-models-current says how.\n")
	return b.String()
}
