package gsmodel

import (
	"math"
	"testing"
)

func TestCalcDistanceBearingSamePoint(t *testing.T) {
	station := GasStation{Latitude: 52.52, Longitude: 13.405}
	distance, _ := station.CalcDistanceBearing(52.52, 13.405)
	if distance > 1e-9 {
		t.Fatalf("expected zero distance, got %v", distance)
	}
}

func TestCalcDistanceBearingCardinalDirections(t *testing.T) {
	north := GasStation{Latitude: 1, Longitude: 0}
	distance, bearing := north.CalcDistanceBearing(0, 0)
	expected := earthRadius * math.Pi / 180
	if math.Abs(distance-expected) > 0.01 {
		t.Fatalf("expected distance %v, got %v", expected, distance)
	}
	if math.Abs(bearing-0) > 1e-6 {
		t.Fatalf("expected north bearing 0, got %v", bearing)
	}

	east := GasStation{Latitude: 0, Longitude: 1}
	distance, bearing = east.CalcDistanceBearing(0, 0)
	if math.Abs(distance-expected) > 0.01 {
		t.Fatalf("expected distance %v, got %v", expected, distance)
	}
	if math.Abs(bearing-90) > 1e-6 {
		t.Fatalf("expected east bearing 90, got %v", bearing)
	}
}

func TestCalcDistanceBearingBerlinHamburg(t *testing.T) {
	hamburg := GasStation{Latitude: 53.5511, Longitude: 9.9937}
	distance, bearing := hamburg.CalcDistanceBearing(52.5200, 13.4050)
	if distance < 240 || distance > 270 {
		t.Fatalf("expected Berlin-Hamburg distance around 255 km, got %v", distance)
	}
	if bearing < 270 || bearing > 310 {
		t.Fatalf("expected north-west bearing for Hamburg, got %v", bearing)
	}
}

func TestCalcLocationRoundTrip(t *testing.T) {
	startLat, startLng := 52.52, 13.405
	destLat, destLng := CalcLocation(startLat, startLng, 10, 45)
	station := GasStation{Latitude: destLat, Longitude: destLng}
	distance, bearing := station.CalcDistanceBearing(startLat, startLng)
	if math.Abs(distance-10) > 1e-6 {
		t.Fatalf("expected distance 10, got %v", distance)
	}
	if math.Abs(bearing-45) > 1e-4 {
		t.Fatalf("expected bearing 45, got %v", bearing)
	}
}

func TestCalcLocationZeroDistance(t *testing.T) {
	lat, lng := CalcLocation(52.52, 13.405, 0, 90)
	if math.Abs(lat-52.52) > 1e-9 || math.Abs(lng-13.405) > 1e-9 {
		t.Fatalf("expected unchanged location, got (%v,%v)", lat, lng)
	}
}
