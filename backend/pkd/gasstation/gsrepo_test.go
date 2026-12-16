package gasstation

import (
	"math"
	"testing"
	"time"

	"react-and-go/pkd/gasstation/gsmodel"
	"react-and-go/pkd/postcode/pcmodel"

	"gorm.io/gorm"
)

func TestDivZeroCheck(t *testing.T) {
	cases := []struct {
		number   int64
		divisor  int64
		expected float64
	}{
		{0, 0, 0},
		{1550, 3, 1550.0 / 3.0},
		{10, 2, 5},
		{1, 3, 1.0 / 3.0},
		{0, 5, 0},
	}
	for _, tc := range cases {
		got := divZeroCheck(tc.number, tc.divisor)
		if math.Abs(got-tc.expected) > 1e-9 {
			t.Fatalf("divZeroCheck(%d, %d) = %v, want %v", tc.number, tc.divisor, got, tc.expected)
		}
	}
}

func TestCreateTimeSlicesPriceSums(t *testing.T) {
	county := pcmodel.CountyData{Model: gorm.Model{ID: 7}, County: "Test County"}
	sliceWithData := time.Date(2024, 1, 2, 10, 0, 0, 0, time.UTC)
	sliceWithoutData := time.Date(2024, 1, 2, 10, 15, 0, 0, time.UTC)

	buckets := map[time.Time][]gsmodel.GasPrice{
		sliceWithData: {
			{GasStationID: "a", E5: 1500, E10: 1600, Diesel: 1700},
			{GasStationID: "b", E5: 1500, E10: 0, Diesel: 0},
			{GasStationID: "c", E5: 5, E10: 5, Diesel: 5},
		},
		sliceWithoutData: {
			{GasStationID: "d", E5: 5, E10: 5, Diesel: 5},
		},
	}

	result := createTimeSlicesPriceSums(county, buckets)
	if len(result) != 1 {
		t.Fatalf("expected 1 time slice, got %d", len(result))
	}
	slot, ok := result[sliceWithData]
	if !ok {
		t.Fatal("missing expected time slice")
	}
	if !slot.StartDate.Equal(sliceWithData) || slot.CountyDataID != county.ID {
		t.Fatalf("unexpected slot metadata: %+v", slot)
	}
	want := pcmodel.GsAvgValues{
		GasStationNum: 2,
		AvgE5:         1500,
		AvgE10:        1600,
		AvgDiesel:     1700,
		GsNumE5:       2,
		GsNumE10:      1,
		GsNumDiesel:   1,
	}
	if slot.GsAvgValues != want {
		t.Fatalf("unexpected aggregation: got %+v, want %+v", slot.GsAvgValues, want)
	}
	if _, ok := result[sliceWithoutData]; ok {
		t.Fatal("time slice without qualifying prices should not be included")
	}
}

func TestCreateTimeSlicesPriceSumsEmpty(t *testing.T) {
	county := pcmodel.CountyData{Model: gorm.Model{ID: 1}}
	result := createTimeSlicesPriceSums(county, map[time.Time][]gsmodel.GasPrice{})
	if len(result) != 0 {
		t.Fatalf("expected no time slices, got %d", len(result))
	}
}

func TestCreateTimeSlicesPriceSumsUsesLatestPricePerStation(t *testing.T) {
	county := pcmodel.CountyData{Model: gorm.Model{ID: 3}}
	slice := time.Date(2024, 1, 2, 10, 0, 0, 0, time.UTC)
	earlier := slice.Add(-2 * time.Minute)
	later := slice.Add(-1 * time.Minute)
	buckets := map[time.Time][]gsmodel.GasPrice{
		slice: {
			{GasStationID: "a", E5: 1500, E10: 1600, Diesel: 1700, Date: earlier},
			{GasStationID: "a", E5: 1700, E10: 1800, Diesel: 1900, Date: later},
			{GasStationID: "b", E5: 1900, E10: 1600, Diesel: 0, Date: earlier},
		},
	}

	result := createTimeSlicesPriceSums(county, buckets)
	slot, ok := result[slice]
	if !ok {
		t.Fatal("missing expected time slice")
	}
	want := pcmodel.GsAvgValues{
		GasStationNum: 2,
		AvgE5:         1800,
		AvgE10:        1700,
		AvgDiesel:     1900,
		GsNumE5:       2,
		GsNumE10:      2,
		GsNumDiesel:   1,
	}
	if slot.GsAvgValues != want {
		t.Fatalf("unexpected aggregation: got %+v, want %+v", slot.GsAvgValues, want)
	}
}

func TestAveragePrice(t *testing.T) {
	if got := averagePrice(1000, 0); got != 0 || math.IsNaN(got) {
		t.Fatalf("expected 0 for zero divisor, got %v", got)
	}
	if got := averagePrice(1500, 3); math.Abs(got-500) > 1e-9 {
		t.Fatalf("expected 500, got %v", got)
	}
}

func TestUpdateAverageValue(t *testing.T) {
	cases := []struct {
		name      string
		avg       float64
		count     int
		oldPrice  int
		newPrice  int
		wantAvg   float64
		wantCount int
	}{
		{"replace price", 1500, 2, 1500, 1700, 1600, 2},
		{"new station", 1500, 1, 0, 1700, 1600, 2},
		{"remove price", 1500, 2, 1200, 0, 1800, 1},
		{"last price removed", 1500, 1, 1500, 0, 0, 0},
		{"both invalid", 1500, 2, 0, 0, 1500, 2},
		{"zero divisor without price", 0, 0, 0, 0, 0, 0},
		{"invalid average fallback", math.NaN(), 2, 1500, 1700, 1700, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			count := tc.count
			got := updateAverageValue(tc.avg, &count, tc.oldPrice, tc.newPrice)
			if math.IsNaN(got) || math.IsInf(got, 0) {
				t.Fatalf("average is not finite: %v", got)
			}
			if math.Abs(got-tc.wantAvg) > 1e-9 || count != tc.wantCount {
				t.Fatalf("got avg %v count %d, want avg %v count %d", got, count, tc.wantAvg, tc.wantCount)
			}
		})
	}
}

func TestUpdateGasStationNum(t *testing.T) {
	oldPrice := gsmodel.GasPrice{E5: 1500}
	newValid := gsmodel.GasPrice{E5: 1600}
	newInvalid := gsmodel.GasPrice{E5: 5}
	if got := updateGasStationNum(2, gsmodel.GasPrice{}, newValid); got != 3 {
		t.Fatalf("expected station count 3, got %d", got)
	}
	if got := updateGasStationNum(2, oldPrice, oldPrice); got != 2 {
		t.Fatalf("expected station count 2, got %d", got)
	}
	if got := updateGasStationNum(2, oldPrice, newInvalid); got != 1 {
		t.Fatalf("expected station count 1, got %d", got)
	}
	if got := updateGasStationNum(0, oldPrice, newInvalid); got != 0 {
		t.Fatalf("expected station count 0, got %d", got)
	}
}
