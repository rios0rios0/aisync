package commands

import (
	"errors"
	"fmt"
	"os"
	"slices"

	logger "github.com/sirupsen/logrus"

	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/internal/domain/repositories"
)

// KeyCommand manages age encryption keys for the aisync configuration.
type KeyCommand struct {
	configRepo        repositories.ConfigRepository
	encryptionService repositories.EncryptionService
	opSecretRepo      repositories.OpSecretRepository
}

// NewKeyCommand creates a new KeyCommand.
func NewKeyCommand(
	configRepo repositories.ConfigRepository,
	encryptionService repositories.EncryptionService,
	opSecretRepo repositories.OpSecretRepository,
) *KeyCommand {
	return &KeyCommand{
		configRepo:        configRepo,
		encryptionService: encryptionService,
		opSecretRepo:      opSecretRepo,
	}
}

// Generate creates a new age key pair of the given kind, saves the identity to
// disk, and updates the config with the new public key as a recipient. Nothing
// is written when the post-quantum policy refuses a classic key, or when the
// recipients hold a key of the other kind, which age refuses to encrypt one
// file to along with it.
func (c *KeyCommand) Generate(configPath string, kind entities.KeyKind) error {
	config, err := c.configRepo.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	err = checkNewRecipient(c.encryptionService, config.Encryption.Recipients, kind, "the new key")
	if kind == entities.PostQuantumKey && errors.Is(err, errMixedKinds) {
		return fmt.Errorf("%w; or pass --classic to make a classic key like theirs", err)
	}
	if err != nil {
		return err
	}
	if kind == entities.ClassicKey {
		logger.Warn("making a classic X25519 key: a future quantum computer could decrypt what is encrypted to it")
	}

	identityPath := identityFilePath(config.Encryption.Identity)
	logger.Infof("generating new %s age key pair at %s", kind, identityPath)

	publicKey, err := c.encryptionService.GenerateKey(identityPath, kind)
	if err != nil {
		return fmt.Errorf("failed to generate age key: %w", err)
	}

	config.Encryption.Recipients = appendUniqueRecipient(config.Encryption.Recipients, publicKey)

	if err = c.configRepo.Save(configPath, config); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	logger.Infof("age key generated successfully")
	fmt.Fprintf(os.Stdout, "Public key: %s\n", publicKey)
	fmt.Fprintf(os.Stdout, "Identity:   %s\n", identityPath)

	return nil
}

// Import copies an existing age identity file into the configured location
// and updates the config with its public key. Nothing is written when the key
// is one Generate would refuse to make.
func (c *KeyCommand) Import(configPath, keyPath string) error {
	config, err := c.configRepo.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	publicKey, err := c.encryptionService.ExportPublicKey(keyPath)
	if err != nil {
		return fmt.Errorf("failed to read the age key in %s: %w", keyPath, err)
	}
	subject := "the key in " + keyPath
	if err = c.checkAddable(config.Encryption.Recipients, publicKey, subject); err != nil {
		return err
	}

	identityPath := identityFilePath(config.Encryption.Identity)
	logger.Infof("importing age key from %s to %s", keyPath, identityPath)

	if err = c.encryptionService.ImportKey(keyPath, identityPath); err != nil {
		return fmt.Errorf("failed to import age key: %w", err)
	}

	config.Encryption.Recipients = appendUniqueRecipient(config.Encryption.Recipients, publicKey)

	if err = c.configRepo.Save(configPath, config); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	logger.Infof("age key imported successfully")
	fmt.Fprintf(os.Stdout, "Public key: %s\n", publicKey)
	fmt.Fprintf(os.Stdout, "Identity:   %s\n", identityPath)

	return nil
}

