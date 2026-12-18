package doubles

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
)

const (
	// fakeCiphertextHeader starts every FakeAgeService "ciphertext", followed
	// by the comma-separated recipients it was encrypted to.
	fakeCiphertextHeader = "fake-age:"
	// fakeIdentityPrefix starts an identity file FakeAgeService reads,
	// followed by the recipient the identity answers to.
	fakeIdentityPrefix = "fake-age-identity:"
	// fakePostQuantumPrefix marks a post-quantum recipient, as in age.
	fakePostQuantumPrefix = "age1pq1"
	// fakeBundleHeader starts the plaintext of a FakeBundleService bundle,
	// followed by the bundle's original name.
	fakeBundleHeader = "fake-bundle:"
	// fakeBundleNameLength is how many hex digits a bundle name has, as
	// with the real service.
	fakeBundleNameLength = 16
	// fakeGeneratedKeyBytes is how many bytes of a digest name a generated
	// recipient.
	fakeGeneratedKeyBytes = 4
	// fakeIdentityMode is the permission of an identity file.
	fakeIdentityMode os.FileMode = 0o600
)

// FakeIdentity is the content of an identity file FakeAgeService reads as
// the key that answers to recipient.
func FakeIdentity(recipient string) []byte {
	return []byte(fakeIdentityPrefix + recipient + "\n")
}

// FakeAgeService is an in-memory stand-in for age: a ciphertext names the
// recipients it was encrypted to, and an identity file written with
// FakeIdentity opens it only when its recipient is one of them. Domain tests
// use it to check which key opens which file without real cryptography. Like
// age, it refuses to encrypt to a mix of post-quantum and classic recipients,
// and it enforces Policy as the real service enforces AGE_PQC_REQUIRED.
type FakeAgeService struct {
	// Policy is the post-quantum policy it enforces; empty is ALLOW_INSECURE.
	Policy entities.PostQuantumPolicy
	// EncryptErrAfter, when positive, fails every Encrypt call after that
	// many have succeeded.
	EncryptErrAfter int
	EncryptCalls    int
	DecryptCalls    int
}

// GenerateKey writes an identity for a recipient of the given kind derived from
// outputPath.
func (s *FakeAgeService) GenerateKey(outputPath string, kind entities.KeyKind) (string, error) {
	if kind == entities.ClassicKey && !s.policy().AllowsClassicEncryption() {
		return "", errors.New("fake age: refusing to generate a classic key")
	}
	sum := sha256.Sum256([]byte(outputPath))
	recipient := "age1generated" + hex.EncodeToString(sum[:fakeGeneratedKeyBytes])
	if kind == entities.PostQuantumKey {
		recipient = fakePostQuantumPrefix + "generated" + hex.EncodeToString(sum[:fakeGeneratedKeyBytes])
	}
	return recipient, os.WriteFile(outputPath, FakeIdentity(recipient), fakeIdentityMode)
}

// PostQuantumPolicy returns Policy, ALLOW_INSECURE when it is empty.
func (s *FakeAgeService) PostQuantumPolicy() (entities.PostQuantumPolicy, error) {
	return s.policy(), nil
}

func (s *FakeAgeService) policy() entities.PostQuantumPolicy {
	if s.Policy == "" {
		return entities.PostQuantumAllowInsecure
	}
	return s.Policy
}

// ImportKey copies an identity file after checking it is one.
func (s *FakeAgeService) ImportKey(sourcePath, destPath string) error {
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		return err
	}
	return s.ImportKeyContent(content, destPath)
}

// ImportKeyContent writes an identity after checking it is one.
func (s *FakeAgeService) ImportKeyContent(content []byte, destPath string) error {
	if _, err := fakeRecipientOf(content); err != nil {
		return err
	}
	//nolint:gosec // a test double: destPath is the test's own temp file, content the identity it hands over
	return os.WriteFile(destPath, content, fakeIdentityMode)
}

// ExportPublicKey returns the recipient the identity at identityPath answers to.
func (s *FakeAgeService) ExportPublicKey(identityPath string) (string, error) {
	content, err := os.ReadFile(identityPath)
	if err != nil {
		return "", err
	}
	return fakeRecipientOf(content)
}

// ExportPublicKeyContent returns the recipient an identity answers to.
func (s *FakeAgeService) ExportPublicKeyContent(content []byte) (string, error) {
	return fakeRecipientOf(content)
}

