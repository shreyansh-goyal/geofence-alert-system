// Package geo validates geofence polygons and answers point-in-polygon
// queries. Coordinates are treated as planar, which is accurate for the
// city-scale polygons geofences are made of. Polygons that cross the
// antimeridian are not supported.
package geo

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// MaxPolygonPoints caps the size of a geofence boundary.
const MaxPolygonPoints = 1000

// epsilon is the tolerance used for "on the boundary" checks, in degrees
// (roughly a centimetre on the ground).
const epsilon = 1e-9

// Point is a position in degrees.
type Point struct {
	Lat float64
	Lng float64
}

// Polygon is a validated closed ring with a precomputed bounding box.
type Polygon struct {
	ring                           []Point // closed: ring[0] == ring[len-1]
	minLat, maxLat, minLng, maxLng float64
}

// ValidCoordinate reports whether lat/lng are finite and within range.
func ValidCoordinate(lat, lng float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return errors.New("latitude must be between -90 and 90")
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		return errors.New("longitude must be between -180 and 180")
	}
	return nil
}

// NewPolygon validates raw [latitude, longitude] pairs and builds a Polygon.
//
// Rules: at least 4 points, first and last identical, every coordinate in
// range, at least 3 distinct vertices, no repeated consecutive vertices, a
// non-zero area and no self-intersections.
func NewPolygon(coords [][]float64) (*Polygon, error) {
	if len(coords) < 4 {
		return nil, errors.New("coordinates must contain at least 4 points (3 unique points plus the closing point)")
	}
	if len(coords) > MaxPolygonPoints {
		return nil, fmt.Errorf("coordinates must contain at most %d points", MaxPolygonPoints)
	}

	ring := make([]Point, len(coords))
	for i, c := range coords {
		if len(c) != 2 {
			return nil, fmt.Errorf("coordinates[%d] must be a [latitude, longitude] pair", i)
		}
		if err := ValidCoordinate(c[0], c[1]); err != nil {
			return nil, fmt.Errorf("coordinates[%d]: %w", i, err)
		}
		ring[i] = Point{Lat: c[0], Lng: c[1]}
	}

	if ring[0] != ring[len(ring)-1] {
		return nil, errors.New("first and last coordinates must be identical (closed polygon)")
	}
	for i := 1; i < len(ring); i++ {
		if ring[i] == ring[i-1] {
			return nil, fmt.Errorf("coordinates[%d] repeats the previous point", i)
		}
	}

	unique := make(map[Point]struct{}, len(ring))
	for _, p := range ring[:len(ring)-1] {
		unique[p] = struct{}{}
	}
	if len(unique) < 3 {
		return nil, errors.New("polygon needs at least 3 unique points")
	}
	// Checked before the area: a symmetric bow tie has zero signed area too,
	// and "edges cross" is the more useful message for it.
	if selfIntersects(ring) {
		return nil, errors.New("polygon edges must not cross or overlap each other")
	}
	if math.Abs(signedArea(ring)) < epsilon*epsilon {
		return nil, errors.New("polygon has no area")
	}

	p := &Polygon{ring: ring, minLat: 90, maxLat: -90, minLng: 180, maxLng: -180}
	for _, pt := range ring {
		p.minLat, p.maxLat = math.Min(p.minLat, pt.Lat), math.Max(p.maxLat, pt.Lat)
		p.minLng, p.maxLng = math.Min(p.minLng, pt.Lng), math.Max(p.maxLng, pt.Lng)
	}
	return p, nil
}

// Coordinates returns the ring as [latitude, longitude] pairs.
func (p *Polygon) Coordinates() [][2]float64 {
	out := make([][2]float64, len(p.ring))
	for i, pt := range p.ring {
		out[i] = [2]float64{pt.Lat, pt.Lng}
	}
	return out
}

