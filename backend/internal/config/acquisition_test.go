package config

import (
	"strings"
	"testing"
)

func TestValidateAcquisitionConfigurationRejectsUnsafeBounds(t *testing.T) {
	tests := []struct {
		name        string
		acquisition AcquisitionConfig
		want        string
	}{
		{
			name:        "window below one day",
			acquisition: AcquisitionConfig{WindowDays: -1, AllowedHosts: []string{"menghuan.si"}},
			want:        "acquisition.window_days",
		},
		{
			name:        "window above maximum",
			acquisition: AcquisitionConfig{WindowDays: 91, AllowedHosts: []string{"menghuan.si"}},
			want:        "acquisition.window_days",
		},
		{
			name:        "host with scheme",
			acquisition: AcquisitionConfig{WindowDays: 30, AllowedHosts: []string{"https://menghuan.si"}},
			want:        "acquisition.allowed_hosts",
		},
		{
			name:        "host with path",
			acquisition: AcquisitionConfig{WindowDays: 30, AllowedHosts: []string{"menghuan.si/path"}},
			want:        "acquisition.allowed_hosts",
		},
		{
			name:        "host with credentials delimiter",
			acquisition: AcquisitionConfig{WindowDays: 30, AllowedHosts: []string{"menghuan.si@evil.example"}},
			want:        "acquisition.allowed_hosts",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := &Config{Acquisition: test.acquisition}
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestValidateAcquisitionConfigurationNormalizesZeroWindowToProposedDefault(t *testing.T) {
	cfg := &Config{
		Acquisition: AcquisitionConfig{
			WindowDays:   0,
			AllowedHosts: []string{"menghuan.si"},
		},
	}
	_ = cfg.Validate()
	if cfg.Acquisition.WindowDays != 30 {
		t.Fatalf("window_days = %d, want 30", cfg.Acquisition.WindowDays)
	}
}
