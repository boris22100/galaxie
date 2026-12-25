// Package backup implémente la sauvegarde automatique de la base SQLite
// vers le stockage S3 (optionnel, actif uniquement quand S3 est configuré).
//
// Variables d'environnement :
//   - GALAXIE_BACKUP_S3         "0" pour désactiver (défaut : actif si S3)
//   - GALAXIE_BACKUP_INTERVAL   durée Go, défaut "24h" ("0"/"off" = désactivé)
//   - GALAXIE_BACKUP_RETENTION  nombre de sauvegardes conservées, défaut 7
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/boris22100/galaxie/internal/storage"
)

// StartS3Backups lance la boucle de sauvegarde en arrière-plan si S3 est
// actif et que la fonctionnalité n'est pas désactivée. Ne bloque jamais :
// une première sauvegarde part immédiatement, puis à chaque intervalle.
func StartS3Backups(db *sql.DB) {
	if db == nil || !storage.IsS3Enabled() {
		return
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GALAXIE_BACKUP_S3"))) {
	case "0", "false", "no":
		log.Printf("Backup S3 automatique désactivé (GALAXIE_BACKUP_S3=0)")
		return
	}

	interval := 24 * time.Hour
	if v := strings.TrimSpace(os.Getenv("GALAXIE_BACKUP_INTERVAL")); v != "" {
		if strings.EqualFold(v, "0") || strings.EqualFold(v, "off") {
			log.Printf("Backup S3 automatique désactivé (GALAXIE_BACKUP_INTERVAL=%s)", v)
			return
		}
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			interval = d
		} else {
			log.Printf("⚠️ GALAXIE_BACKUP_INTERVAL=%q invalide — valeur par défaut conservée (24h)", v)
		}
	}
	retention := retentionFromEnv()

	log.Printf("Backup S3 automatique actif : toutes les %s, %d sauvegardes conservées (préfixe %s)", interval, retention, storage.BackupPrefix())

	go func() {
		runOnce(db, retention)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			runOnce(db, retention)
		}
	}()
}

func retentionFromEnv() int {
	v := strings.TrimSpace(os.Getenv("GALAXIE_BACKUP_RETENTION"))
	if v == "" {
		return 7
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		log.Printf("⚠️ GALAXIE_BACKUP_RETENTION=%q invalide — valeur par défaut conservée (7)", v)
		return 7
	}
	return n
}

// runOnce produit un snapshot SQLite (VACUUM INTO, cohérent à chaud et
// compatible WAL) puis le téléverse vers S3, et applique enfin la
// rétention. Les erreurs sont loguées, jamais fatales.
func runOnce(db *sql.DB, retention int) {
	tmpFile, err := os.CreateTemp("", "galaxie-backup-*.db")
	if err != nil {
		log.Printf("⚠️ Backup S3 : création du fichier temporaire impossible : %v", err)
		return
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	escaped := strings.ReplaceAll(tmpPath, "'", "''")
	if _, err := db.ExecContext(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
		log.Printf("⚠️ Backup S3 : snapshot SQLite impossible : %v", err)
		return
	}

	key := storage.BackupPrefix() + fmt.Sprintf("galaxie-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
	if err := storage.PutObject(ctx, key, tmpPath); err != nil {
		log.Printf("⚠️ Backup S3 : téléversement échoué : %v", err)
		return
	}
	log.Printf("☁️ Backup S3 : sauvegarde envoyée (%s)", key)

	applyRetention(ctx, retention)
}

// applyRetention supprime les sauvegardes S3 au-delà du quota conservé.
func applyRetention(ctx context.Context, retention int) {
	objs, err := storage.ListPrefix(ctx, storage.BackupPrefix())
	if err != nil {
		log.Printf("⚠️ Backup S3 : rétention impossible (listing échoué) : %v", err)
		return
	}
	for _, key := range keysToDelete(objs, retention) {
		if err := storage.RemoveObject(ctx, key); err != nil {
			log.Printf("⚠️ Backup S3 : suppression de %s impossible : %v", key, err)
		} else {
			log.Printf("☁️ Backup S3 : ancienne sauvegarde supprimée (%s)", key)
		}
	}
}

// keysToDelete retourne les clés de sauvegardes à supprimer : ne considère
// que les fichiers .db du préfixe, les trie du plus récent au plus ancien
// et retourne tout ce qui dépasse keep. Les autres objets (éventuels) du
// préfixe ne sont jamais touchés. Fonction pure, testée sans S3.
func keysToDelete(objs []storage.ObjectInfo, keep int) []string {
	if keep < 1 {
		keep = 1
	}
	var backups []storage.ObjectInfo
	for _, o := range objs {
		if strings.HasSuffix(o.Key, ".db") {
			backups = append(backups, o)
		}
	}
	sort.SliceStable(backups, func(i, j int) bool {
		if !backups[i].LastModified.Equal(backups[j].LastModified) {
			return backups[i].LastModified.After(backups[j].LastModified)
		}
		return backups[i].Key < backups[j].Key
	})
	var out []string
	for i, o := range backups {
		if i >= keep {
			out = append(out, o.Key)
		}
	}
	return out
}
