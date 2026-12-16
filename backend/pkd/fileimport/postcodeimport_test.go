package aufile

import (
	"math"
	"testing"
)

func TestCalcPolygonAreaAndCentroid(t *testing.T) {
	container := &plzContainer{
		Geometry: plzPolygon{
			Coordinates: []coordinateList{
				{{0, 0}, {4, 0}, {4, 2}, {0, 2}, {0, 0}},
			},
		},
	}
	area := calcPolygonArea(container)
	if math.Abs(area-8) > 1e-9 {
		t.Fatalf("expected area 8, got %v", area)
	}
	lng, lat := calcCentroid(container)
	if math.Abs(lng-2) > 1e-9 || math.Abs(lat-1) > 1e-9 {
		t.Fatalf("expected centroid (2,1), got (%v,%v)", lng, lat)
	}
}

func TestCalcCentroidOffsetRectangle(t *testing.T) {
	container := &plzContainer{
		Geometry: plzPolygon{
			Coordinates: []coordinateList{
				{{10, 20}, {14, 20}, {14, 22}, {10, 22}, {10, 20}},
			},
		},
	}
	lng, lat := calcCentroid(container)
	if math.Abs(lng-12) > 1e-9 || math.Abs(lat-21) > 1e-9 {
		t.Fatalf("expected centroid (12,21), got (%v,%v)", lng, lat)
	}
}

func TestCalcCentroidDegeneratePolygon(t *testing.T) {
	container := &plzContainer{
		Geometry: plzPolygon{
			Coordinates: []coordinateList{
				{{10, 20}, {10, 20}, {10, 20}},
			},
		},
	}
	lng, lat := calcCentroid(container)
	if math.IsNaN(lng) || math.IsNaN(lat) || math.IsInf(lng, 0) || math.IsInf(lat, 0) {
		t.Fatalf("expected finite centroid, got (%v,%v)", lng, lat)
	}
	if math.Abs(lng-10) > 1e-9 || math.Abs(lat-20) > 1e-9 {
		t.Fatalf("expected fallback centroid (10,20), got (%v,%v)", lng, lat)
	}
}

func TestCreatePostCode(t *testing.T) {
	container := &plzContainer{
		Properties: plzProperties{
			Plz:        10115,
			Label:      "Berlin",
			Population: 12345,
			SquareKM:   4.5,
		},
		Geometry: plzPolygon{
			Coordinates: []coordinateList{
				{{0, 0}, {2, 0}, {2, 2}, {0, 2}, {0, 0}},
			},
		},
	}
	postCode := createPostCode(container)
	if postCode.PostCode != 10115 || postCode.Label != "Berlin" || postCode.Population != 12345 || postCode.SquareKM != 4.5 {
		t.Fatalf("unexpected postcode data: %+v", postCode)
	}
	if math.Abs(postCode.CenterLongitude-1) > 1e-9 || math.Abs(postCode.CenterLatitude-1) > 1e-9 {
		t.Fatalf("expected centroid (1,1), got (%v,%v)", postCode.CenterLongitude, postCode.CenterLatitude)
	}
}
