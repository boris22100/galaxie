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
	// Expiries des URL présignées (configurables via GALAXIE_S3_PRESIGN_SCAN /
	// GALAXIE_S3_PRESIGN_TRANSCODE). Valeurs par défaut : 10 min / 15 min.
	presignScanExpiry      time.Duration
	presignTranscodeExpiry time.Duration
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
		client:                 client,
		bucket:                 bucket,
		prefix:                 prefix,
		presignScanExpiry:      presignExpiryFromEnv("GALAXIE_S3_PRESIGN_SCAN", 10*time.Minute),
		presignTranscodeExpiry: presignExpiryFromEnv("GALAXIE_S3_PRESIGN_TRANSCODE", 15*time.Minute),
	}
	log.Printf("☁️ Stockage S3 actif (endpoint=%s, bucket=%s, prefix=%q, ssl=%v)", endpoint, bucket, prefix, useSSL)

	// Diagnostic au démarrage : on vérifie que le bucket est accessible.
	// Non bloquant (un souci réseau passager ne doit pas empêcher le boot),
	// mais le message doit être clair plutôt qu'une erreur brute au premier scan.
	go defaultS3.checkBucket()
	return nil
}

// checkBucket vérifie l'existence et l'accessibilité du bucket et logue un
// diagnostic clair en cas de problème.
func (s *S3Backend) checkBucket() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		log.Printf("⚠️ S3 : bucket %q inaccessible (%v) — le scan et la lecture échoueront tant que le stockage n'est pas joignable", s.bucket, err)
		return
	}
	if !exists {
		log.Printf("⚠️ S3 : le bucket %q n'existe pas (ou les identifiants n'y donnent pas accès) — créez-le côté fournisseur (ex. add-on Cellar) avant le premier scan", s.bucket)
		return
	}
	log.Printf("☁️ S3 : bucket %q accessible", s.bucket)
}

// presignExpiryFromEnv lit une durée dans une variable d'environnement et
// retombe sur la valeur par défaut si absente, vide ou invalide.
func presignExpiryFromEnv(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		log.Printf("⚠️ %s=%q invalide (durée Go attendue, ex. 10m) — valeur par défaut conservée (%s)", key, v, fallback)
		return fallback
	}
	if d > 7*24*time.Hour {
		log.Printf("⚠️ %s=%s > 7 jours — plafonné à 7 jours", key, d)
		d = 7 * 24 * time.Hour
	}
	return d
}

// PresignScanExpiry retourne la durée des URL présignées utilisées par le
// scanner pour lire les métadonnées.
func PresignScanExpiry() time.Duration {
	if defaultS3 == nil {
		return 10 * time.Minute
	}
	return defaultS3.presignScanExpiry
}

// PresignTranscodeExpiry retourne la durée des URL présignées passées à
// ffmpeg pour le transcodage.
func PresignTranscodeExpiry() time.Duration {
	if defaultS3 == nil {
		return 15 * time.Minute
	}
	return defaultS3.presignTranscodeExpiry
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
	return ListPrefix(ctx, defaultS3.prefix)
}

// ListPrefix liste récursivement les objets sous un préfixe donné (relatif
// au bucket, indépendant du préfixe bibliothèque).
func ListPrefix(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	if defaultS3 == nil {
		return nil, fmt.Errorf("stockage S3 non initialisé")
	}
	var out []ObjectInfo
	opts := minio.ListObjectsOptions{
		Prefix:    prefix,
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

// PutObject téléverse un fichier local vers le bucket à la clé donnée.
func PutObject(ctx context.Context, key, localPath string) error {
	if defaultS3 == nil {
		return fmt.Errorf("stockage S3 non initialisé")
	}
	_, err := defaultS3.client.FPutObject(ctx, defaultS3.bucket, key, localPath, minio.PutObjectOptions{
		ContentType: "application/vnd.sqlite3",
	})
	return err
}

// PutLibraryObject téléverse un fichier audio vers la bibliothèque S3 :
// clé = préfixe bibliothèque + chemin relatif. Le Content-Type est déduit
// de l'extension (détection minio par défaut sinon octet-stream).
func PutLibraryObject(ctx context.Context, relPath, localPath string) error {
	if defaultS3 == nil {
		return fmt.Errorf("stockage S3 non initialisé")
	}
	relPath = strings.TrimPrefix(strings.ReplaceAll(relPath, "\\", "/"), "/")
	key := strings.TrimSuffix(defaultS3.prefix, "/")
	if key != "" {
		key += "/"
	}
	key += relPath
	_, err := defaultS3.client.FPutObject(ctx, defaultS3.bucket, key, localPath, minio.PutObjectOptions{})
	return err
}

// RemoveObject supprime un objet du bucket.
func RemoveObject(ctx context.Context, key string) error {
	if defaultS3 == nil {
		return fmt.Errorf("stockage S3 non initialisé")
	}
	return defaultS3.client.RemoveObject(ctx, defaultS3.bucket, key, minio.RemoveObjectOptions{})
}

// BackupPrefix retourne le préfixe sous lequel les sauvegardes automatiques
// de la base sont stockées ("<prefix>/backups/").
func BackupPrefix() string {
	if defaultS3 == nil {
		return "backups/"
	}
	prefix := strings.TrimPrefix(defaultS3.prefix, "/")
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix + "backups/"
}
