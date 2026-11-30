package config

import (
	"testing"
	"time"
)

func TestDatasetDraftTTLFromEnv(t *testing.T) {
	for _, value := range []string{"", "0s", "-1h", "invalid", "25m"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("ALICETRAINT_DATASET_DRAFT_TTL", value)
			want := time.Hour
			if value == "25m" {
				want = 25 * time.Minute
			}
			if got := DatasetDraftTTLFromEnv(); got != want {
				t.Errorf("DatasetDraftTTLFromEnv() = %s, want %s", got, want)
			}
		})
	}
}
