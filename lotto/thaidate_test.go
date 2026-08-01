package lotto

import (
	"fmt"
	"testing"
	"time"
)

func TestParseThaiDateAllMonths(t *testing.T) {
	for i, name := range thaiMonthNames[1:] {
		month := time.Month(i + 1)
		s := fmt.Sprintf("งวดวันที่ 16 %s 2569", name)
		got, err := ParseThaiDate(s)
		if err != nil {
			t.Fatalf("ParseThaiDate(%q): %v", s, err)
		}
		if got.Month() != month || got.Year() != 2026 || got.Day() != 16 {
			t.Errorf("ParseThaiDate(%q) = %v, want 2026-%02d-16", s, got, month)
		}
	}
}

func TestParseThaiDate(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"งวด 1 สิงหาคม 2569", "2026-08-01", true},
		{"ตรวจสลากกินแบ่งรัฐบาล 16 กรกฎาคม 2569", "2026-07-16", true},
		{"1 สิงหาคม 2026", "2026-08-01", true}, // CE year passes through
		{"1 สิงหา 2569", "", false},            // unknown (abbreviated) month
		{"no date here", "", false},
		{"99 สิงหาคม 2569", "", false}, // implausible day
	}
	for _, tt := range tests {
		got, err := ParseThaiDate(tt.in)
		if tt.ok != (err == nil) {
			t.Errorf("ParseThaiDate(%q) error = %v, want ok=%v", tt.in, err, tt.ok)
			continue
		}
		if tt.ok && got.Format("2006-01-02") != tt.want {
			t.Errorf("ParseThaiDate(%q) = %s, want %s", tt.in, got.Format("2006-01-02"), tt.want)
		}
	}
}

func TestFormatThaiDate(t *testing.T) {
	d := time.Date(2026, 8, 1, 0, 0, 0, 0, bangkok)
	if got, want := FormatThaiDate(d), "งวดวันที่ 1 สิงหาคม 2569"; got != want {
		t.Errorf("FormatThaiDate = %q, want %q", got, want)
	}
}

func TestBEDDMMYYYY(t *testing.T) {
	d := time.Date(2026, 8, 1, 0, 0, 0, 0, bangkok)
	if got, want := BEDDMMYYYY(d), "01082569"; got != want {
		t.Errorf("BEDDMMYYYY = %q, want %q", got, want)
	}
}

func TestThaiDateRoundTrip(t *testing.T) {
	d := time.Date(2026, 7, 16, 0, 0, 0, 0, bangkok)
	back, err := ParseThaiDate(FormatThaiDate(d))
	if err != nil {
		t.Fatal(err)
	}
	if !back.Equal(d) {
		t.Errorf("round trip: got %v, want %v", back, d)
	}
}