// ImportFromOp fetches the age identity from a 1Password item via the
// `op` CLI and writes it to the path aisync uses for every other key
// operation (identityFilePath: config.Encryption.Identity →
// AISYNC_KEY_FILE → ~/.config/aisync/key.txt). The pubkey derived from
// the imported identity is appended to the recipients list so future
// pushes encrypt to this device too. Nothing is written when the key is one
// Generate would refuse to make.
//
// Errors out when encryption.op is absent or encryption.op.enabled is
// false to keep the 1Password integration strictly opt-in.
func (c *KeyCommand) ImportFromOp(configPath string) error {
	config, err := c.configRepo.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if config.Encryption.Op == nil || !config.Encryption.Op.Enabled {
		return fmt.Errorf(
			"1Password integration is disabled: set encryption.op.enabled: true in %s",
			configPath,
		)
	}

	vault := config.Encryption.Op.Vault
	item := config.Encryption.Op.ItemOrDefault()
	identityPath := identityFilePath(config.Encryption.Identity)

	logger.Infof("fetching age identity from 1Password item %q in vault %q", item, vault)
	content, err := c.opSecretRepo.GetIdentity(vault, item)
	if err != nil {
		return fmt.Errorf("failed to fetch age identity from 1Password: %w", err)
	}

	publicKey, err := c.encryptionService.ExportPublicKeyContent([]byte(content))
	if err != nil {
		return fmt.Errorf("failed to read the age identity of 1Password item %q: %w", item, err)
	}
	subject := fmt.Sprintf("the key in 1Password item %q", item)
	if err = c.checkAddable(config.Encryption.Recipients, publicKey, subject); err != nil {
		return err
	}

	if err = c.encryptionService.ImportKeyContent([]byte(content), identityPath); err != nil {
		return fmt.Errorf("failed to write age identity to %s: %w", identityPath, err)
	}

	config.Encryption.Recipients = appendUniqueRecipient(config.Encryption.Recipients, publicKey)

	if err = c.configRepo.Save(configPath, config); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	logger.Infof("age key imported from 1Password successfully")
	fmt.Fprintf(os.Stdout, "Public key: %s\n", publicKey)
	fmt.Fprintf(os.Stdout, "Identity:   %s\n", identityPath)

	return nil
}

// Export reads the configured identity file and prints the public key to stdout.
func (c *KeyCommand) Export(configPath string) error {
	config, err := c.configRepo.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	identityPath := identityFilePath(config.Encryption.Identity)

	publicKey, err := c.encryptionService.ExportPublicKey(identityPath)
	if err != nil {
		return fmt.Errorf("failed to export public key: %w", err)
	}

	fmt.Fprintln(os.Stdout, publicKey)

	return nil
}

// AddRecipient appends a public key to the config's recipients list. A public
// key age cannot encrypt to, under the post-quantum policy too, is refused, as
// is one of the other kind than the recipients already listed.
func (c *KeyCommand) AddRecipient(configPath, publicKey string) error {
	config, err := c.configRepo.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	subject := "the recipient " + shortRecipient(publicKey)
	if _, err = c.encryptionService.Encrypt([]byte(recipientProbe), []string{publicKey}); err != nil {
		return fmt.Errorf("%s cannot be encrypted to: %w", subject, err)
	}
	if err = c.checkAddable(config.Encryption.Recipients, publicKey, subject); err != nil {
		return err
	}

	config.Encryption.Recipients = appendUniqueRecipient(config.Encryption.Recipients, publicKey)

	if err = c.configRepo.Save(configPath, config); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	logger.Infof("added recipient %s", shortRecipient(publicKey))

	return nil
}

// appendUniqueRecipient appends a public key to the recipients slice only if
// it is not already present.
func appendUniqueRecipient(recipients []string, publicKey string) []string {
	if slices.Contains(recipients, publicKey) {
		return recipients
	}
	return append(recipients, publicKey)
}

// checkAddable refuses, before anything is written, to add publicKey, named by
// subject, to recipients when Generate would refuse to make a key of its kind.
func (c *KeyCommand) checkAddable(recipients []string, publicKey, subject string) error {
	return checkNewRecipient(c.encryptionService, recipients, entities.RecipientKind(publicKey), subject)
}
