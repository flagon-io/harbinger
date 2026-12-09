// Package storagetest gives a test a real S3-compatible bucket: RustFS, as compose.yml runs it locally and CI runs it
// beside Postgres. Tests never mock the bucket.
//
// It connects to HARBINGER_TEST_STORAGE_ENDPOINT, with HARBINGER_TEST_STORAGE_ACCESS_KEY_ID and
// HARBINGER_TEST_STORAGE_SECRET_ACCESS_KEY, or locally to compose.yml's RustFS (`make up`), and makes the bucket
// harbinger-test there, letting anyone read what's under avatars/, as the deployed bucket does. When that isn't
// reachable a test is skipped, except in CI, where it fails: a storage test that didn't run never passes there.
package storagetest

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/flagon-io/harbinger/internal/storage"
)

// Bucket is the bucket tests share: each test's keys are its own.
const Bucket = "harbinger-test"

// Config is the test bucket's.
func Config() storage.Config {
	endpoint := env("HARBINGER_TEST_STORAGE_ENDPOINT", "http://127.0.0.1:9000")
	return storage.Config{
		Endpoint:        endpoint,
		Bucket:          Bucket,
		Region:          "us-east-1",
		AccessKeyID:     env("HARBINGER_TEST_STORAGE_ACCESS_KEY_ID", "harbinger"),
		SecretAccessKey: env("HARBINGER_TEST_STORAGE_SECRET_ACCESS_KEY", "harbinger-local-secret"),
		PublicURL:       endpoint + "/" + Bucket,
	}
}

// Open returns the test bucket, made if it's missing.
func Open(tb testing.TB) *storage.Bucket {
	tb.Helper()
	c := Config()
	ctx, cancel := context.WithTimeout(tb.Context(), 20*time.Second)
	defer cancel()
	if err := prepare(ctx, c); err != nil {
		if os.Getenv("CI") != "" {
			tb.Fatalf("the test bucket: %v", err)
		}
		tb.Skipf("no test bucket (run make up): %v", err)
	}
	b, err := storage.New(c)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// publicRead lets anyone read the objects under avatars/, and nothing else.
const publicRead = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},` +
	`"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::` + Bucket + `/avatars/*"]}]}`

// prepare makes the bucket if it's missing, and sets its policy.
func prepare(ctx context.Context, c storage.Config) error {
	client := s3.New(s3.Options{BaseEndpoint: aws.String(c.Endpoint), Region: c.Region, UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(c.AccessKeyID, c.SecretAccessKey, "")})
	_, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(Bucket)})
	var owned *types.BucketAlreadyOwnedByYou
	var exists *types.BucketAlreadyExists
	if err != nil && !errors.As(err, &owned) && !errors.As(err, &exists) {
		return err
	}
	_, err = client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{Bucket: aws.String(Bucket),
		Policy: aws.String(publicRead)})
	return err
}

func env(name, local string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return local
}
