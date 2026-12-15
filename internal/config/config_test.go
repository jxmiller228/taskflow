package config

import (
	"log/slog"
	"testing"
	"time"
)

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
}

func TestLoad(t *testing.T) {
	defaults := Config{HTTPPort: 8080, LogLevel: slog.LevelInfo, ShutdownTimeout: 10 * time.Second}

	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr bool
	}{
		{name: "defaults", env: map[string]string{}, want: defaults},
		{
			name: "custom values",
			env:  map[string]string{"APP_PORT": "9090", "LOG_LEVEL": "debug", "SHUTDOWN_TIMEOUT": "3s"},
			want: Config{HTTPPort: 9090, LogLevel: slog.LevelDebug, ShutdownTimeout: 3 * time.Second},
		},
		{name: "blank values use defaults", env: map[string]string{"APP_PORT": "  ", "LOG_LEVEL": ""}, want: defaults},
		{name: "port is not a number", env: map[string]string{"APP_PORT": "abc"}, wantErr: true},
		{name: "port is zero", env: map[string]string{"APP_PORT": "0"}, wantErr: true},
		{name: "port is too large", env: map[string]string{"APP_PORT": "70000"}, wantErr: true},
		{name: "unknown log level", env: map[string]string{"LOG_LEVEL": "loud"}, wantErr: true},
		{name: "timeout is not a duration", env: map[string]string{"SHUTDOWN_TIMEOUT": "soon"}, wantErr: true},
		{name: "timeout is not positive", env: map[string]string{"SHUTDOWN_TIMEOUT": "0s"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := load(lookupFrom(tt.env))
			if (err != nil) != tt.wantErr {
				t.Fatalf("load() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadReadsProcessEnvironment(t *testing.T) {
	t.Setenv("APP_PORT", "9191")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.HTTPPort != 9191 {
		t.Fatalf("HTTPPort = %d, want 9191", got.HTTPPort)
	}
}
