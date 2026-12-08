package storage

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type ObjectInfo struct {
	Key          string
	Size         int64
	LastModified time.Time
}

type S3Backend struct {
	client *minio.Client
	bucket string
	prefix string
}

var defaultS3 *S3Backend

func InitFromEnv() error {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("GALAXIE_STORAGE")), "s3") {
		return nil
	}
	endpoint := strings.TrimSpace(os.Getenv("GALAXIE_S3_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("GALAXIE_S3_BUCKET"))
	accessKey := strings.TrimSpace(os.Getenv("GALAXIE_S3_ACCESS_KEY"))
	secretKey := strings.TrimSpace(os.Getenv("GALAXIE_S3_SECRET_KEY"))
	region := strings.TrimSpace(os.Getenv("GALAXIE_S3_REGION"))
	prefix := strings.TrimPrefix(strings.TrimSpace(os.Getenv("GALAXIE_S3_PREFIX")), "/")

	useSSL := true
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("GALAXIE_S3_USE_SSL"))); v == "0" || v == "false" || v == "no" {
		useSSL = false
	}
	if strings.HasPrefix(endpoint, "https://") {
		endpoint = strings.TrimPrefix(endpoint, "https://")
		useSSL = true
	} else if strings.HasPrefix(endpoint, "http://") {
		endpoint = strings.TrimPrefix(endpoint, "http://")
		useSSL = false
	}

	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return fmt.Errorf("configuration S3 incomplète (GALAXIE_S3_ENDPOINT, BUCKET, ACCESS_KEY, SECRET_KEY requis)")
	}

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
		Region: region,
	})
	if err != nil {
		return fmt.Errorf("init client S3: %w", err)
	}

	defaultS3 = &S3Backend{
		client: client,
		bucket: bucket,
		prefix: prefix,
	}
	log.Printf("☁️ Stockage S3 actif (endpoint=%s, bucket=%s, prefix=%q, ssl=%v)", endpoint, bucket, prefix, useSSL)
	return nil
}

func IsS3Enabled() bool {
	return defaultS3 != nil
}

func IsS3Path(p string) bool {
	return strings.HasPrefix(p, "s3://")
}

func PathForKey(key string) string {
	if defaultS3 == nil {
		return "s3:///" + key
	}
	return "s3://" + defaultS3.bucket + "/" + strings.TrimPrefix(key, "/")
}

func KeyFromPath(p string) string {
	if !strings.HasPrefix(p, "s3://") {
		return p
	}
	rest := strings.TrimPrefix(p, "s3://")
	if idx := strings.IndexByte(rest, '/'); idx >= 0 {
		return rest[idx+1:]
	}
	return rest
}

func ListObjects(ctx context.Context) ([]ObjectInfo, error) {
	if defaultS3 == nil {
		return nil, fmt.Errorf("stockage S3 non initialisé")
	}
	var out []ObjectInfo
	opts := minio.ListObjectsOptions{
		Prefix:    defaultS3.prefix,
		Recursive: true,
	}
	for obj := range defaultS3.client.ListObjects(ctx, defaultS3.bucket, opts) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		if strings.HasSuffix(obj.Key, "/") {
			continue
		}
		out = append(out, ObjectInfo{
			Key:          obj.Key,
			Size:         obj.Size,
			LastModified: obj.LastModified,
		})
	}
	return out, nil
}

func PresignGet(ctx context.Context, key string, expiry time.Duration) (string, error) {
	if defaultS3 == nil {
		return "", fmt.Errorf("stockage S3 non initialisé")
	}
	u, err := defaultS3.client.PresignedGetObject(ctx, defaultS3.bucket, key, expiry, url.Values{})
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func OpenObject(ctx context.Context, key string) (*minio.Object, minio.ObjectInfo, error) {
	if defaultS3 == nil {
		return nil, minio.ObjectInfo{}, fmt.Errorf("stockage S3 non initialisé")
	}
	obj, err := defaultS3.client.GetObject(ctx, defaultS3.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, minio.ObjectInfo{}, err
	}
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		return nil, minio.ObjectInfo{}, err
	}
	return obj, info, nil
}
