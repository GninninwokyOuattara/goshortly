package main

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestEncodingTimestampUuid(t *testing.T) {
	type testcase struct {
		name      string
		timestamp string
		uuid      string
		expected  string
	}

	testcases := []testcase{
		{
			name:      "test with simple 2022 encoding",
			timestamp: "2022-01-01T00:00:00Z",
			uuid:      "12345678-1234-1234-1234-123456789012",
			expected:  "MjAyMi0wMS0wMVQwMDowMDowMFoxMjM0NTY3OC0xMjM0LTEyMzQtMTIzNC0xMjM0NTY3ODkwMTI=",
		},
		{
			name:      "test with simple 2026 encoding",
			timestamp: "2026-01-15T20:08:27.000697395Z",
			uuid:      "2e761ca1-309c-40a6-83d2-e42dd342de14",
			expected:  "MjAyNi0wMS0xNVQyMDowODoyNy4wMDA2OTczOTVaMmU3NjFjYTEtMzA5Yy00MGE2LTgzZDItZTQyZGQzNDJkZTE0",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.uuid, func(t *testing.T) {
			encoded := EncodeTimestampAndUuid(tc.timestamp, tc.uuid)
			if encoded != tc.expected {
				t.Errorf("expected %s, got %s", tc.expected, encoded)
			}

		})

	}

}

func TestDecodeTimestampAndUuid(t *testing.T) {
	type testcase struct {
		name      string
		encoded   string
		timestamp pgtype.Timestamptz
		uuid      string
	}

	testcases := []testcase{
		{
			name:      "Decoding 2022-01-01T00:00:00Z with uuid 12345678-1234-1234-1234-123456789012",
			encoded:   "MjAyMi0wMS0wMVQwMDowMDowMFoxMjM0NTY3OC0xMjM0LTEyMzQtMTIzNC0xMjM0NTY3ODkwMTI=",
			timestamp: pgtype.Timestamptz{Time: time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC), InfinityModifier: pgtype.Finite, Valid: true},
			uuid:      "12345678-1234-1234-1234-123456789012",
		},
		{
			name:      "Decoding 2026-01-15T20:08:27.000697395Z with uuid 2e761ca1-309c-40a6-83d2-e42dd342de14",
			encoded:   "MjAyNi0wMS0xNVQyMDowODoyNy4wMDA2OTczOTVaMmU3NjFjYTEtMzA5Yy00MGE2LTgzZDItZTQyZGQzNDJkZTE0",
			timestamp: pgtype.Timestamptz{Time: time.Date(2026, 1, 15, 20, 8, 27, 697395, time.UTC), Valid: true},
			uuid:      "2e761ca1-309c-40a6-83d2-e42dd342de14",
		},
		{
			name:      "Decoding a new one",
			encoded:   "MjAyNi0wMS0xNFQxNzo0NzoxNFoxNTI4MTAxNS1iYjU1LTQwMjAtYTBjZS1mYzQ5NzA1N2U5ZDU=",
			timestamp: pgtype.Timestamptz{Time: time.Date(2026, 1, 15, 20, 8, 27, 697395, time.UTC), Valid: true},
			uuid:      "2e761ca1-309c-40a6-83d2-e42dd342de14",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			timestamp, uuid, err := DecodeTimestampAndUuid(tc.encoded)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if !timestamp.Time.Equal(tc.timestamp.Time) {
				t.Errorf("expected timestamp %v, got %v", tc.timestamp, timestamp)
			}
			if uuid != tc.uuid {
				t.Errorf("expected uuid %s, got %s", tc.uuid, uuid)
			}

		})
	}
}
