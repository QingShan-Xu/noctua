package sync

import (
	"crypto/rand"
	"errors"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

// Envelope v1 fixes the KDF cost locally so untrusted headers cannot set it.
// Each object has an independent salt and nonce. The application supplies
// authenticated context (object type and, for assets, the expected digest).
const magic = "NCT1"
const saltSize = 16
const headerSize = len(magic) + saltSize + chacha20poly1305.NonceSizeX

func derive(pass, salt []byte) []byte {
	return argon2.IDKey(pass, salt, 3, 64*1024, 4, chacha20poly1305.KeySize)
}

func Encrypt(pass, plain []byte, scope string) ([]byte, error) {
	if len(pass) == 0 {
		return nil, errors.New("empty passphrase")
	}
	buf := make([]byte, headerSize, headerSize+len(plain)+chacha20poly1305.Overhead)
	copy(buf, magic)
	if _, err := rand.Read(buf[len(magic):]); err != nil {
		return nil, err
	}
	key := derive(pass, buf[len(magic):len(magic)+saltSize])
	defer clear(key)
	box, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	return box.Seal(buf, buf[len(magic)+saltSize:], plain, []byte(magic+scope)), nil
}

func Decrypt(pass, data []byte, scope string) ([]byte, error) {
	if len(pass) == 0 || len(data) < headerSize+chacha20poly1305.Overhead || string(data[:len(magic)]) != magic {
		return nil, errors.New("invalid encrypted envelope")
	}
	key := derive(pass, data[len(magic):len(magic)+saltSize])
	defer clear(key)
	box, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	return box.Open(nil, data[len(magic)+saltSize:headerSize], data[headerSize:], []byte(magic+scope))
}
