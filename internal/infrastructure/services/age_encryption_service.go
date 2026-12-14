package services

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
)

// hybridRecipientPrefix starts every post-quantum hybrid recipient (ML-KEM-768 + X25519); any
// other "age1" recipient is a classic X25519 one.
const hybridRecipientPrefix = "age1pq1"

// AgeEncryptionService implements EncryptionService using the age encryption library.
type AgeEncryptionService struct{}

// NewAgeEncryptionService creates a new AgeEncryptionService.
func NewAgeEncryptionService() *AgeEncryptionService {
	return &AgeEncryptionService{}
}

// GenerateKey creates a new age X25519 key pair, writes the identity to outputPath,
// and returns the public key (recipient) string.
//
// age v1.4.0 deprecates X25519 in favour of post-quantum hybrid keys, but X25519 is kept
// on purpose: age refuses to encrypt to a mix of post-quantum and classic recipients, so
// one device holding a hybrid key would lock every existing X25519 device out of the
// encrypted files. Moving to hybrid keys needs every device to re-key at the same time.
// Every other method takes either kind, so a hybrid identity made elsewhere, such as by
// age-keygen, can already be imported, exported, encrypted to and decrypted with.
func (s *AgeEncryptionService) GenerateKey(outputPath string) (string, error) {
	identity, err := age.GenerateX25519Identity() //nolint:staticcheck // X25519 kept for existing keys, see above
	if err != nil {
		return "", fmt.Errorf("failed to generate age identity: %w", err)
	}

	if err = os.MkdirAll(filepath.Dir(outputPath), 0700); err != nil {
		return "", fmt.Errorf("failed to create directory for identity file: %w", err)
	}

	content := fmt.Sprintf(
		"# created: age identity\n# public key: %s\n%s\n",
		identity.Recipient().String(),
		identity.String(),
	)

	if err = os.WriteFile(outputPath, []byte(content), 0600); err != nil {
		return "", fmt.Errorf("failed to write identity file: %w", err)
	}

	return identity.Recipient().String(), nil
}

// ImportKey copies an existing age identity file from sourcePath to destPath,
// validating that it contains a valid age identity.
func (s *AgeEncryptionService) ImportKey(sourcePath, destPath string) error {
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return fmt.Errorf("failed to read source identity file: %w", err)
	}

	if err = s.writeIdentity(data, destPath, sourcePath); err != nil {
		return err
	}

	return nil
}

// ImportKeyContent writes raw age identity content to destPath after
// validating it parses. Mirrors ImportKey but skips the source-file
// read so callers that obtain the key from a non-file source (e.g.
// the 1Password CLI) don't need to stage it on disk first.
func (s *AgeEncryptionService) ImportKeyContent(content []byte, destPath string) error {
	return s.writeIdentity(content, destPath, "in-memory content")
}

// writeIdentity validates that data parses as a non-empty age identity
// list and writes it to destPath with 0600 perms, creating the
// containing directory if needed. The source argument identifies the
// origin of data (e.g. a file path or "in-memory content") so error
// messages stay accurate regardless of which call site invoked it.
func (s *AgeEncryptionService) writeIdentity(data []byte, destPath, source string) error {
	identities, err := age.ParseIdentities(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to parse age identity from %s: %w", source, err)
	}
	if len(identities) == 0 {
		return fmt.Errorf("no valid age identities found in %s", source)
	}

	if err = os.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
		return fmt.Errorf("failed to create directory for identity file: %w", err)
	}

	if err = os.WriteFile( //nolint:gosec // destPath is cleaned via filepath.Clean
		filepath.Clean(destPath),
		data,
		0600,
	); err != nil {
		return fmt.Errorf("failed to write identity file: %w", err)
	}

	return nil
}

// ExportPublicKey reads an age identity file and returns the corresponding
// public key (recipient) string, of either kind: "age1pq1..." for a post-quantum
// hybrid identity, "age1..." for a classic X25519 one.
func (s *AgeEncryptionService) ExportPublicKey(identityPath string) (string, error) {
	data, err := os.ReadFile(identityPath)
	if err != nil {
		return "", fmt.Errorf("failed to read identity file: %w", err)
	}

	identities, err := age.ParseIdentities(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("failed to parse age identity: %w", err)
	}
	if len(identities) == 0 {
		return "", fmt.Errorf("no valid age identities found in %s", identityPath)
	}

	switch identity := identities[0].(type) {
	case *age.HybridIdentity:
		return identity.Recipient().String(), nil
	case *age.X25519Identity:
		return identity.Recipient().String(), nil
	default:
		return "", fmt.Errorf("identity in %s is neither a post-quantum nor an X25519 identity", identityPath)
	}
}

// Encrypt encrypts plaintext bytes for the given age recipients, each either a
// post-quantum hybrid one or a classic X25519 one. age refuses a mix of the two
// kinds, so the recipients of one call must all share a kind.
func (s *AgeEncryptionService) Encrypt(plaintext []byte, recipients []string) ([]byte, error) {
	if len(recipients) == 0 {
		return nil, errors.New("at least one recipient is required for encryption")
	}

	parsedRecipients := make([]age.Recipient, 0, len(recipients))
	for _, r := range recipients {
		recipient, err := parseRecipient(r)
		if err != nil {
			return nil, fmt.Errorf("failed to parse recipient '%s': %w", r, err)
		}
		parsedRecipients = append(parsedRecipients, recipient)
	}

	var buf bytes.Buffer
	writer, err := age.Encrypt(&buf, parsedRecipients...)
	if err != nil {
		return nil, fmt.Errorf("failed to create age encryption writer: %w", err)
	}

	if _, err = writer.Write(plaintext); err != nil {
		return nil, fmt.Errorf("failed to write plaintext to age encryption writer: %w", err)
	}

	if err = writer.Close(); err != nil {
		return nil, fmt.Errorf("failed to finalize age encryption: %w", err)
	}

	return buf.Bytes(), nil
}

// Decrypt decrypts ciphertext bytes using the identity at the given path.
func (s *AgeEncryptionService) Decrypt(ciphertext []byte, identityPath string) ([]byte, error) {
	data, err := os.ReadFile(identityPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read identity file for decryption: %w", err)
	}

	identities, err := age.ParseIdentities(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse age identity for decryption: %w", err)
	}
	if len(identities) == 0 {
		return nil, fmt.Errorf("no valid age identities found in %s", identityPath)
	}

	reader, err := age.Decrypt(bytes.NewReader(ciphertext), identities...)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt ciphertext: %w", err)
	}

	decrypted, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read decrypted data: %w", err)
	}

	return decrypted, nil
}

// parseRecipient parses a recipient of either kind: a post-quantum hybrid one, which
// age-keygen makes by default since age v1.4.0, or a classic X25519 one, kept for the
// keys made before.
func parseRecipient(s string) (age.Recipient, error) {
	if strings.HasPrefix(s, hybridRecipientPrefix) {
		recipient, err := age.ParseHybridRecipient(s)
		if err != nil {
			return nil, err
		}

		return recipient, nil
	}

	recipient, err := age.ParseX25519Recipient(s) //nolint:staticcheck // X25519 kept for existing keys, see GenerateKey
	if err != nil {
		return nil, err
	}

	return recipient, nil
}
