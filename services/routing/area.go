package routing

// Contains says whether the point (longitude, latitude) is inside the polygon: inside its outer ring and outside each
// of its holes, by ray casting. A territory spans a few kilometres, so the earth's curve doesn't matter.
func (p Polygon) Contains(lon, lat float64) bool {
	if len(p.Coordinates) == 0 || !inRing(p.Coordinates[0], lon, lat) {
		return false
	}
	for _, hole := range p.Coordinates[1:] {
		if inRing(hole, lon, lat) {
			return false
		}
	}
	return true
}

func inRing(ring [][2]float64, x, y float64) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		xi, yi, xj, yj := ring[i][0], ring[i][1], ring[j][0], ring[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}
