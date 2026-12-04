package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReportNeedsValidStats(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", 503) }))
	defer bad.Close()
	t.Setenv("STATS_URL", bad.URL)
	if err := salesReport(context.Background(), time.Now()); err == nil {
		t.Fatal("a failing /stats must fail the report")
	}
}

func TestBackupBucketNeedsItsSecret(t *testing.T) {
	t.Setenv("BACKUP_BUCKET", "b")
	t.Setenv("ACCESS_KEY_ID", "")
	if err := ensureBackupBucket(context.Background()); err == nil {
		t.Fatal("missing keys must be reported")
	}
}
