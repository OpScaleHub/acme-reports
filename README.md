# acme-reports

ACME Coffee's hourly housekeeping, deployed by HVO as a `type: cron` app:

1. **Backup bucket.** acme-api backs its database up to a bucket on the public
   MinIO playground, which is wiped now and then. Each run recreates the bucket
   if it's gone, so backups and UAT restores keep working.
2. **Sales report.** The API's `/stats`, saved to this app's own bucket
   (`needs.bucket`) as `reports/<date>.json` and `reports/latest.json`.

The playground keys are sealed with Keyfold in `.hvo/secrets/prod/`.
<!-- webhook check 2026-12-04T17:25:15Z -->
<!-- webhook check 2026-12-04T17:27:30Z -->
