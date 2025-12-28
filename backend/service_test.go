package main

import (
	"context"
	"log"
	"os"
	"testing"
)

type mockCacher struct {
	Cacher
	getAndIncrementGlobalCounterFn func(ctx context.Context) (uint64, error)
}

func (m *mockCacher) GetAndIncrementGlobalCounter(ctx context.Context) (uint64, error) {
	return m.getAndIncrementGlobalCounterFn(ctx)
}

type mockStorer struct {
	Storer
}

func (m *mockStorer) InsertShortenedUrl(ctx context.Context, r ValidRequest, shortUrl string) (string, error) {
	return "id", nil
}

func TestShorten(t *testing.T) {
	ctx := context.Background()
	logger := log.New(os.Stdout, "test", log.LstdFlags)
	type testcase struct {
		name         string
		counterValue uint64
		expected     string
	}

	testcases := []testcase{
		{
			name:         "test 1",
			counterValue: 1,
			expected:     "1",
		},
		{
			name:         "test 2",
			counterValue: 2,
			expected:     "2",
		},
	}

	for _, test := range testcases {

		t.Run(test.name, func(t *testing.T) {

			gs := GoshortlyService{cache: &mockCacher{
				getAndIncrementGlobalCounterFn: func(ctx context.Context) (uint64, error) {
					return test.counterValue, nil
				},
			}, store: &mockStorer{}, Logger: logger}

			short, err := gs.Shorten(ctx, ShortenPayload{LongUrl: "hello.com", Alias: "", Expiration: "2027-01-01T00:00:00Z", UserId: "6f50f74e-b815-4a1c-8472-0f8416b98594"}, logger)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if short != test.expected {
				t.Errorf("expected %s, got %s", test.expected, short)
			}
		})

	}

}
