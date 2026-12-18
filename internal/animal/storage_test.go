package animal

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dirceurezende/casa-do-viralata-api/internal/config"
)

func TestS3PresignWithoutNetwork(t *testing.T) {
	cfg := config.Storage{
		Endpoint: "http://localhost:9000", Region: "us-east-1", Bucket: "casa-do-viralata",
		AccessKey: "minioadmin", SecretKey: "minioadmin", PublicBaseURL: "http://localhost:9000/casa-do-viralata/",
		PathStyle: true, PresignTTL: 10 * time.Minute, MaxFileSize: 5_242_880,
	}
	up, err := NewS3Storage(cfg).PresignPut(context.Background(), "image/webp", 12_000)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^animals/[a-f0-9-]{36}\.webp$`).MatchString(up.ObjectKey) {
		t.Errorf("objectKey = %s", up.ObjectKey)
	}
	for _, want := range []string{"http://localhost:9000/casa-do-viralata/animals/", "X-Amz-Signature=", "content-length"} {
		if !strings.Contains(up.UploadURL, want) {
			t.Errorf("uploadUrl sem %q: %s", want, up.UploadURL)
		}
	}
	if strings.Contains(up.UploadURL, "x-amz-checksum") || strings.Contains(up.UploadURL, "x-amz-sdk-checksum") {
		t.Errorf("uploadUrl exige checksum, o browser não manda: %s", up.UploadURL)
	}
	if up.PublicURL != "http://localhost:9000/casa-do-viralata/"+up.ObjectKey || up.ExpiresInSeconds != 600 {
		t.Errorf("publicUrl=%s expires=%d", up.PublicURL, up.ExpiresInSeconds)
	}
	if s := cfg.String(); strings.Contains(s, "minioadmin") {
		t.Errorf("String() vazou credencial: %s", s)
	}
}
