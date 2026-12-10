package models

import (
	"slices"
	"time"
)

// Drift is how a provider's own list of models differs from the registry: what the scheduled check
// (.github/workflows/models.yml) reports, for someone to edit the provider's file (FileOf).
type Drift struct {
	Provider string
	// New are the models the provider lists that the registry neither offers nor ignores, by ID.
	New []string
	// Unlisted are the registry's models, not retired, that the provider no longer lists.
	Unlisted []Model
	// Retiring are the registry's deprecated models whose retirement is within the window, or past.
	Retiring []Model
}

// Empty reports there's nothing to do.
func (d Drift) Empty() bool { return len(d.New) == 0 && len(d.Unlisted) == 0 && len(d.Retiring) == 0 }

// Drift compares listed, the IDs the provider lists today, with the registry's models of provider. A deprecated
// model retiring before today plus window is reported, whether it's listed or not.
func (r *Registry) Drift(provider string, listed []string, today time.Time, window time.Duration) Drift {
	d := Drift{Provider: provider}
	for _, id := range listed {
		if _, ok := r.Lookup(Ref{Provider: provider, ID: id}); !ok && !slices.Contains(r.Ignored(provider), id) &&
			!slices.Contains(d.New, id) {
			d.New = append(d.New, id)
		}
	}
	slices.Sort(d.New)
	for _, m := range r.Of(provider) {
		if m.Status != Retired && !slices.Contains(listed, m.ID) {
			d.Unlisted = append(d.Unlisted, m)
		}
		if at, ok := m.Retirement(); ok && m.Status == Deprecated && at.Before(today.Add(window)) {
			d.Retiring = append(d.Retiring, m)
		}
	}
	return d
}
