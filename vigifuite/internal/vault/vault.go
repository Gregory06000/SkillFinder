// Package vault enregistre les données de l'utilisateur dans un fichier local
// chiffré (AES-256-GCM). Rien n'est jamais écrit en clair sur le disque.
//
// La clé vient, au choix :
//   - d'un fichier de clé aléatoire créé au premier lancement (par défaut), lié
//     au compte Windows par DPAPI, ou réservé à l'utilisateur (droits 0600)
//     sur macOS et Linux ;
//   - d'une phrase secrète fournie par l'utilisateur, dérivée par PBKDF2.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	formatName    = "vigifuite"
	formatVersion = 1
	keySize       = 32
	// Recommandation OWASP pour PBKDF2-HMAC-SHA256.
	defaultIterations = 600_000
	// Au-delà, un fichier piégé pourrait bloquer le démarrage.
	maxIterations = 20_000_000

	kdfKeyFile = "keyfile"
	kdfPBKDF2  = "pbkdf2-sha256"

	vaultFile = "coffre.json"
	keyFile   = "coffre.cle"
	keyPrefix = "vigifuite-cle-v1"
	rawKey    = "brute" // clé enregistrée telle quelle, protégée par les droits du fichier
)

// Erreurs que l'application traduit en message d'aide.
var (
	ErrPassphraseNeeded = errors.New("ce coffre est protégé par une phrase secrète : définissez VIGIFUITE_PASSPHRASE")
	ErrCannotDecrypt    = errors.New("le coffre ne peut pas être déchiffré : la phrase secrète ou le fichier de clé ne correspond pas, ou le fichier est endommagé")
	ErrKeyMissing       = errors.New("le coffre existe mais son fichier de clé est introuvable")
)

// Options indique où se trouve le coffre et comment l'ouvrir.
type Options struct {
	Dir        string
	KeyFile    string // facultatif : emplacement du fichier de clé
	Passphrase string // facultatif : remplace le fichier de clé
}

type kdfHeader struct {
	Name       string `json:"name"`
	Iterations int    `json:"iterations,omitempty"`
	Salt       []byte `json:"salt,omitempty"`
}

type envelope struct {
	Format  string    `json:"format"`
	Version int       `json:"version"`
	KDF     kdfHeader `json:"kdf"`
	Nonce   []byte    `json:"nonce"`
	Data    []byte    `json:"data"`
}

// Vault est un coffre ouvert.
type Vault struct {
	mu      sync.Mutex
	path    string
	keyPath string
	keyMode string // protection de la clé : dpapi ou brute
	kdf     kdfHeader
	aead    cipher.AEAD
	content []byte // contenu déchiffré à l'ouverture ; nil pour un coffre neuf
}

// Open ouvre le coffre, ou prépare un coffre neuf s'il n'existe pas encore.
func Open(opts Options) (*Vault, error) {
	if err := os.MkdirAll(opts.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("création du dossier de données : %w", err)
	}
	v := &Vault{path: filepath.Join(opts.Dir, vaultFile), keyPath: opts.KeyFile}
	if v.keyPath == "" {
		v.keyPath = filepath.Join(opts.Dir, keyFile)
	}

	env, aead, plain, err := v.load(opts.Passphrase)
	if err != nil {
		return nil, err
	}
	v.content = plain

	// Clé des prochaines écritures. Si l'utilisateur vient d'ajouter une phrase
	// secrète à un coffre existant, la prochaine écriture le rechiffre avec elle.
	switch {
	case env != nil && (opts.Passphrase == "" || env.KDF.Name == kdfPBKDF2):
		v.kdf, v.aead = env.KDF, aead
	case opts.Passphrase == "":
		key, err := v.loadOrCreateKey()
		if err != nil {
			return nil, err
		}
		v.kdf = kdfHeader{Name: kdfKeyFile}
		if v.aead, err = newAEAD(key); err != nil {
			return nil, err
		}
	default:
		v.kdf = kdfHeader{Name: kdfPBKDF2, Iterations: defaultIterations, Salt: randomBytes(16)}
		if v.aead, err = deriveAEAD(opts.Passphrase, v.kdf); err != nil {
			return nil, err
		}
		if env != nil {
			if err := v.migrateToPassphrase(plain); err != nil {
				return nil, err
			}
		}
	}
	return v, nil
}

