package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/boris22100/galaxie/internal/scanner"
	"github.com/boris22100/galaxie/internal/storage"
)

// Plafond d'un fichier téléversé via /api/v1/admin/upload. Le corps de la
// requête est déjà plafonné par limitBody (main.go) avec la même valeur.
const maxUploadFileBytes = 512 << 20 // 512 Mo

// sanitizeLibraryRelPath normalise un chemin relatif de bibliothèque fourni
// par le client (champ "path" du formulaire ou nom de fichier) :
//   - backslashes convertis en slashes ;
//   - traversée neutralisée : path.Clean sur un chemin forcé à la racine
//     fait retomber "../../etc/passwd" sur "etc/passwd" (jamais au-dessus) ;
//   - segments vides et chemins cachés racine rejetés.
func sanitizeLibraryRelPath(p string) (string, error) {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p == "" {
		return "", errors.New("chemin vide")
	}
	cleaned := path.Clean("/" + p)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." {
		return "", errors.New("chemin invalide")
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("segment de chemin invalide : %q", seg)
		}
	}
	return cleaned, nil
}

// handleAdminUpload téléverse un fichier audio vers la bibliothèque :
//   - stockage S3 actif → PutLibraryObject (préfixe bibliothèque du bucket) ;
//   - sinon → écriture sous GALAXIE_MUSIC_DIR.
//
// Le fichier est d'abord reçu dans un fichier temporaire (le multipart est
// streamé, rien n'est chargé en mémoire), ce qui permet de valider
// l'extension et la taille avant d'écrire dans la destination finale.
// La route est sous /api/v1/admin/ : le middleware n'y laisse entrer que
// les administrateurs.
func (s *Server) handleAdminUpload(w http.ResponseWriter, r *http.Request) {
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "multipart/form-data attendu", http.StatusBadRequest)
		return
	}

	var (
		destRel  string
		filename string
		tmpFile  *os.File
		written  int64
	)
	tmpPath := ""
	cleanup := func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}
	defer cleanup()

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, "multipart illisible", http.StatusBadRequest)
			return
		}
		switch part.FormName() {
		case "path":
			b, err := io.ReadAll(io.LimitReader(part, 1024))
			_ = part.Close()
			if err != nil {
				http.Error(w, "champ path illisible", http.StatusBadRequest)
				return
			}
			destRel = strings.TrimSpace(string(b))
		case "file":
			if filename == "" {
				filename = filepath.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
			}
			if tmpFile != nil {
				// Un seul fichier par requête : le client envoie les
				// fichiers un par un.
				_ = part.Close()
				continue
			}
			tf, err := os.CreateTemp("", "galaxie-upload-*")
			if err != nil {
				http.Error(w, "fichier temporaire impossible", http.StatusInternalServerError)
				return
			}
			tmpFile = tf
			tmpPath = tf.Name()
			n, err := io.Copy(tf, part)
			_ = part.Close()
			_ = tf.Close()
			if err != nil {
				http.Error(w, "réception interrompue", http.StatusBadRequest)
				return
			}
			written = n
			if written > maxUploadFileBytes {
				http.Error(w, "fichier trop volumineux (512 Mo max)", http.StatusRequestEntityTooLarge)
				return
			}
		default:
			_ = part.Close()
		}
	}

	if tmpPath == "" {
		http.Error(w, "champ \"file\" manquant", http.StatusBadRequest)
		return
	}
	if written == 0 {
		http.Error(w, "fichier vide", http.StatusBadRequest)
		return
	}

	// Destination : champ path sinon nom de fichier, sanitisé, extension
	// audio obligatoire (même liste que le scanner). Si path désigne un
	// dossier (suffixe "/"), le nom du fichier lui est joint.
	if destRel == "" {
		destRel = filename
	} else if strings.HasSuffix(destRel, "/") {
		if filename == "" {
			http.Error(w, "champ path : dossier sans nom de fichier", http.StatusBadRequest)
			return
		}
		destRel += filename
	}
	destRel, err = sanitizeLibraryRelPath(destRel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !scanner.IsAudioExt(path.Ext(destRel)) {
		http.Error(w, "extension non audio (mp3, flac, ogg, opus, m4a, wav, aac…)", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()

	if storage.IsS3Enabled() {
		if err := storage.PutLibraryObject(ctx, destRel, tmpPath); err != nil {
			http.Error(w, "téléversement S3 impossible : "+err.Error(), http.StatusInternalServerError)
			return
		}
	} else {
		if err := s.writeLocalLibraryFile(destRel, tmpPath); err != nil {
			http.Error(w, "écriture impossible : "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	cleanup()
	writeJSON(w, map[string]any{
		"status": "ok",
		"path":   destRel,
		"bytes":  written,
	})
}

// writeLocalLibraryFile copie le fichier temporaire sous GALAXIE_MUSIC_DIR
// en respectant le chemin relatif sanitisé. Le dossier parent est résolu
// (EvalSymlinks) pour ne pas suivre un lien symbolique hors bibliothèque.
func (s *Server) writeLocalLibraryFile(relPath, tmpPath string) error {
	if s.MusicDir == "" {
		return errors.New("GALAXIE_MUSIC_DIR non configuré")
	}
	if err := os.MkdirAll(s.MusicDir, 0755); err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(s.MusicDir)
	if err != nil {
		return err
	}
	dest := filepath.Join(root, filepath.FromSlash(relPath))
	parent := filepath.Dir(dest)
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		// Crée les dossiers intermédiaires (Artiste/Album) puis re-résous.
		if mkErr := os.MkdirAll(parent, 0755); mkErr != nil {
			return mkErr
		}
		if resolvedParent, err = filepath.EvalSymlinks(parent); err != nil {
			return err
		}
	}
	rel, err := filepath.Rel(root, resolvedParent)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("destination hors bibliothèque")
	}
	dest = filepath.Join(resolvedParent, filepath.Base(dest))

	src, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, src); err != nil {
		_ = os.Remove(dest)
		return err
	}
	return nil
}
