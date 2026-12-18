package animal

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"

	"github.com/dirceurezende/casa-do-viralata-api/internal/apperr"
	"github.com/dirceurezende/casa-do-viralata-api/internal/config"
)

// Só chaves geradas pelo presign são aceitas: bloqueia path traversal e objetos de fora.
var objectKeyFormat = regexp.MustCompile(`^animals/[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.(jpg|png|webp)$`)

var extensions = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}

// Upload é a resposta do presign: o front faz PUT direto no storage e depois manda objectKey no cadastro.
type Upload struct {
	UploadURL        string `json:"uploadUrl"`
	ObjectKey        string `json:"objectKey"`
	PublicURL        string `json:"publicUrl"`
	ExpiresInSeconds int64  `json:"expiresInSeconds"`
}

// S3Storage guarda as fotos em S3 compatível (MinIO em dev, Cloudflare R2 em prod).
type S3Storage struct {
	client     *s3.Client
	presigner  *s3.PresignClient
	bucket     string
	publicBase string
	ttl        time.Duration
}

func NewS3Storage(cfg config.Storage) *S3Storage {
	client := s3.New(s3.Options{
		Region:       cfg.Region,
		BaseEndpoint: aws.String(cfg.Endpoint),
		UsePathStyle: cfg.PathStyle,
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		// Sem checksum automático: o upload do browser não manda os headers x-amz-checksum-*
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	return &S3Storage{
		client:     client,
		presigner:  s3.NewPresignClient(client),
		bucket:     cfg.Bucket,
		publicBase: strings.TrimRight(cfg.PublicBaseURL, "/"),
		ttl:        cfg.PresignTTL,
	}
}

// PresignPut gera uma URL de PUT assinada com tipo e tamanho fixos. Quem chama já validou ambos.
func (s *S3Storage) PresignPut(ctx context.Context, contentType string, size int64) (Upload, error) {
	key := "animals/" + uuid.NewString() + "." + extensions[contentType]
	req, err := s.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}, s3.WithPresignExpires(s.ttl))
	if err != nil {
		return Upload{}, &apperr.UpstreamError{Msg: "Não foi possível gerar URL de upload para a imagem", Err: err}
	}
	return Upload{UploadURL: req.URL, ObjectKey: key, PublicURL: s.PublicURL(key), ExpiresInSeconds: int64(s.ttl.Seconds())}, nil
}

func (s *S3Storage) PublicURL(key string) string { return s.publicBase + "/" + key }

// Delete é limpeza best-effort: falhas só vão para o log.
func (s *S3Storage) Delete(ctx context.Context, keys []string) {
	for _, key := range keys {
		if !objectKeyFormat.MatchString(key) {
			slog.WarnContext(ctx, "ignorando remoção de objectKey fora do padrão", "key", key)
			continue
		}
		if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}); err != nil {
			slog.WarnContext(ctx, "falha ao remover objeto do storage", "key", key, "err", err)
		}
	}
}
