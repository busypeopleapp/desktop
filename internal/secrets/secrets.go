// Package secrets keeps the end-to-end encryption secrets of the page (the
// device's keys, its key packages, the backup's record), as web's key vault
// does in a browser: the page sees its records, the disk only ciphertext.
// The records live in a file (e2ee.json beside workspaces.json), each one
// sealed with AES-256-GCM under a key kept in the system's keychain, and
// bound to its name. Every workspace of the app shares them: the app is one
// device per server, as a browser is.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// KeyAccount is the keychain's account of the key that seals the records.
const KeyAccount = "e2ee-records-key"

// Keychain keeps the sealing key (the app's keychain, by account).
type Keychain interface {
	Get(account string) (string, error)
	Set(account, value string) error
}

// Store is the Wails service of the page's encryption secrets.
type Store struct {
	path     string
	keys     Keychain
	notFound func(error) bool
	log      *slog.Logger

	mu   sync.Mutex
	aead cipher.AEAD
}

// New makes the store of the records kept at path. notFound tells the
// keychain's answer for an account it doesn't hold.
func New(path string, keys Keychain, notFound func(error) bool, log *slog.Logger) *Store {
	return &Store{path: path, keys: keys, notFound: notFound, log: log}
}

// Get returns a record, nil if there is none (or none this keychain's key
// opens: the secrets are then lost, as a browser's cleared data).
func (s *Store) Get(name string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.read()
	if err != nil {
		return nil, err
	}
	sealed, ok := records[name]
	if !ok {
		return nil, nil
	}
	aead, err := s.sealer()
	if err != nil {
		return nil, err
	}
	size := aead.NonceSize()
	if len(sealed) < size {
		s.log.Warn("an encryption record is damaged", "record", name)
		return nil, nil
	}
	value, err := aead.Open(nil, sealed[:size], sealed[size:], []byte(name))
	if err != nil {
		s.log.Warn("an encryption record can't be opened", "record", name, "error", err)
		return nil, nil
	}
	return value, nil
}

// Put keeps a record, replacing the one of that name.
func (s *Store) Put(name string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.read()
	if err != nil {
		return err
	}
	aead, err := s.sealer()
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	records[name] = aead.Seal(nonce, nonce, value, []byte(name))
	return s.write(records)
}

// Remove forgets a record.
func (s *Store) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	records, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := records[name]; !ok {
		return nil
	}
	delete(records, name)
	return s.write(records)
}

// sealer returns the AEAD of the keychain's key, made on first use; the
// caller holds mu.
func (s *Store) sealer() (cipher.AEAD, error) {
	if s.aead != nil {
		return s.aead, nil
	}
	key, err := s.key()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	s.aead, err = cipher.NewGCM(block)
	return s.aead, err
}

// key returns the sealing key, made and kept in the keychain the first
// time.
func (s *Store) key() ([]byte, error) {
	encoded, err := s.keys.Get(KeyAccount)
	if err == nil {
		key, derr := base64.StdEncoding.DecodeString(encoded)
		if derr == nil && len(key) == 32 {
			return key, nil
		}
		return nil, errors.New("the keychain's encryption records key is damaged")
	}
	if !s.notFound(err) {
		return nil, fmt.Errorf("failed to read the encryption records key: %w", err)
	}
	key := make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		return nil, err
	}
	if err = s.keys.Set(KeyAccount, base64.StdEncoding.EncodeToString(key)); err != nil {
		return nil, fmt.Errorf("failed to keep the encryption records key: %w", err)
	}
	return key, nil
}

// read reads the records' file; none yet is no record.
func (s *Store) read() (map[string][]byte, error) {
	records := map[string][]byte{}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return records, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("failed to read the encryption records: %w", err)
	}
	return records, nil
}

// write writes the records' file, replacing it at once.
func (s *Store) write(records map[string][]byte) error {
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err = os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
