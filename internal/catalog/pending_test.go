package catalog

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/lynxbase/nsop/internal/store"
)

// A tool such as aws s3 sync copies files in no particular order, so the
// store's change token can change before a run's run.json arrives. The
// catalog must still show the run once it is complete.
func TestRunCompletedAfterTokenChange(t *testing.T) {
	backend := s3mem.New()
	if err := backend.CreateBucket("nsop"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)
	none := filepath.Join(t.TempDir(), "none")
	for k, v := range map[string]string{
		"AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test", "AWS_SESSION_TOKEN": "",
		"AWS_CONFIG_FILE": none, "AWS_SHARED_CREDENTIALS_FILE": none, "AWS_PROFILE": "",
		"AWS_REGION": "", "AWS_ENDPOINT_URL": "", "AWS_ENDPOINT_URL_S3": "",
	} {
		t.Setenv(k, v)
	}
	client := s3.New(s3.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(srv.URL),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
	})
	put := func(key, body string) {
		t.Helper()
		_, err := client.PutObject(context.Background(), &s3.PutObjectInput{
			Bucket: aws.String("nsop"), Key: aws.String(key), Body: strings.NewReader(body),
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	put(store.ChangesFile, "copied first\n")
	put("runs/r1/log.txt", "2026-01-01T00:00:00Z runner start\n")
	st, err := store.Open(context.Background(), "s3://nsop?endpoint="+srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), 0)
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := cat.Snapshot()
	if n := len(snap.Runs()); n != 0 {
		t.Fatalf("a run without run.json is listed: %d runs", n)
	}

	put("runs/r1/run.json", `{"schema":1,"id":"r1","kind":"commit","commit":"`+strings.Repeat("1", 40)+
		`","status":"failed","startedAt":"2026-01-01T00:00:00Z"}`)
	snap, err = cat.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if runs := snap.Runs(); len(runs) != 1 || !runs[0].HasLog {
		t.Errorf("after run.json arrived: %d runs", len(runs))
	}
}
