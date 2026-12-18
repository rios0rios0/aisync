package services

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"filippo.io/age"

	"github.com/rios0rios0/aisync/internal/domain/entities"
)

// pqWarningURL is where age explains why a key that is not post-quantum is a risk.
const pqWarningURL = "https://age-encryption.org/pq-warning"

// The public-key algorithms a classic recipient stanza relies on.
const (
	eccAlgorithm      = "ECC"
	rsaAlgorithm      = "RSA"
	eccOrRSAAlgorithm = "ECC or RSA"
)

// classicStanzaTypes returns the recipient stanza types age v1.4.0 knows not to be
// post-quantum (its internal/inspect classicStanzas), with the public-key algorithm each
// relies on. Under AGE_PQC_REQUIRED=YES, age refuses to decrypt a file with any of them.
func classicStanzaTypes() map[string]string {
	return map[string]string{
		"X25519":          eccAlgorithm,
		"ssh-ed25519":     eccAlgorithm,
		"p256tagv2":       eccAlgorithm,
		"p256tag":         eccAlgorithm,
		"piv-p256":        eccAlgorithm,
		"tpm-ecc":         eccAlgorithm,
		"tlock":           eccAlgorithm,
		"ledger-k256":     eccAlgorithm,
		"ssh-rsa":         rsaAlgorithm,
		"gpg-v1":          eccOrRSAAlgorithm,
		"resign-pkesk-v1": eccOrRSAAlgorithm,
	}
}

// AgeEncryptionService implements EncryptionService using the age encryption library. It
// enforces the post-quantum policy that AGE_PQC_REQUIRED sets, read at every call, as the
// age command does.
type AgeEncryptionService struct {
	// policyValue returns the value of AGE_PQC_REQUIRED.
	policyValue func() string
}

// NewAgeEncryptionService creates a new AgeEncryptionService, which reads
// AGE_PQC_REQUIRED from the environment.
func NewAgeEncryptionService() *AgeEncryptionService {
	return &AgeEncryptionService{
		policyValue: func() string { return os.Getenv(entities.PostQuantumPolicyVariable) },
	}
}

// GenerateKey creates a new age key pair of the given kind, writes the identity to
// outputPath, and returns the public key (recipient) string.
//
// A post-quantum key is a hybrid ML-KEM-768 + X25519 one, the kind age-keygen makes by
// default since age v1.4.0. A classic X25519 key, which age v1.4.0 deprecates, is refused
// when the post-quantum policy refuses to encrypt to one: it would be added as a recipient
// nothing may be encrypted to.
func (s *AgeEncryptionService) GenerateKey(outputPath string, kind entities.KeyKind) (string, error) {
	identity, recipient, err := s.newIdentity(kind)
	if err != nil {
		return "", err
	}

	if err = os.MkdirAll(filepath.Dir(outputPath), 0700); err != nil {
		return "", fmt.Errorf("failed to create directory for identity file: %w", err)
	}

	content := fmt.Sprintf("# created: age identity\n# public key: %s\n%s\n", recipient, identity)

	if err = os.WriteFile(outputPath, []byte(content), 0600); err != nil {
		return "", fmt.Errorf("failed to write identity file: %w", err)
	}

	return recipient.String(), nil
}

// newIdentity generates an identity of the given kind and returns it with its recipient.
func (s *AgeEncryptionService) newIdentity(kind entities.KeyKind) (fmt.Stringer, fmt.Stringer, error) {
	switch kind {
	case entities.PostQuantumKey:
		identity, err := age.GenerateHybridIdentity()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to generate age identity: %w", err)
		}
		return identity, identity.Recipient(), nil
	case entities.ClassicKey:
		policy, err := s.PostQuantumPolicy()
		if err != nil {
			return nil, nil, err
		}
		if !policy.AllowsClassicEncryption() {
			return nil, nil, fmt.Errorf("refusing to generate a classic X25519 key: %s=%s refuses to encrypt to "+
				"keys that are not post-quantum; see %s, or force one anyway with %s=%s",
				entities.PostQuantumPolicyVariable, policy, pqWarningURL,
				entities.PostQuantumPolicyVariable, entities.PostQuantumAllowInsecure)
		}
		identity, err := age.GenerateX25519Identity() //nolint:staticcheck // classic key asked for, see above
		if err != nil {
			return nil, nil, fmt.Errorf("failed to generate age identity: %w", err)
		}
		return identity, identity.Recipient(), nil
	default:
		return nil, nil, fmt.Errorf("unknown age key kind %q", kind)
	}
}

// PostQuantumPolicy returns the post-quantum policy AGE_PQC_REQUIRED sets; unset or
// empty is ALLOW_INSECURE, and any value but YES, ALLOW_ONLY_DECRYPT and ALLOW_INSECURE
// is an error, as it is for the age command.
func (s *AgeEncryptionService) PostQuantumPolicy() (entities.PostQuantumPolicy, error) {
	return entities.ParsePostQuantumPolicy(s.policyValue())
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

	return publicKeyOf(data, identityPath)
}

// ExportPublicKeyContent returns the public key (recipient) string of raw age identity
// content, of either kind, without writing the identity anywhere.
func (s *AgeEncryptionService) ExportPublicKeyContent(content []byte) (string, error) {
	return publicKeyOf(content, "in-memory content")
}

