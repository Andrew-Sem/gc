package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
)

var ErrWrongMasterKey = errors.New("the master key does not open the secrets")

type secrets struct {
	aead   cipher.AEAD
	values map[string]string
}

// MasterKey is the SHA-256 of fromEnvironment when it is set. Otherwise it is the 32 bytes in the
// key file next to the journal, made on first use.
func MasterKey(journalPath, fromEnvironment string) ([32]byte, error) {
	if fromEnvironment != "" {
		return sha256.Sum256([]byte(fromEnvironment)), nil
	}
	var key [32]byte
	path := KeyFile(journalPath)
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		rand.Read(key[:])
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return key, err
		}
		if _, err := file.Write(key[:]); err != nil {
			file.Close()
			return key, err
		}
		return key, file.Close()
	}
	if err != nil {
		return key, err
	}
	if len(content) != len(key) {
		return key, fmt.Errorf("the key file holds %d bytes, not %d", len(content), len(key))
	}
	copy(key[:], content)
	return key, nil
}

func KeyFile(journalPath string) string {
	return journalPath + ".key"
}

// UnlockSecrets opens the secret store with the master key. It fails, changing nothing, when any
// saved secret does not open with it.
func (j *Journal) UnlockSecrets(key [32]byte) error {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	rows, err := j.db.Query("SELECT name, value FROM secrets")
	if err != nil {
		return err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var name string
		var sealed []byte
		if err := rows.Scan(&name, &sealed); err != nil {
			return err
		}
		if len(sealed) < aead.NonceSize() {
			return ErrWrongMasterKey
		}
		plain, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], []byte(name))
		if err != nil {
			return ErrWrongMasterKey
		}
		values[name] = string(plain)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	j.mu.Lock()
	j.secrets = &secrets{aead: aead, values: values}
	j.mu.Unlock()
	return nil
}

func (j *Journal) Secret(name string) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.secrets == nil {
		return ""
	}
	return j.secrets.values[name]
}

// SetSecrets saves the values together; an empty value removes the secret.
func (j *Journal) SetSecrets(values map[string]string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.secrets == nil {
		j.onWriteFailure(errors.New("the secrets are locked"))
		return
	}
	if err := j.writeSecrets(values); err != nil {
		j.onWriteFailure(err)
		return
	}
	for name, value := range values {
		if value == "" {
			delete(j.secrets.values, name)
		} else {
			j.secrets.values[name] = value
		}
	}
}

func (j *Journal) writeSecrets(values map[string]string) error {
	if err := j.sameFile(); err != nil {
		return err
	}
	tx, err := j.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for name, value := range maps.All(values) {
		if value == "" {
			if _, err := tx.Exec("DELETE FROM secrets WHERE name = ?", name); err != nil {
				return err
			}
			continue
		}
		nonce := make([]byte, j.secrets.aead.NonceSize())
		rand.Read(nonce)
		sealed := j.secrets.aead.Seal(nonce, nonce, []byte(value), []byte(name))
		if _, err := tx.Exec("INSERT INTO secrets (name, value) VALUES (?, ?) ON CONFLICT(name) DO UPDATE SET value = excluded.value", name, sealed); err != nil {
			return err
		}
	}
	return tx.Commit()
}
