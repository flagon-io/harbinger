package agreements

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/events"
	"github.com/flagon-io/harbinger/internal/tenancy"
	"github.com/flagon-io/harbinger/internal/typeid"
	agreementsclient "github.com/flagon-io/harbinger/services/agreements/client"
)

// Internal is the service's internal endpoints, for other services through its client (services/agreements/client),
// in process or over the private network: never on the public API. Its event log's feed, for followers; and Quotes
// makes the agreement a customer accepted here.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+agreementsclient.CreationsPath, s.creationsEndpoint)
	mux.HandleFunc("POST "+events.FeedPath, s.events.Feed)
	return mux
}

// creationsEndpoint makes an agreement in the workspace the call names, as the public create does: the same checks,
// the same history and occurrences, and the same answer to its ID sent again.
func (s *Service) creationsEndpoint(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Workspace typeid.WorkspaceID  `json:"workspace_id"`
		Agreement createAgreementBody `json:"agreement"`
	}
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 64<<10), &in); err != nil || in.Workspace.IsZero() ||
		in.Agreement.ID == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx := tenancy.WithTenant(r.Context(), in.Workspace.UUID())
	out, err := s.createAgreement(ctx, &createAgreementInput{Body: in.Agreement})
	var refused huma.StatusError
	switch {
	case errors.As(err, &refused):
		w.WriteHeader(refused.GetStatus())
	case err != nil:
		slog.ErrorContext(ctx, "making an agreement", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(out.Status)
		_ = json.MarshalWrite(w, agreementsclient.Made{ID: out.Body.ID})
	}
}