// Encrypt returns a ciphertext naming recipients.
func (s *FakeAgeService) Encrypt(plaintext []byte, recipients []string) ([]byte, error) {
	s.EncryptCalls++
	if s.EncryptErrAfter > 0 && s.EncryptCalls > s.EncryptErrAfter {
		return nil, errors.New("fake age: encryption failed")
	}
	if len(recipients) == 0 {
		return nil, errors.New("fake age: at least one recipient is required")
	}
	postQuantum := 0
	for _, recipient := range recipients {
		if !strings.HasPrefix(recipient, "age1") || strings.ContainsAny(recipient, ",\n") {
			return nil, fmt.Errorf("fake age: malformed recipient %q", recipient)
		}
		if strings.HasPrefix(recipient, fakePostQuantumPrefix) {
			postQuantum++
		}
	}
	if postQuantum != 0 && postQuantum != len(recipients) {
		return nil, errors.New("fake age: cannot mix post-quantum and classic recipients")
	}
	if postQuantum != len(recipients) && !s.policy().AllowsClassicEncryption() {
		return nil, errors.New("fake age: refusing to encrypt to recipients that are not post-quantum")
	}
	header := fakeCiphertextHeader + strings.Join(recipients, ",")
	return []byte(header + "\n" + base64.StdEncoding.EncodeToString(plaintext)), nil
}

// Decrypt opens a ciphertext when the identity's recipient is one of its own.
func (s *FakeAgeService) Decrypt(ciphertext []byte, identityPath string) ([]byte, error) {
	s.DecryptCalls++
	recipient, err := s.ExportPublicKey(identityPath)
	if err != nil {
		return nil, err
	}
	recipients, err := FakeRecipientsOf(ciphertext)
	if err != nil {
		return nil, err
	}
	if !s.policy().AllowsClassicDecryption() && !strings.HasPrefix(recipients[0], fakePostQuantumPrefix) {
		return nil, errors.New("fake age: refusing to decrypt a file that is not encrypted to post-quantum recipients")
	}
	if !slices.Contains(recipients, recipient) {
		return nil, errors.New("fake age: no identity matched any of the recipients")
	}
	_, body, _ := strings.Cut(string(ciphertext), "\n")
	return base64.StdEncoding.DecodeString(body)
}

// FakeRecipientsOf returns the recipients a FakeAgeService ciphertext was
// encrypted to.
func FakeRecipientsOf(ciphertext []byte) ([]string, error) {
	header, _, found := strings.Cut(string(ciphertext), "\n")
	list, isCiphertext := strings.CutPrefix(header, fakeCiphertextHeader)
	if !found || !isCiphertext {
		return nil, errors.New("fake age: not a ciphertext")
	}
	return strings.Split(list, ","), nil
}

func fakeRecipientOf(identity []byte) (string, error) {
	recipient, ok := strings.CutPrefix(strings.TrimSpace(string(identity)), fakeIdentityPrefix)
	if !ok || recipient == "" {
		return "", errors.New("fake age: not an identity")
	}
	return recipient, nil
}

// FakeBundleService is a stand-in for the bundle service on top of a
// FakeAgeService: a bundle is a ciphertext whose plaintext is
// FakeBundlePlaintext's, and its name is an HMAC of the original name keyed
// by the recipient of the identity, so another key gives another name, as
// with the real service.
type FakeBundleService struct {
	Encryption *FakeAgeService
}

// FakeBundlePlaintext is the plaintext of a bundle of originalName.
func FakeBundlePlaintext(originalName string) []byte {
	return []byte(fakeBundleHeader + originalName + "\npayload of " + originalName)
}

// HashName names a bundle of sourceDirName for the key at identityPath.
func (s *FakeBundleService) HashName(sourceDirName, identityPath string) (string, error) {
	recipient, err := s.Encryption.ExportPublicKey(identityPath)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, []byte(recipient))
	_, _ = mac.Write([]byte(sourceDirName))
	return hex.EncodeToString(mac.Sum(nil))[:fakeBundleNameLength], nil
}

// Bundle is not used by the tests that need this fake.
func (s *FakeBundleService) Bundle(_, _ string, _ []string) ([]byte, *entities.BundleManifest, error) {
	return nil, nil, errors.New("fake bundle service: Bundle is not implemented")
}

// Extract decrypts a bundle and returns its manifest.
func (s *FakeBundleService) Extract(
	ciphertext []byte,
	identityPath string,
) (*entities.BundleManifest, []repositories.BundleFile, error) {
	plaintext, err := s.Encryption.Decrypt(ciphertext, identityPath)
	if err != nil {
		return nil, nil, err
	}
	header, _, _ := strings.Cut(string(plaintext), "\n")
	name, ok := strings.CutPrefix(header, fakeBundleHeader)
	if !ok {
		return nil, nil, errors.New("fake bundle service: not a bundle")
	}
	return &entities.BundleManifest{OriginalName: name, FileCount: 1}, nil, nil
}

// MergeIntoLocal is not used by the tests that need this fake.
func (s *FakeBundleService) MergeIntoLocal(
	_ []repositories.BundleFile,
	_ string,
	_ entities.BundleMergeStrategy,
) (*repositories.BundleMergeReport, error) {
	return nil, errors.New("fake bundle service: MergeIntoLocal is not implemented")
}
