package routing

import (
	"context"
	"fmt"
	"math"
	"net/http"
)

// Valhalla is a Router on real roads: Valhalla's matrix (its sources_to_targets action), driving by car, on the
// OpenStreetMap extract its tiles were built from (docs/engineering/routing.md).
type Valhalla struct {
	c client
	// MaxPairs is the most source-target pairs asked for in one request, under Valhalla's own limit
	// (service_limits.auto.max_matrix_location_pairs, 2,500 unless configured): a larger matrix is asked for a few
	// rows at a time.
	MaxPairs int
}

// NewValhalla returns a Router calling Valhalla at base, such as http://harbinger-staging-routing.flycast. A nil h is
// a client with a 30-second limit.
func NewValhalla(base string, h *http.Client) *Valhalla {
	return &Valhalla{c: newClient("valhalla", base, h), MaxPairs: 2500}
}

type valhallaPoint struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type valhallaMatrixRequest struct {
	Sources []valhallaPoint `json:"sources"`
	Targets []valhallaPoint `json:"targets"`
	Costing string          `json:"costing"`
	Units   string          `json:"units"`
}

// valhallaCell is one pair's answer; a pair with no route has null time and distance.
type valhallaCell struct {
	Distance  *float64 `json:"distance"` // kilometers
	Time      *float64 `json:"time"`     // seconds
	FromIndex int      `json:"from_index"`
	ToIndex   int      `json:"to_index"`
}

type valhallaMatrixResponse struct {
	SourcesToTargets [][]valhallaCell `json:"sources_to_targets"`
}

// Matrix asks Valhalla for the travel between every pair of locations.
func (v *Valhalla) Matrix(ctx context.Context, locations []Location) (Matrix, error) {
	n := len(locations)
	m := Matrix{Durations: make([][]int, n), Distances: make([][]int, n)}
	if n == 0 {
		return m, nil
	}
	points := make([]valhallaPoint, n)
	for i, l := range locations {
		points[i] = valhallaPoint(l)
	}
	rows := max(1, v.MaxPairs/n)
	for from := 0; from < n; from += rows {
		to := min(n, from+rows)
		var res valhallaMatrixResponse
		req := valhallaMatrixRequest{Sources: points[from:to], Targets: points, Costing: "auto", Units: "kilometers"}
		if err := v.c.post(ctx, "/sources_to_targets", req, &res); err != nil {
			return Matrix{}, err
		}
		if len(res.SourcesToTargets) != to-from {
			return Matrix{}, fmt.Errorf("%w: valhalla answered %d rows for %d sources", ErrUnavailable,
				len(res.SourcesToTargets), to-from)
		}
		for r, row := range res.SourcesToTargets {
			i := from + r
			if len(row) != n {
				return Matrix{}, fmt.Errorf("%w: valhalla answered %d columns for %d targets", ErrUnavailable, len(row), n)
			}
			m.Durations[i], m.Distances[i] = make([]int, n), make([]int, n)
			for j, cell := range row {
				switch {
				case i == j:
				case cell.Time == nil || cell.Distance == nil:
					m.Durations[i][j], m.Distances[i][j] = Unreachable, Unreachable
				default:
					m.Durations[i][j] = int(math.Round(*cell.Time))
					m.Distances[i][j] = int(math.Round(*cell.Distance * 1000))
				}
			}
		}
	}
	return m, nil
}
