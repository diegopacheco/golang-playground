package logx

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestEveryConnectionLogsItsOwnCorrelationID(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(handler{Handler: slog.NewJSONHandler(&out, nil), service: "svc"})
	a := Conn(context.Background(), "10.0.0.1:1")
	b := Conn(context.Background(), "10.0.0.2:2")
	logger.InfoContext(a, "one")
	logger.InfoContext(b, "two")
	var ids []string
	dec := json.NewDecoder(&out)
	for dec.More() {
		var line map[string]string
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		if line["service"] != "svc" || line["path"] == "" {
			t.Fatalf("line %v is missing service or path", line)
		}
		ids = append(ids, line["correlation_id"])
	}
	if len(ids) != 2 || ids[0] == "" || ids[0] == ids[1] {
		t.Fatalf("correlation ids = %v, want two different non-empty ids", ids)
	}
}
