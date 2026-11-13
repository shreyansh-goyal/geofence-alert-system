package geo

import (
	"strings"
	"testing"
)

func square() [][]float64 {
	return [][]float64{
		{37.7749, -122.4194},
		{37.7849, -122.4194},
		{37.7849, -122.4094},
		{37.7749, -122.4094},
		{37.7749, -122.4194},
	}
}

func TestNewPolygonValidation(t *testing.T) {
	tests := []struct {
		name    string
		coords  [][]float64
		wantErr string
	}{
		{"valid square", square(), ""},
		{"too few points", [][]float64{{0, 0}, {1, 1}, {0, 0}}, "at least 4 points"},
		{"not closed", [][]float64{{0, 0}, {0, 1}, {1, 1}, {1, 0}}, "first and last"},
		{"latitude out of range", [][]float64{{91, 0}, {0, 1}, {1, 1}, {91, 0}}, "latitude"},
		{"longitude out of range", [][]float64{{0, 181}, {0, 1}, {1, 1}, {0, 181}}, "longitude"},
		{"not a pair", [][]float64{{0, 0, 5}, {0, 1}, {1, 1}, {0, 0}}, "pair"},
		{"repeated point", [][]float64{{0, 0}, {0, 0}, {1, 1}, {1, 0}, {0, 0}}, "repeats"},
		{"collinear", [][]float64{{0, 0}, {1, 1}, {2, 2}, {0, 0}}, "must not cross or overlap"},
		{"bow tie", [][]float64{{0, 0}, {1, 1}, {1, 0}, {0, 1}, {0, 0}}, "must not cross"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewPolygon(tt.coords)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestContains(t *testing.T) {
	sq, err := NewPolygon(square())
	if err != nil {
		t.Fatal(err)
	}
	// An L shape: the notch at the top right is outside.
	l, err := NewPolygon([][]float64{{0, 0}, {0, 4}, {2, 4}, {2, 2}, {4, 2}, {4, 0}, {0, 0}})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		poly     *Polygon
		lat, lng float64
		want     bool
	}{
		{"centre of square", sq, 37.7799, -122.4144, true},
		{"north of square", sq, 37.79, -122.4144, false},
		{"west of square", sq, 37.7799, -122.43, false},
		{"on vertex", sq, 37.7749, -122.4194, true},
		{"on edge", sq, 37.7849, -122.4144, true},
		{"L lower arm", l, 1, 3, true},
		{"L upper arm", l, 3, 1, true},
		{"L notch", l, 3, 3, false},
		{"L inner corner", l, 2, 2, true},
		{"level with a vertex but outside", l, 2, 5, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.poly.Contains(tt.lat, tt.lng); got != tt.want {
				t.Fatalf("Contains(%v, %v) = %v, want %v", tt.lat, tt.lng, got, tt.want)
			}
		})
	}
}

func TestWKTIsLngLat(t *testing.T) {
	p, err := NewPolygon([][]float64{{1, 10}, {2, 10}, {2, 20}, {1, 10}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := p.WKT(), "POLYGON((10 1,10 2,20 2,10 1))"; got != want {
		t.Fatalf("WKT() = %q, want %q", got, want)
	}
}