// Content renvoie le contenu lu à l'ouverture, ou nil pour un coffre neuf.
func (v *Vault) Content() []byte { return v.content }

// Protection décrit la protection en place, pour l'afficher à l'utilisateur.
func (v *Vault) Protection() string {
	switch {
	case v.kdf.Name == kdfPBKDF2:
		return "passphrase"
	case v.keyMode != rawKey:
		return v.keyMode
	}
	return "keyfile"
}

// Write chiffre puis enregistre un nouveau contenu. L'écriture est atomique : en
// cas de coupure, l'ancienne ou la nouvelle version subsiste, jamais un mélange.
func (v *Vault) Write(plain []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	env := envelope{Format: formatName, Version: formatVersion, KDF: v.kdf, Nonce: randomBytes(v.aead.NonceSize())}
	env.Data = v.aead.Seal(nil, env.Nonce, plain, env.aad())
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	tmp := v.path + ".tmp"
	if err := writeSynced(tmp, raw); err != nil {
		return fmt.Errorf("écriture du coffre : %w", err)
	}
	if err := os.Rename(v.path, v.backupPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("sauvegarde du coffre précédent : %w", err)
	}
	if err := os.Rename(tmp, v.path); err != nil {
		return fmt.Errorf("remplacement du coffre : %w", err)
	}
	syncDir(filepath.Dir(v.path))
	return nil
}

// Overwrite enregistre un nouveau contenu sans garder trace des précédents. Chaque
// écriture laisse l'ancienne version en secours : la seconde efface celle-ci.
func (v *Vault) Overwrite(plain []byte) error {
	for range 2 {
		if err := v.Write(plain); err != nil {
			return err
		}
	}
	if err := os.Remove(v.damagedPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("effacement de l'ancien coffre endommagé : %w", err)
	}
	return nil
}

func (v *Vault) backupPath() string { return v.path + ".bak" }

// damagedPath est l'endroit où un coffre illisible est mis de côté.
func (v *Vault) damagedPath() string { return v.path + ".endommage" }

// load déchiffre le coffre, ou sa copie de secours si le fichier principal
// manque ou est endommagé.
func (v *Vault) load(passphrase string) (*envelope, cipher.AEAD, []byte, error) {
	env, aead, plain, err := v.decryptFile(v.path, passphrase)
	switch {
	case err == nil:
		return env, aead, plain, nil
	case errors.Is(err, ErrPassphraseNeeded), errors.Is(err, ErrKeyMissing):
		return nil, nil, nil, err
	}
	benv, baead, bplain, berr := v.decryptFile(v.backupPath(), passphrase)
	if berr == nil {
		slog.Warn("coffre principal illisible, reprise de la copie de secours", "cause", err)
		if !errors.Is(err, fs.ErrNotExist) {
			_ = os.Rename(v.path, v.damagedPath())
		}
		return benv, baead, bplain, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		if errors.Is(berr, fs.ErrNotExist) {
			return nil, nil, nil, nil // premier lancement
		}
		return nil, nil, nil, berr
	}
	return nil, nil, nil, err
}

