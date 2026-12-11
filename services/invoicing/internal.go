package invoicing

import (
	"net/http"

	"github.com/flagon-io/harbinger/internal/events"
)

// Internal is the service's internal endpoints, for other services through its client (services/invoicing/client):
// its event log's feed, which webhooks and other followers read.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}
