package entities

import (
	"fmt"
	"strings"
)

// KeyKind is the kind of an age key. age refuses to encrypt one file to both
// kinds, so the recipients a sync repo is encrypted to share one kind.
type KeyKind string

const (
	// PostQuantumKey is a hybrid ML-KEM-768 + X25519 key, the kind age-keygen
	// makes by default since age v1.4.0: "AGE-SECRET-KEY-PQ-1..." identities
	// and "age1pq1..." recipients.
	PostQuantumKey KeyKind = "post-quantum"
	// ClassicKey is an X25519 key: "AGE-SECRET-KEY-1..." identities and every
	// other "age1..." recipient. A future quantum computer could decrypt what
	// is encrypted to one.
	ClassicKey KeyKind = "classic"
)

// postQuantumRecipientPrefix starts every post-quantum hybrid recipient.
const postQuantumRecipientPrefix = "age1pq1"

// RecipientKind returns the kind of the age recipient.
func RecipientKind(recipient string) KeyKind {
	if strings.HasPrefix(recipient, postQuantumRecipientPrefix) {
		return PostQuantumKey
	}
	return ClassicKey
}

// PostQuantumPolicyVariable is the environment variable that sets the
// [PostQuantumPolicy]: the one the age command reads since age v1.4.0.
const PostQuantumPolicyVariable = "AGE_PQC_REQUIRED"

// PostQuantumPolicy is what aisync refuses of classic keys, with the values and
// the meaning the age command (v1.4.0) gives AGE_PQC_REQUIRED.
type PostQuantumPolicy string

const (
	// PostQuantumAllowInsecure allows classic keys. It is the default, as it
	// is for age.
	PostQuantumAllowInsecure PostQuantumPolicy = "ALLOW_INSECURE"
	// PostQuantumAllowOnlyDecrypt refuses to encrypt to a classic key, but
	// still decrypts what was encrypted to one, so old files can be moved to a
	// post-quantum key.
	PostQuantumAllowOnlyDecrypt PostQuantumPolicy = "ALLOW_ONLY_DECRYPT"
	// PostQuantumRequired refuses classic keys altogether: it also refuses to
	// decrypt a file encrypted to one.
	PostQuantumRequired PostQuantumPolicy = "YES"
)

// ParsePostQuantumPolicy reads a value of AGE_PQC_REQUIRED. An empty value, like
// an unset variable, is ALLOW_INSECURE; any value but the three is an error, as
// it is for the age command.
func ParsePostQuantumPolicy(value string) (PostQuantumPolicy, error) {
	if value == "" {
		return PostQuantumAllowInsecure, nil
	}
	switch policy := PostQuantumPolicy(value); policy {
	case PostQuantumRequired, PostQuantumAllowOnlyDecrypt, PostQuantumAllowInsecure:
		return policy, nil
	default:
		return "", fmt.Errorf("invalid %s value %q: the valid values are YES, ALLOW_ONLY_DECRYPT, and ALLOW_INSECURE",
			PostQuantumPolicyVariable, value)
	}
}

// AllowsClassicEncryption reports whether the policy lets aisync encrypt to a
// classic key.
func (p PostQuantumPolicy) AllowsClassicEncryption() bool {
	return p == PostQuantumAllowInsecure
}

// AllowsClassicDecryption reports whether the policy lets aisync decrypt a file
// encrypted to a classic key.
func (p PostQuantumPolicy) AllowsClassicDecryption() bool {
	return p != PostQuantumRequired
}
