// acme-reports: an hourly HVO cron job (hvo.yaml type: cron) for ACME Coffee.
//
//  1. Keeps the backup bucket alive. acme-api backs its database up to a
//     bucket on the public MinIO playground, which is wiped now and then; a
//     missing bucket would break backups and UAT restores. Each run
//     recreates it if it's gone.
//  2. Writes a sales report: the API's /stats, saved to this app's own
//     bucket (hvo.yaml needs.bucket) as reports/<date>.json and
//     reports/latest.json.
//
// It runs to completion and exits non-zero only if both steps failed.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func client(endpoint, region, key, secret string) (*minio.Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("bad endpoint %q", endpoint)
	}
	return minio.New(u.Host, &minio.Options{
		Creds: credentials.NewStaticV4(key, secret, ""), Secure: u.Scheme == "https",
		Region: region, BucketLookup: minio.BucketLookupPath,
	})
}

// ensureBackupBucket creates the backup bucket when it's missing.
func ensureBackupBucket(ctx context.Context) error {
	bucket := os.Getenv("BACKUP_BUCKET")
	key, secret := os.Getenv("ACCESS_KEY_ID"), os.Getenv("ACCESS_SECRET_KEY")
	if bucket == "" || key == "" {
		return fmt.Errorf("backup bucket: BACKUP_BUCKET or the playground-s3 secret is missing")
	}
	// Its own region: AWS_REGION belongs to this app's bucket (HVO's storage).
	c, err := client(env("BACKUP_ENDPOINT", "https://play.min.io"), env("BACKUP_REGION", "us-east-1"), key, secret)
	if err != nil {
		return err
	}
	ok, err := c.BucketExists(ctx, bucket)
	if err != nil {
		return fmt.Errorf("backup bucket %s: %w", bucket, err)
	}
	if ok {
		log.Printf("backup bucket %s: present", bucket)
		return nil
	}
	if err := c.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
		return fmt.Errorf("backup bucket %s: recreating: %w", bucket, err)
	}
	log.Printf("backup bucket %s: was gone, recreated (the next backup refills it)", bucket)
	return nil
}

// salesReport saves the API's /stats to this app's bucket.
func salesReport(ctx context.Context, now time.Time) error {
	statsURL := env("STATS_URL", "https://api-acme.nalyx.dev/stats")
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, statsURL, nil)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("report: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK || !json.Valid(body) {
		return fmt.Errorf("report: %s answered %d", statsURL, resp.StatusCode)
	}
	report, _ := json.MarshalIndent(map[string]any{"at": now.UTC(), "source": statsURL, "stats": json.RawMessage(body)}, "", "  ")
	c, err := client(os.Getenv("AWS_ENDPOINT_URL"), env("AWS_REGION", "us-east-1"), os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"))
	if err != nil {
		return fmt.Errorf("report: no bucket (needs.bucket): %w", err)
	}
	bucket := os.Getenv("S3_BUCKET")
	for _, key := range []string{"reports/" + now.UTC().Format("2006-01-02") + ".json", "reports/latest.json"} {
		if _, err := c.PutObject(ctx, bucket, key, bytes.NewReader(report), int64(len(report)),
			minio.PutObjectOptions{ContentType: "application/json"}); err != nil {
			return fmt.Errorf("report: writing %s: %w", key, err)
		}
	}
	log.Printf("report: %s/reports/%s.json (%d bytes)", bucket, now.UTC().Format("2006-01-02"), len(report))
	return nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var failed []string
	for _, step := range []func(context.Context) error{ensureBackupBucket, func(ctx context.Context) error { return salesReport(ctx, time.Now()) }} {
		if err := step(ctx); err != nil {
			log.Print(err)
			failed = append(failed, err.Error())
		}
	}
	if len(failed) == 2 {
		log.Printf("both steps failed: %s", strings.Join(failed, "; "))
		os.Exit(1)
	}
}