// publicKeyOf returns the recipient of the first identity in data; source names where
// data came from, for the errors.
func publicKeyOf(data []byte, source string) (string, error) {
	identities, err := age.ParseIdentities(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("failed to parse age identity: %w", err)
	}
	if len(identities) == 0 {
		return "", fmt.Errorf("no valid age identities found in %s", source)
	}

	switch identity := identities[0].(type) {
	case *age.HybridIdentity:
		return identity.Recipient().String(), nil
	case *age.X25519Identity:
		return identity.Recipient().String(), nil
	default:
		return "", fmt.Errorf("identity in %s is neither a post-quantum nor an X25519 identity", source)
	}
}

// Encrypt encrypts plaintext bytes for the given age recipients, each either a
// post-quantum hybrid one or a classic X25519 one. age refuses a mix of the two
// kinds, so the recipients of one call must all share a kind. A classic recipient
// is refused when the post-quantum policy refuses to encrypt to one.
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

	if err := s.checkRecipientsArePostQuantum(recipients); err != nil {
		return nil, err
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

// Decrypt decrypts ciphertext bytes using the identity at the given path. Under
// AGE_PQC_REQUIRED=YES it refuses a file encrypted to a key that is not post-quantum.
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

	policy, err := s.PostQuantumPolicy()
	if err != nil {
		return nil, err
	}
	if !policy.AllowsClassicDecryption() {
		identities = refusingClassicStanzas(identities)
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

// checkRecipientsArePostQuantum refuses classic recipients when the post-quantum policy
// refuses to encrypt to them, as the age command does: every recipient aisync parses is
// either a post-quantum hybrid one or a classic X25519 one.
func (s *AgeEncryptionService) checkRecipientsArePostQuantum(recipients []string) error {
	policy, err := s.PostQuantumPolicy()
	if err != nil {
		return err
	}
	if policy.AllowsClassicEncryption() {
		return nil
	}
	var classic []string
	for _, r := range recipients {
		if entities.RecipientKind(r) == entities.ClassicKey {
			classic = append(classic, r)
		}
	}
	if len(classic) == 0 {
		return nil
	}
	return fmt.Errorf("refusing to encrypt to recipients that are not post-quantum (%s=%s): "+
		"%d classic X25519 recipient(s), which rely only on Elliptic Curve Cryptography: %s; see %s, "+
		"or force anyway with %s=%s",
		entities.PostQuantumPolicyVariable, policy, len(classic), strings.Join(classic, ", "), pqWarningURL,
		entities.PostQuantumPolicyVariable, entities.PostQuantumAllowInsecure)
}

// refusingClassicStanzas wraps each identity so that decrypting a file with a recipient
// stanza that is not post-quantum fails, as the age command does under
// AGE_PQC_REQUIRED=YES. age gives every identity all of a file's stanzas, and stops at the
// first error that is not age.ErrIncorrectIdentity, so the check runs before any unwrap.
// Wrapping every identity keeps their order: age only moves its own kinds first.
func refusingClassicStanzas(identities []age.Identity) []age.Identity {
	classicTypes := classicStanzaTypes()
	wrapped := make([]age.Identity, 0, len(identities))
	for _, identity := range identities {
		wrapped = append(wrapped, postQuantumOnlyIdentity{Identity: identity, classicTypes: classicTypes})
	}
	return wrapped
}

// postQuantumOnlyIdentity is an identity that refuses a file with a recipient stanza that
// is not post-quantum.
type postQuantumOnlyIdentity struct {
	age.Identity

	// classicTypes maps each classic stanza type to the algorithm it relies on.
	classicTypes map[string]string
}

// Unwrap refuses stanzas of a classic type, and otherwise unwraps them with the identity.
func (i postQuantumOnlyIdentity) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	var classic []string
	for _, stanza := range stanzas {
		if algorithm, ok := i.classicTypes[stanza.Type]; ok {
			kind := fmt.Sprintf("%s (%s)", stanza.Type, algorithm)
			if !slices.Contains(classic, kind) {
				classic = append(classic, kind)
			}
		}
	}
	if len(classic) > 0 {
		return nil, fmt.Errorf("refusing to decrypt a file that is not encrypted to post-quantum recipients "+
			"(%s=%s): it has recipient stanzas of type %s; see %s, or force anyway with %s=%s",
			entities.PostQuantumPolicyVariable, entities.PostQuantumRequired, strings.Join(classic, ", "),
			pqWarningURL, entities.PostQuantumPolicyVariable, entities.PostQuantumAllowOnlyDecrypt)
	}
	return i.Identity.Unwrap(stanzas)
}

// parseRecipient parses a recipient of either kind: a post-quantum hybrid one, which
// age-keygen makes by default since age v1.4.0, or a classic X25519 one, kept for the
// keys made before.
func parseRecipient(s string) (age.Recipient, error) {
	if entities.RecipientKind(s) == entities.PostQuantumKey {
		recipient, err := age.ParseHybridRecipient(s)
		if err != nil {
			return nil, err
		}

		return recipient, nil
	}

	recipient, err := age.ParseX25519Recipient(s) //nolint:staticcheck // X25519 kept for keys made before
	if err != nil {
		return nil, err
	}

	return recipient, nil
}