// WKT returns the polygon as well-known text. WKT is x/y ordered, so each
// vertex is written as "longitude latitude".
func (p *Polygon) WKT() string {
	var b strings.Builder
	b.WriteString("POLYGON((")
	for i, pt := range p.ring {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%v %v", pt.Lng, pt.Lat)
	}
	b.WriteString("))")
	return b.String()
}

// Contains reports whether the point is inside the polygon. Points on the
// boundary count as inside, matching PostGIS ST_Covers.
func (p *Polygon) Contains(lat, lng float64) bool {
	if lat < p.minLat-epsilon || lat > p.maxLat+epsilon || lng < p.minLng-epsilon || lng > p.maxLng+epsilon {
		return false
	}
	pt := Point{Lat: lat, Lng: lng}
	inside := false
	for i := 0; i < len(p.ring)-1; i++ {
		a, b := p.ring[i], p.ring[i+1]
		if onSegment(a, b, pt) {
			return true
		}
		// Ray casting: count edges crossed by a ray going east from the point.
		if (a.Lat > lat) != (b.Lat > lat) {
			crossLng := a.Lng + (lat-a.Lat)*(b.Lng-a.Lng)/(b.Lat-a.Lat)
			if lng < crossLng {
				inside = !inside
			}
		}
	}
	return inside
}

func signedArea(ring []Point) float64 {
	var sum float64
	for i := 0; i < len(ring)-1; i++ {
		sum += ring[i].Lng*ring[i+1].Lat - ring[i+1].Lng*ring[i].Lat
	}
	return sum / 2
}

// cross is the z component of (b-a) x (c-a): positive when c is to the left
// of the line a->b, negative to the right, zero when collinear.
func cross(a, b, c Point) float64 {
	return (b.Lng-a.Lng)*(c.Lat-a.Lat) - (b.Lat-a.Lat)*(c.Lng-a.Lng)
}

func onSegment(a, b, p Point) bool {
	if math.Abs(cross(a, b, p)) > epsilon {
		return false
	}
	return p.Lat >= math.Min(a.Lat, b.Lat)-epsilon && p.Lat <= math.Max(a.Lat, b.Lat)+epsilon &&
		p.Lng >= math.Min(a.Lng, b.Lng)-epsilon && p.Lng <= math.Max(a.Lng, b.Lng)+epsilon
}

func sign(v float64) int {
	switch {
	case v > epsilon*epsilon:
		return 1
	case v < -epsilon*epsilon:
		return -1
	}
	return 0
}

// segmentsIntersect reports whether segments ab and cd share any point.
func segmentsIntersect(a, b, c, d Point) bool {
	d1, d2 := sign(cross(a, b, c)), sign(cross(a, b, d))
	d3, d4 := sign(cross(c, d, a)), sign(cross(c, d, b))
	if d1 != d2 && d3 != d4 {
		return true
	}
	return (d1 == 0 && onSegment(a, b, c)) || (d2 == 0 && onSegment(a, b, d)) ||
		(d3 == 0 && onSegment(c, d, a)) || (d4 == 0 && onSegment(c, d, b))
}

// selfIntersects checks every pair of non-adjacent edges. It is O(n^2), which
// is fine for boundaries capped at MaxPolygonPoints and checked once on create.
func selfIntersects(ring []Point) bool {
	edges := len(ring) - 1
	for i := 0; i < edges; i++ {
		for j := i + 1; j < edges; j++ {
			adjacent := j == i+1 || (i == 0 && j == edges-1)
			if adjacent {
				// Adjacent edges share a vertex; they only overlap if the
				// path doubles back on itself.
				var a, shared, c Point
				if j == i+1 {
					a, shared, c = ring[i], ring[i+1], ring[j+1]
				} else {
					a, shared, c = ring[j], ring[0], ring[1]
				}
				if sign(cross(a, shared, c)) == 0 && onSegment(a, shared, c) || sign(cross(a, shared, c)) == 0 && onSegment(shared, c, a) {
					return true
				}
				continue
			}
			if segmentsIntersect(ring[i], ring[i+1], ring[j], ring[j+1]) {
				return true
			}
		}
	}
	return false
}
