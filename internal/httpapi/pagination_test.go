package httpapi

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

// numbers lists 1 to 7, a page at a time, filtered by parity: the shape of every paginated list.
func numbers(publicURL string) *http.ServeMux {
	mux := http.NewServeMux()
	api := New(mux, publicURL, testSites)
	type input struct {
		Page
		Parity string `query:"parity" enum:"odd,even,any" default:"any"`
	}
	type output struct {
		Link string `header:"Link"`
		Body []int  `nullable:"false" example:"[1,3]"`
	}
	huma.Register(api, op("list-numbers", http.MethodGet, "/numbers"),
		func(ctx context.Context, in *input) (*output, error) {
			after := 0
			if _, err := in.After(ctx, &after); err != nil {
				return nil, err
			}
			var rows []int
			for n := after + 1; n <= 7 && len(rows) < int(in.Fetch()); n++ {
				if in.Parity == "any" || (n%2 == 1) == (in.Parity == "odd") {
					rows = append(rows, n)
				}
			}
			rows, link, err := Paginate(ctx, in.Page, rows, func(n int) any { return n })
			return &output{Link: link, Body: rows}, err
		})
	return mux
}

// Link names the next page at the API's public URL, keeping the request's filters and limit; the last page has none.
// A cursor is refused (422) under other filters, as one made up is.
func TestPaginate(t *testing.T) {
	t.Parallel()
	h := numbers("https://api.example.test")
	var walked []int
	path := "/numbers?parity=odd&limit=2"
	var cursor string
	for path != "" {
		rec, _ := send(h, http.MethodGet, path, "")
		var page []int
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
		}
		walked = append(walked, page...)
		path = ""
		if link := rec.Header().Get("Link"); link != "" {
			next, ok := strings.CutPrefix(strings.TrimSuffix(link, `>; rel="next"`), "<https://api.example.test")
			if !ok || !strings.Contains(next, "parity=odd") || !strings.Contains(next, "limit=2") {
				t.Fatalf("Link %q", link)
			}
			path = next
			i := strings.Index(next, "cursor=")
			if i < 0 {
				t.Fatalf("Link %q has no cursor", link)
			}
			cursor, _, _ = strings.Cut(next[i:], "&")
		}
	}
	if got, _ := json.Marshal(walked); string(got) != "[1,3,5,7]" {
		t.Errorf("walked %s, want [1,3,5,7]", got)
	}

	for _, path := range []string{"/numbers?parity=even&" + cursor, "/numbers?cursor=bm9wZQ", "/numbers?limit=101"} {
		rec, e := send(h, http.MethodGet, path, "")
		if rec.Code != http.StatusUnprocessableEntity || len(e.Errors) != 1 {
			t.Errorf("GET %s: %d %s, want 422 naming the parameter", path, rec.Code, rec.Body)
		}
	}
}