func (v *Vault) decryptFile(path, passphrase string) (*envelope, cipher.AEAD, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Format != formatName {
		return nil, nil, nil, ErrCannotDecrypt
	}
	if env.Version > formatVersion {
		return nil, nil, nil, fmt.Errorf("ce coffre a été créé par une version plus récente de VigiFuite (format %d)", env.Version)
	}

	var aead cipher.AEAD
	switch env.KDF.Name {
	case kdfPBKDF2:
		if passphrase == "" {
			return nil, nil, nil, ErrPassphraseNeeded
		}
		if aead, err = deriveAEAD(passphrase, env.KDF); err != nil {
			return nil, nil, nil, err
		}
	case kdfKeyFile:
		key, err := v.readKey()
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil, fmt.Errorf("%w (%s)", ErrKeyMissing, v.keyPath)
		} else if err != nil {
			return nil, nil, nil, err
		}
		if aead, err = newAEAD(key); err != nil {
			return nil, nil, nil, err
		}
	default:
		return nil, nil, nil, ErrCannotDecrypt
	}
	if len(env.Nonce) != aead.NonceSize() {
		return nil, nil, nil, ErrCannotDecrypt
	}
	plain, err := aead.Open(nil, env.Nonce, env.Data, env.aad())
	if err != nil {
		return nil, nil, nil, ErrCannotDecrypt
	}
	return &env, aead, plain, nil
}

// aad lie l'en-tête au contenu chiffré : modifier l'un invalide l'autre.
func (e envelope) aad() []byte {
	return fmt.Appendf(nil, "%s|%d|%s|%d|%x", e.Format, e.Version, e.KDF.Name, e.KDF.Iterations, e.KDF.Salt)
}

// migrateToPassphrase rechiffre le coffre puis efface l'ancienne clé et la copie
// de secours, qui resterait sinon lisible sans la phrase secrète.
func (v *Vault) migrateToPassphrase(plain []byte) error {
	if err := v.Write(plain); err != nil {
		return err
	}
	for _, p := range []string{v.backupPath(), v.keyPath} {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("suppression de %s : %w", p, err)
		}
	}
	slog.Info("coffre désormais protégé par la phrase secrète")
	return nil
}

// loadOrCreateKey n'est appelée que pour un coffre neuf : une clé manquante alors
// qu'un coffre existe est signalée plus tôt par ErrKeyMissing.
func (v *Vault) loadOrCreateKey() ([]byte, error) {
	key, err := v.readKey()
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	key = randomBytes(keySize)
	mode, blob := rawKey, key
	if protected, err := protectKey(key); err != nil {
		slog.Warn("protection de la clé par le système indisponible", "erreur", err)
	} else if protected != nil {
		mode, blob = keyProtection, protected
	}
	line := strings.Join([]string{keyPrefix, mode, base64.StdEncoding.EncodeToString(blob)}, ":") + "\n"
	if err := os.MkdirAll(filepath.Dir(v.keyPath), 0o700); err != nil {
		return nil, err
	}
	if err := writeSynced(v.keyPath, []byte(line)); err != nil {
		return nil, fmt.Errorf("création du fichier de clé : %w", err)
	}
	v.keyMode = mode
	return key, nil
}

func (v *Vault) readKey() ([]byte, error) {
	path := v.keyPath
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimSpace(string(raw)), ":")
	if len(parts) != 3 || parts[0] != keyPrefix {
		return nil, fmt.Errorf("fichier de clé invalide : %s", path)
	}
	key, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, fmt.Errorf("fichier de clé invalide : %w", err)
	}
	if parts[1] != rawKey {
		if key, err = unprotectKey(parts[1], key); err != nil {
			return nil, fmt.Errorf("la clé est liée à un autre compte utilisateur ou à un autre ordinateur : %w", err)
		}
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("fichier de clé invalide : %s", path)
	}
	v.keyMode = parts[1]
	return key, nil
}

func deriveAEAD(passphrase string, h kdfHeader) (cipher.AEAD, error) {
	if h.Iterations < 1 || h.Iterations > maxIterations || len(h.Salt) == 0 {
		return nil, ErrCannotDecrypt
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, h.Salt, h.Iterations, keySize)
	if err != nil {
		return nil, err
	}
	return newAEAD(key)
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // ne renvoie jamais d'erreur depuis Go 1.24
	return b
}

func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// syncDir rend le renommage durable sur les systèmes qui le permettent.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
