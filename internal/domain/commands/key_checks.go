package commands

import (
	"errors"
	"fmt"

	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
)

// errMixedKinds is the refusal to add a key of one kind to recipients of the
// other kind.
var errMixedKinds = errors.New("age cannot encrypt one file to both post-quantum and classic keys")

// recipientProbe is test-encrypted to a recipient before it is added, so one
// age cannot encrypt to is refused before config.yaml changes.
const recipientProbe = "aisync recipient probe"

// shortRecipientEnds is how many characters of each end of a recipient a
// message shows: a post-quantum one is nearly two thousand characters long.
const shortRecipientEnds = 12

// checkNewRecipient refuses, before anything is written, to make a key of kind,
// named by subject, one of recipients: when it is classic and the post-quantum
// policy refuses to encrypt to classic keys, or when recipients hold a key of
// the other kind, which age refuses to encrypt one file to along with it.
func checkNewRecipient(
	encryption repositories.EncryptionService,
	recipients []string,
	kind entities.KeyKind,
	subject string,
) error {
	if err := checkClassicEncryption(encryption, kind, subject); err != nil {
		return err
	}
	return mixedKindsError(recipients, kind, subject)
}

// checkClassicEncryption refuses a key of kind, named by subject, to encrypt
// to when it is classic and the post-quantum policy refuses to encrypt to
// classic keys.
func checkClassicEncryption(encryption repositories.EncryptionService, kind entities.KeyKind, subject string) error {
	policy, err := encryption.PostQuantumPolicy()
	if err != nil {
		return err
	}
	if kind == entities.ClassicKey && !policy.AllowsClassicEncryption() {
		return fmt.Errorf("%s is a classic X25519 key, which %s=%s refuses to encrypt to: use a post-quantum key, "+
			"or force a classic one with %s=%s",
			subject, entities.PostQuantumPolicyVariable, policy,
			entities.PostQuantumPolicyVariable, entities.PostQuantumAllowInsecure)
	}
	return nil
}

// mixedKindsError returns why a key of kind, named by subject, cannot join
// recipients that hold a key of the other kind, or nil when they hold none.
func mixedKindsError(recipients []string, kind entities.KeyKind, subject string) error {
	others := 0
	for _, recipient := range recipients {
		if entities.RecipientKind(recipient) != kind {
			others++
		}
	}
	if others == 0 {
		return nil
	}
	hint := "use a post-quantum key"
	if kind == entities.PostQuantumKey {
		hint = "move the sync repo to post-quantum keys first with `aisync key rekey --new-key <file>`, " +
			"passing every device's new recipient with --recipient"
	}
	return fmt.Errorf("%w, and %s is %s while %d recipient(s) in encryption.recipients are not: %s",
		errMixedKinds, subject, kind, others, hint)
}

// shortRecipient shortens a recipient for a message.
func shortRecipient(recipient string) string {
	const ellipsis = "..."
	if len(recipient) <= 2*shortRecipientEnds+len(ellipsis) {
		return recipient
	}
	return recipient[:shortRecipientEnds] + ellipsis + recipient[len(recipient)-shortRecipientEnds:]
}

// checkIdentityDecrypts refuses, before it is written, an identity named by
// subject that this device would decrypt with alone when the post-quantum
// policy refuses to decrypt what is encrypted to classic keys: a classic one
// could open nothing aisync may decrypt. recipientOf reads the identity's
// recipient, only when the policy needs it.
func checkIdentityDecrypts(
	encryption repositories.EncryptionService,
	subject string,
	recipientOf func() (string, error),
) error {
	policy, err := encryption.PostQuantumPolicy()
	if err != nil {
		return err
	}
	if policy.AllowsClassicDecryption() {
		return nil
	}
	recipient, err := recipientOf()
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", subject, err)
	}
	if entities.RecipientKind(recipient) == entities.ClassicKey {
		return fmt.Errorf("%s is a classic X25519 key, and %s=%s refuses to decrypt what is encrypted to "+
			"classic keys: use a post-quantum key, or read classic files with %s=%s",
			subject, entities.PostQuantumPolicyVariable, policy,
			entities.PostQuantumPolicyVariable, entities.PostQuantumAllowOnlyDecrypt)
	}
	return nil
}
