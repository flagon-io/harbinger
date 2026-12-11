package places

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/geo"
	"github.com/flagon-io/harbinger/internal/typeid"
	placesclient "github.com/flagon-io/harbinger/services/places/client"
	"github.com/flagon-io/harbinger/services/places/internal/store"
)

// Internal is the service's internal handler, for other services through its client.
func (s *Service) Internal() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+placesclient.ResolutionsPath, s.resolutionEndpoint)
	mux.HandleFunc("POST "+placesclient.LookupsPath, s.lookupEndpoint)
	mux.HandleFunc("POST "+placesclient.SearchesPath, s.searchEndpoint)
	return mux
}

func clientAddress(r store.PlacesAddress) placesclient.Address {
	a := enteredOf(r)
	out := placesclient.Address{ID: typeid.AddressID(r.ID), Validation: r.Validation,
		Entered: placesclient.Entered{Country: a.Country, Lines: a.Lines, Unit: a.Unit,
			DependentLocality: a.DependentLocality, Locality: a.Locality, Region: a.Region, PostalCode: a.PostalCode,
			SortingCode: a.SortingCode}}
	if r.Latitude != nil && r.Longitude != nil && r.Precision != nil {
		out.Point = &geo.Point{Latitude: *r.Latitude, Longitude: *r.Longitude}
		out.Precision, out.Source = geo.Precision(*r.Precision), deref(r.Source)
		out.PinRadius = geo.PinRadius(out.Precision)
	}
	out.Zone = deref(r.Zone)
	out.GeocodedAt = ts(r.GeocodedAt)
	return out
}

func (s *Service) resolutionEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in placesclient.Resolution
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	a := geo.Normalize(geo.Address{Country: in.Address.Country, Lines: in.Address.Lines, Unit: in.Address.Unit,
		DependentLocality: in.Address.DependentLocality, Locality: in.Address.Locality, Region: in.Address.Region,
		PostalCode: in.Address.PostalCode, SortingCode: in.Address.SortingCode})
	if checkEntered(a, "address") != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	var by *uuid.UUID
	if in.By != nil {
		by = new(in.By.UUID())
	}
	row, _, err := s.resolve(ctx, in.Workspace.UUID(), nil, a, by)
	answer(w, r, clientAddress(row), err)
}

func (s *Service) lookupEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in placesclient.Lookup
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 16<<10), &in); err != nil || in.Workspace.IsZero() ||
		len(in.IDs) > placesclient.MaxLookup {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	found := placesclient.Found{Addresses: []placesclient.Address{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		rows, err := store.New(tx).LookupAddresses(ctx, typeid.UUIDs(in.IDs))
		for _, row := range rows {
			found.Addresses = append(found.Addresses, clientAddress(row))
		}
		return err
	})
	answer(w, r, found, err)
}

func (s *Service) searchEndpoint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in placesclient.Search
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, 1<<20), &in); err != nil || in.Workspace.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var box geo.Box
	var test func(geo.Point) bool
	switch {
	case len(in.Area) > 0:
		area, err := geo.ParseArea(in.Area)
		if err != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		box, test = area.Bounds(), area.Contains
	case in.Near != nil && in.Near.Valid() && in.Metres > 0 && in.Metres <= 100000:
		at, metres := *in.Near, in.Metres
		box = geo.Around(at, metres)
		test = func(p geo.Point) bool { return geo.Distance(at, p) <= metres }
	default:
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	found := placesclient.Found{Addresses: []placesclient.Address{}}
	err := database.InTenant(ctx, s.pool, in.Workspace.UUID(), func(tx pgx.Tx) error {
		q := store.New(tx)
		params := store.ListAddressesParams{RowLimit: 500, MinLatitude: &box.MinLatitude, MaxLatitude: &box.MaxLatitude,
			MinLongitude: &box.MinLongitude, MaxLongitude: &box.MaxLongitude}
		for {
			rows, err := q.ListAddresses(ctx, params)
			if err != nil {
				return err
			}
			for _, row := range rows {
				if test(geo.Point{Latitude: *row.Latitude, Longitude: *row.Longitude}) {
					found.Addresses = append(found.Addresses, clientAddress(row))
					if len(found.Addresses) == placesclient.MaxLookup {
						return nil
					}
				}
			}
			if len(rows) < int(params.RowLimit) {
				return nil
			}
			params.After = &rows[len(rows)-1].ID
		}
	})
	answer(w, r, found, err)
}

func answer(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		if se, ok := errors.AsType[huma.StatusError](err); ok {
			w.WriteHeader(se.GetStatus())
			return
		}
		slog.ErrorContext(r.Context(), "answering a places call", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, v)
}
