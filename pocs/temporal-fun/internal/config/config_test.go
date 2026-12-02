package config

import "testing"

func TestLoad(t *testing.T) {
	tests := []struct {
		name      string
		env       map[string]string
		wantErr   bool
		wantHost  string
		wantLimit int64
	}{
		{name: "defaults reach the local dev server with no env", env: map[string]string{}, wantHost: "localhost:7233", wantLimit: 200_000},
		{name: "env overrides let scripts point at another server and limit", env: map[string]string{"TEMPORAL_ADDRESS": "h:1", "CARD_LIMIT_CENTS": "5"}, wantHost: "h:1", wantLimit: 5},
		{name: "non numeric limit fails fast instead of approving everything", env: map[string]string{"CARD_LIMIT_CENTS": "lots"}, wantErr: true},
		{name: "negative limit fails fast", env: map[string]string{"CARD_LIMIT_CENTS": "-1"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Load(func(k string) string { return tt.env[k] })
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.HostPort != tt.wantHost || c.CardLimitCents != tt.wantLimit || c.TaskQueue != TaskQueue || c.Namespace != "default" {
				t.Fatalf("unexpected config %+v", c)
			}
		})
	}
}
