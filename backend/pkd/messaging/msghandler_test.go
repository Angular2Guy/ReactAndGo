package messaging

import (
	"encoding/json"
	"testing"
)

func TestParsePriceUpdateValue(t *testing.T) {
	cases := []struct {
		input   json.Number
		want    int
		wantErr bool
	}{
		{"1799", 0, true},
		{"1.799", 1799, false},
		{"1.75", 1750, false},
		{"1,75", 1750, false},
		{"0", 0, false},
		{"", 0, true},
		{"abc", 0, true},
		{"-1.5", 0, true},
		{"10.001", 0, true},
		{"NaN", 0, true},
	}
	for _, tc := range cases {
		got, err := parsePriceUpdateValue(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("parsePriceUpdateValue(%q) expected error, got %d", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parsePriceUpdateValue(%q) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Fatalf("parsePriceUpdateValue(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestParsePriceUpdatePayload(t *testing.T) {
	payload := []byte(`{
		"station-1": {"useconds": 1673689263, "diesel": 1.799, "e5": 1.759, "e10": 1.699},
		"station-2": {"useconds": 1673689264, "diesel": 1.809, "e5": 1.739, "e10": 1.679}
	}`)
	parsed, err := parsePriceUpdatePayload(&payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("expected 2 price updates, got %d", len(parsed))
	}
	byId := make(map[string]int, len(parsed))
	for index, price := range parsed {
		byId[price.GasStationID] = index
	}
	first, ok := byId["station-1"]
	if !ok {
		t.Fatal("station-1 missing from parsed updates")
	}
	got := parsed[first]
	if got.Diesel != 1799 || got.E5 != 1759 || got.E10 != 1699 {
		t.Fatalf("unexpected prices for station-1: %+v", got)
	}
	if got.Timestamp.Unix() != 1673689263 {
		t.Fatalf("unexpected timestamp: %v", got.Timestamp)
	}
	second, ok := byId["station-2"]
	if !ok {
		t.Fatal("station-2 missing from parsed updates")
	}
	got = parsed[second]
	if got.Diesel != 1809 || got.E5 != 1739 || got.E10 != 1679 {
		t.Fatalf("unexpected prices for station-2: %+v", got)
	}
}

func TestParsePriceUpdatePayloadInvalidJson(t *testing.T) {
	payload := []byte(`not json`)
	parsed, err := parsePriceUpdatePayload(&payload)
	if err == nil {
		t.Fatal("expected error for invalid json")
	}
	if parsed != nil {
		t.Fatalf("expected nil result, got %v", parsed)
	}
}

func TestParsePriceUpdatePayloadSkipsMalformedStation(t *testing.T) {
	payload := []byte(`{
		"good": {"useconds": 1673689263, "diesel": 1.799, "e5": 1.759, "e10": 1.699},
		"bad": "not-an-object"
	}`)
	parsed, err := parsePriceUpdatePayload(&payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(parsed) != 1 || parsed[0].GasStationID != "good" {
		t.Fatalf("expected only the good station, got %+v", parsed)
	}
}

func TestParsePriceUpdatePayloadEmptyObject(t *testing.T) {
	payload := []byte(`{}`)
	parsed, err := parsePriceUpdatePayload(&payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(parsed) != 0 {
		t.Fatalf("expected no updates, got %d", len(parsed))
	}
}

func TestParsePriceUpdatePayloadSkipsInvalidTimestampAndPrices(t *testing.T) {
	payload := []byte(`{
		"valid": {"useconds": 1673689263, "diesel": 1.750, "e5": 1.759, "e10": 1.699},
		"missing-time": {"diesel": 1.799, "e5": 1.759, "e10": 1.699},
		"future-time": {"useconds": 4102444800, "diesel": 1.799, "e5": 1.759, "e10": 1.699},
		"negative-price": {"useconds": 1673689263, "diesel": -1, "e5": 1.759, "e10": 1.699},
		"bad-price": {"useconds": 1673689263, "diesel": "abc", "e5": 1.759, "e10": 1.699}
	}`)
	parsed, err := parsePriceUpdatePayload(&payload)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(parsed) != 1 || parsed[0].GasStationID != "valid" {
		t.Fatalf("expected only the valid station, got %+v", parsed)
	}
	if parsed[0].Diesel != 1750 || parsed[0].E5 != 1759 || parsed[0].E10 != 1699 {
		t.Fatalf("unexpected prices: %+v", parsed[0])
	}
}
