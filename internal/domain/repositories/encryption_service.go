package repositories

import "github.com/rios0rios0/aisync/internal/domain/entities"

// EncryptionService defines the contract for encrypting and decrypting files using age.
//
// It enforces the post-quantum policy AGE_PQC_REQUIRED sets, as the age command does:
// under ALLOW_ONLY_DECRYPT it refuses to encrypt to a classic key, and under YES it
// also refuses to decrypt a file encrypted to one.
type EncryptionService interface {
	// GenerateKey creates a new age key pair of the given kind, writes the identity to
	// outputPath, and returns the public key (recipient) string. It refuses a classic
	// key when the post-quantum policy refuses to encrypt to one.
	GenerateKey(outputPath string, kind entities.KeyKind) (publicKey string, err error)

	// ImportKey copies an existing age identity file from sourcePath to destPath,
	// validating that it contains a valid age identity.
	ImportKey(sourcePath, destPath string) error

	// ImportKeyContent writes raw age identity content to destPath after
	// validating that it parses as a valid age identity. Used by import
	// flows that obtain the key from a non-file source (e.g. 1Password)
	// so the secret never lives in a temporary file on disk.
	ImportKeyContent(content []byte, destPath string) error

	// ExportPublicKey reads an age identity file and returns the corresponding
	// public key (recipient) string, of either kind: post-quantum or X25519.
	ExportPublicKey(identityPath string) (string, error)

	// ExportPublicKeyContent returns the public key (recipient) string of raw age
	// identity content, of either kind, so an identity from a non-file source can
	// be checked before it is written anywhere.
	ExportPublicKeyContent(content []byte) (string, error)

	// Encrypt encrypts plaintext bytes for the given age recipients, which must
	// all be post-quantum or all be X25519: age refuses a mix of the two.
	Encrypt(plaintext []byte, recipients []string) ([]byte, error)

	// Decrypt decrypts ciphertext bytes using the identity at the given path.
	Decrypt(ciphertext []byte, identityPath string) ([]byte, error)

	// PostQuantumPolicy returns the post-quantum policy AGE_PQC_REQUIRED sets, the
	// one GenerateKey, Encrypt and Decrypt enforce; an invalid value is an error.
	PostQuantumPolicy() (entities.PostQuantumPolicy, error)
}
