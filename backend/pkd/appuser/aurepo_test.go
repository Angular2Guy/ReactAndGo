package appuser

import "testing"

func TestParseTargetPrice(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    int
		wantErr bool
	}{
		{"three decimals", "1.750", 1750, false},
		{"full four digits", "0000", 0, false},
		{"two digit euro price", "12.345", 12345, false},
		{"whitespace trimmed", " 1.799 ", 1799, false},
		{"negative price", "-1.750", 0, true},
		{"empty value", "", 0, true},
		{"not a number", "abc", 0, true},
		{"overflow", "999999999999", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseTargetPrice(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseTargetPrice(%q) expected error, got %d", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTargetPrice(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("parseTargetPrice(%q) = %d, want %d", tc.input, got, tc.want)
			}
		})
	}
}
