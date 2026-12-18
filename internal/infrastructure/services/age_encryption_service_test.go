package services_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/aisync/internal/domain/entities"
	services "github.com/rios0rios0/aisync/internal/infrastructure/services"
)

func TestAgeEncryptionService_GenerateKey_ShouldMakePostQuantumKeyWhenAskedForOne(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	outputPath := filepath.Join(tmpDir, "keys", "identity.txt")
	svc := services.NewAgeEncryptionServiceUnderPolicy("YES")

	// when
	publicKey, err := svc.GenerateKey(outputPath, entities.PostQuantumKey)

	// then
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(publicKey, "age1pq1"), "a post-quantum public key should start with 'age1pq1'")

	info, statErr := os.Stat(outputPath)
	require.NoError(t, statErr, "identity file should exist")
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	content, readErr := os.ReadFile(outputPath)
	require.NoError(t, readErr)
	assert.Contains(t, string(content), "AGE-SECRET-KEY-PQ-1")
	assert.Contains(t, string(content), "# public key: "+publicKey)
}

func TestAgeEncryptionService_GenerateKey_ShouldMakeClassicKeyWhenThePolicyAllowsOne(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"", "ALLOW_INSECURE"} {
		// given
		outputPath := filepath.Join(t.TempDir(), "identity.txt")
		svc := services.NewAgeEncryptionServiceUnderPolicy(value)

		// when
		publicKey, err := svc.GenerateKey(outputPath, entities.ClassicKey)

		// then
		require.NoError(t, err, value)
		assert.True(t, strings.HasPrefix(publicKey, "age1"), value)
		assert.False(t, strings.HasPrefix(publicKey, "age1pq1"), value)
		content, readErr := os.ReadFile(outputPath)
		require.NoError(t, readErr, value)
		assert.Contains(t, string(content), "AGE-SECRET-KEY-1", value)
		assert.Contains(t, string(content), "# public key: "+publicKey, value)
	}
}

func TestAgeEncryptionService_GenerateKey_ShouldRefuseClassicKeyWhenThePolicyRefusesToEncryptToOne(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"YES", "ALLOW_ONLY_DECRYPT"} {
		// given
		outputPath := filepath.Join(t.TempDir(), "identity.txt")
		svc := services.NewAgeEncryptionServiceUnderPolicy(value)

		// when
		_, err := svc.GenerateKey(outputPath, entities.ClassicKey)

		// then
		require.Error(t, err, value)
		assert.Contains(t, err.Error(), "refusing to generate a classic X25519 key", value)
		assert.Contains(t, err.Error(), "AGE_PQC_REQUIRED="+value, value)
		assert.Contains(t, err.Error(), "AGE_PQC_REQUIRED=ALLOW_INSECURE", value)
		assert.NoFileExists(t, outputPath, value)
	}
}

func TestAgeEncryptionService_GenerateKey_ShouldFailWhenThePolicyValueIsInvalid(t *testing.T) {
	t.Parallel()

	// given
	outputPath := filepath.Join(t.TempDir(), "identity.txt")
	svc := services.NewAgeEncryptionServiceUnderPolicy("yes")

	// when
	_, err := svc.GenerateKey(outputPath, entities.ClassicKey)

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), `invalid AGE_PQC_REQUIRED value "yes"`)
	assert.NoFileExists(t, outputPath)
}

func TestAgeEncryptionService_EncryptDecrypt_ShouldRoundtripSuccessfully(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	identityPath := filepath.Join(tmpDir, "identity.txt")
	svc := services.NewAgeEncryptionService()

	publicKey, err := svc.GenerateKey(identityPath, entities.PostQuantumKey)
	require.NoError(t, err)

	plaintext := []byte("secret message for roundtrip test")

	// when
	ciphertext, encErr := svc.Encrypt(plaintext, []string{publicKey})
	require.NoError(t, encErr)
	assert.NotEmpty(t, ciphertext)

	decrypted, decErr := svc.Decrypt(ciphertext, identityPath)

	// then
	require.NoError(t, decErr)
	assert.Equal(t, plaintext, decrypted)
}

func TestAgeEncryptionService_ImportKey_ShouldValidateIdentityFormat(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	sourcePath := filepath.Join(tmpDir, "source-identity.txt")
	destPath := filepath.Join(tmpDir, "imported", "identity.txt")
	svc := services.NewAgeEncryptionService()

	// Generate a valid identity first
	_, err := svc.GenerateKey(sourcePath, entities.PostQuantumKey)
	require.NoError(t, err)

	// when
	importErr := svc.ImportKey(sourcePath, destPath)

	// then
	require.NoError(t, importErr)

	_, statErr := os.Stat(destPath)
	assert.NoError(t, statErr, "imported identity file should exist")
}

func TestAgeEncryptionService_ImportKey_ShouldFailWhenSourceHasInvalidIdentity(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	sourcePath := filepath.Join(tmpDir, "invalid-identity.txt")
	destPath := filepath.Join(tmpDir, "dest", "identity.txt")
	svc := services.NewAgeEncryptionService()

	err := os.WriteFile(sourcePath, []byte("this is not a valid age identity"), 0600)
	require.NoError(t, err)

	// when
	importErr := svc.ImportKey(sourcePath, destPath)

	// then
	require.Error(t, importErr)
	assert.Contains(t, importErr.Error(), "failed to parse age identity")
}

func TestAgeEncryptionService_ExportPublicKey_ShouldReturnCorrectKey(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	identityPath := filepath.Join(tmpDir, "identity.txt")
	svc := services.NewAgeEncryptionService()

	expectedPubKey, err := svc.GenerateKey(identityPath, entities.PostQuantumKey)
	require.NoError(t, err)

	// when
	exportedPubKey, exportErr := svc.ExportPublicKey(identityPath)

	// then
	require.NoError(t, exportErr)
	assert.Equal(t, expectedPubKey, exportedPubKey)
	assert.True(t, strings.HasPrefix(exportedPubKey, "age1"))
}

func TestAgeEncryptionService_Decrypt_ShouldFailWithWrongKey(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	svc := services.NewAgeEncryptionService()

	// Generate first identity and encrypt with it
	identity1Path := filepath.Join(tmpDir, "identity1.txt")
	pubKey1, err := svc.GenerateKey(identity1Path, entities.PostQuantumKey)
	require.NoError(t, err)

	plaintext := []byte("encrypted with identity 1")
	ciphertext, encErr := svc.Encrypt(plaintext, []string{pubKey1})
	require.NoError(t, encErr)

	// Generate a second, different identity
	identity2Path := filepath.Join(tmpDir, "identity2.txt")
	_, err = svc.GenerateKey(identity2Path, entities.PostQuantumKey)
	require.NoError(t, err)

	// when
	_, decErr := svc.Decrypt(ciphertext, identity2Path)

	// then
	require.Error(t, decErr)
	assert.Contains(t, decErr.Error(), "failed to decrypt")
}

func TestAgeEncryptionService_Encrypt_ShouldFailWithNoRecipients(t *testing.T) {
	t.Parallel()

	// given
	svc := services.NewAgeEncryptionService()

	// when
	_, err := svc.Encrypt([]byte("data"), nil)

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one recipient is required")
}

func TestAgeEncryptionService_Encrypt_ShouldFailWithInvalidRecipient(t *testing.T) {
	t.Parallel()

	// given
	svc := services.NewAgeEncryptionService()

	// when
	_, err := svc.Encrypt([]byte("data"), []string{"not-a-valid-recipient"})

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse recipient")
}

func TestAgeEncryptionService_ExportPublicKey_ShouldFailWhenFileDoesNotExist(t *testing.T) {
	t.Parallel()

	// given
	svc := services.NewAgeEncryptionService()

	// when
	_, err := svc.ExportPublicKey("/nonexistent/path/identity.txt")

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read identity file")
}

func TestAgeEncryptionService_ImportKey_ShouldFailWhenSourceDoesNotExist(t *testing.T) {
	t.Parallel()

	// given
	svc := services.NewAgeEncryptionService()
	destPath := filepath.Join(t.TempDir(), "dest", "identity.txt")

	// when
	err := svc.ImportKey("/nonexistent/source.txt", destPath)

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read source identity file")
}

func TestAgeEncryptionService_Decrypt_ShouldFailWhenIdentityFileDoesNotExist(t *testing.T) {
	t.Parallel()

	// given
	svc := services.NewAgeEncryptionService()

	// when
	_, err := svc.Decrypt([]byte("data"), "/nonexistent/identity.txt")

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read identity file for decryption")
}

func TestAgeEncryptionService_Decrypt_ShouldFailWhenIdentityFileIsInvalid(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	identityPath := filepath.Join(tmpDir, "invalid.txt")
	require.NoError(t, os.WriteFile(identityPath, []byte("not a valid identity"), 0600))
	svc := services.NewAgeEncryptionService()

	// when
	_, err := svc.Decrypt([]byte("data"), identityPath)

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse age identity for decryption")
}

func TestAgeEncryptionService_ExportPublicKey_ShouldFailWhenFileContainsInvalidIdentity(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	identityPath := filepath.Join(tmpDir, "invalid.txt")
	require.NoError(t, os.WriteFile(identityPath, []byte("not a valid age key"), 0600))
	svc := services.NewAgeEncryptionService()

	// when
	_, err := svc.ExportPublicKey(identityPath)

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse age identity")
}

func TestAgeEncryptionService_Encrypt_ShouldSucceedWithMultipleRecipients(t *testing.T) {
	t.Parallel()

	// given
	tmpDir := t.TempDir()
	svc := services.NewAgeEncryptionService()

	id1Path := filepath.Join(tmpDir, "id1.txt")
	pubKey1, err := svc.GenerateKey(id1Path, entities.PostQuantumKey)
	require.NoError(t, err)

	id2Path := filepath.Join(tmpDir, "id2.txt")
	pubKey2, err := svc.GenerateKey(id2Path, entities.PostQuantumKey)
	require.NoError(t, err)

	plaintext := []byte("multi-recipient test")

	// when
	ciphertext, encErr := svc.Encrypt(plaintext, []string{pubKey1, pubKey2})

	// then
	require.NoError(t, encErr)
	assert.NotEmpty(t, ciphertext)

	// Both identities should be able to decrypt
	dec1, err := svc.Decrypt(ciphertext, id1Path)
	require.NoError(t, err)
	assert.Equal(t, plaintext, dec1)

	dec2, err := svc.Decrypt(ciphertext, id2Path)
	require.NoError(t, err)
	assert.Equal(t, plaintext, dec2)
}

func TestAgeEncryptionService_EncryptDecrypt_ShouldRoundtripWithPostQuantumKey(t *testing.T) {
	t.Parallel()

	// given
	identityPath, identity := writeHybridIdentity(t)
	svc := services.NewAgeEncryptionService()
	plaintext := []byte("secret message for a post-quantum key")

	// when
	ciphertext, encErr := svc.Encrypt(plaintext, []string{identity.Recipient().String()})
	require.NoError(t, encErr)

	decrypted, decErr := svc.Decrypt(ciphertext, identityPath)

	// then
	require.NoError(t, decErr)
	assert.Equal(t, plaintext, decrypted)
}

func TestAgeEncryptionService_ExportPublicKey_ShouldReturnPostQuantumKey(t *testing.T) {
	t.Parallel()

	// given
	identityPath, identity := writeHybridIdentity(t)
	svc := services.NewAgeEncryptionService()

	// when
	publicKey, err := svc.ExportPublicKey(identityPath)

	// then
	require.NoError(t, err)
	assert.Equal(t, identity.Recipient().String(), publicKey)
	assert.True(t, strings.HasPrefix(publicKey, "age1pq1"), "a post-quantum public key should start with 'age1pq1'")
}

func TestAgeEncryptionService_Encrypt_ShouldFailWhenMixingPostQuantumAndClassicRecipients(t *testing.T) {
	t.Parallel()

	// given
	_, identity := writeHybridIdentity(t)
	svc := services.NewAgeEncryptionServiceUnderPolicy("ALLOW_INSECURE")
	classicKey, err := svc.GenerateKey(filepath.Join(t.TempDir(), "identity.txt"), entities.ClassicKey)
	require.NoError(t, err)

	// when
	_, encErr := svc.Encrypt([]byte("data"), []string{identity.Recipient().String(), classicKey})

	// then
	require.Error(t, encErr)
	assert.Contains(t, encErr.Error(), "post-quantum")
}

func TestAgeEncryptionService_Encrypt_ShouldFailWithInvalidPostQuantumRecipient(t *testing.T) {
	t.Parallel()

	// given
	svc := services.NewAgeEncryptionService()

	// when
	_, err := svc.Encrypt([]byte("data"), []string{"age1pq1notavalidrecipient"})

	// then
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse recipient")
}

// writeHybridIdentity writes a new post-quantum hybrid identity to a temporary file, laid
// out as age-keygen writes one, and returns the file's path and the identity.
func writeHybridIdentity(t *testing.T) (string, *age.HybridIdentity) {
	t.Helper()

	identity, err := age.GenerateHybridIdentity()
	require.NoError(t, err)

	identityPath := filepath.Join(t.TempDir(), "identity.txt")
	content := "# public key: " + identity.Recipient().String() + "\n" + identity.String() + "\n"
	require.NoError(t, os.WriteFile(identityPath, []byte(content), 0600))

	return identityPath, identity
}

// classicIdentity writes a classic X25519 identity and returns its path and
// recipient.
func classicIdentity(t *testing.T) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "classic.txt")
	recipient, err := services.NewAgeEncryptionServiceUnderPolicy("ALLOW_INSECURE").
		GenerateKey(path, entities.ClassicKey)
	require.NoError(t, err)
	return path, recipient
}

func TestAgeEncryptionService_Encrypt_ShouldRefuseClassicRecipientWhenThePolicyRefusesToEncryptToOne(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"YES", "ALLOW_ONLY_DECRYPT"} {
		// given
		_, recipient := classicIdentity(t)
		svc := services.NewAgeEncryptionServiceUnderPolicy(value)

		// when
		_, err := svc.Encrypt([]byte("data"), []string{recipient})

		// then
		require.Error(t, err, value)
		assert.Contains(t, err.Error(), "refusing to encrypt to recipients that are not post-quantum", value)
		assert.Contains(t, err.Error(), recipient, value)
		assert.Contains(t, err.Error(), "https://age-encryption.org/pq-warning", value)
		assert.Contains(t, err.Error(), "force anyway with AGE_PQC_REQUIRED=ALLOW_INSECURE", value)
	}
}

func TestAgeEncryptionService_Encrypt_ShouldEncryptToClassicRecipientWhenThePolicyAllowsIt(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"", "ALLOW_INSECURE"} {
		// given
		identityPath, recipient := classicIdentity(t)
		svc := services.NewAgeEncryptionServiceUnderPolicy(value)

		// when
		ciphertext, err := svc.Encrypt([]byte("data"), []string{recipient})

		// then
		require.NoError(t, err, value)
		plaintext, decErr := svc.Decrypt(ciphertext, identityPath)
		require.NoError(t, decErr, value)
		assert.Equal(t, []byte("data"), plaintext, value)
	}
}

func TestAgeEncryptionService_EncryptDecrypt_ShouldRoundtripWithPostQuantumKeyWhenThePolicyIsYes(t *testing.T) {
	t.Parallel()

	// given
	identityPath, identity := writeHybridIdentity(t)
	svc := services.NewAgeEncryptionServiceUnderPolicy("YES")

	// when
	ciphertext, encErr := svc.Encrypt([]byte("data"), []string{identity.Recipient().String()})
	require.NoError(t, encErr)
	plaintext, decErr := svc.Decrypt(ciphertext, identityPath)

	// then
	require.NoError(t, decErr)
	assert.Equal(t, []byte("data"), plaintext)
}

func TestAgeEncryptionService_Decrypt_ShouldRefuseClassicFileWhenThePolicyIsYes(t *testing.T) {
	t.Parallel()

	// given
	identityPath, recipient := classicIdentity(t)
	ciphertext, err := services.NewAgeEncryptionServiceUnderPolicy("ALLOW_INSECURE").
		Encrypt([]byte("data"), []string{recipient})
	require.NoError(t, err)
	svc := services.NewAgeEncryptionServiceUnderPolicy("YES")

	// when
	_, decErr := svc.Decrypt(ciphertext, identityPath)

	// then
	require.Error(t, decErr)
	assert.Contains(t, decErr.Error(), "refusing to decrypt a file that is not encrypted to post-quantum recipients")
	assert.Contains(t, decErr.Error(), "X25519 (ECC)")
	assert.Contains(t, decErr.Error(), "force anyway with AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT")
}

func TestAgeEncryptionService_Decrypt_ShouldRefuseClassicFileWhateverTheIdentityWhenThePolicyIsYes(t *testing.T) {
	t.Parallel()

	// given
	_, recipient := classicIdentity(t)
	identityPath, _ := writeHybridIdentity(t)
	ciphertext, err := services.NewAgeEncryptionServiceUnderPolicy("").Encrypt([]byte("data"), []string{recipient})
	require.NoError(t, err)
	svc := services.NewAgeEncryptionServiceUnderPolicy("YES")

	// when
	_, decErr := svc.Decrypt(ciphertext, identityPath)

	// then
	require.Error(t, decErr)
	assert.Contains(t, decErr.Error(), "refusing to decrypt a file that is not encrypted to post-quantum recipients")
}

func TestAgeEncryptionService_Decrypt_ShouldDecryptClassicFileWhenThePolicyIsAllowOnlyDecrypt(t *testing.T) {
	t.Parallel()

	// given
	identityPath, recipient := classicIdentity(t)
	ciphertext, err := services.NewAgeEncryptionServiceUnderPolicy("ALLOW_INSECURE").
		Encrypt([]byte("data"), []string{recipient})
	require.NoError(t, err)
	svc := services.NewAgeEncryptionServiceUnderPolicy("ALLOW_ONLY_DECRYPT")

	// when
	plaintext, decErr := svc.Decrypt(ciphertext, identityPath)

	// then
	require.NoError(t, decErr)
	assert.Equal(t, []byte("data"), plaintext)
}

func TestAgeEncryptionService_EncryptDecrypt_ShouldFailWhenThePolicyValueIsInvalid(t *testing.T) {
	t.Parallel()

	// given
	identityPath, identity := writeHybridIdentity(t)
	ciphertext, err := services.NewAgeEncryptionServiceUnderPolicy("").
		Encrypt([]byte("data"), []string{identity.Recipient().String()})
	require.NoError(t, err)
	svc := services.NewAgeEncryptionServiceUnderPolicy("NO")

	// when
	_, encErr := svc.Encrypt([]byte("data"), []string{identity.Recipient().String()})
	_, decErr := svc.Decrypt(ciphertext, identityPath)

	// then
	require.Error(t, encErr)
	assert.Contains(t, encErr.Error(), `invalid AGE_PQC_REQUIRED value "NO"`)
	require.Error(t, decErr)
	assert.Contains(t, decErr.Error(), `invalid AGE_PQC_REQUIRED value "NO"`)
}

func TestAgeEncryptionService_ExportPublicKeyContent(t *testing.T) {
	t.Parallel()

	t.Run("should return the recipient of an identity of either kind", func(t *testing.T) {
		t.Parallel()
		// given
		hybridPath, hybrid := writeHybridIdentity(t)
		classicPath, classicRecipient := classicIdentity(t)
		svc := services.NewAgeEncryptionService()
		want := map[string]string{hybridPath: hybrid.Recipient().String(), classicPath: classicRecipient}

		for path, recipient := range want {
			content, err := os.ReadFile(path)
			require.NoError(t, err)

			// when
			publicKey, exportErr := svc.ExportPublicKeyContent(content)

			// then
			require.NoError(t, exportErr)
			assert.Equal(t, recipient, publicKey)
		}
	})

	t.Run("should fail when the content holds no identity", func(t *testing.T) {
		t.Parallel()
		// given
		svc := services.NewAgeEncryptionService()

		// when
		_, err := svc.ExportPublicKeyContent([]byte("not an identity"))

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to parse age identity")
	})
}

// TestAgeEncryptionService_PostQuantumPolicy_ShouldReadTheEnvironmentAtEveryCall is not
// parallel: it sets AGE_PQC_REQUIRED with t.Setenv.
func TestAgeEncryptionService_PostQuantumPolicy_ShouldReadTheEnvironmentAtEveryCall(t *testing.T) {
	// given
	svc := services.NewAgeEncryptionService()
	t.Setenv("AGE_PQC_REQUIRED", "ALLOW_ONLY_DECRYPT")

	// when
	first, firstErr := svc.PostQuantumPolicy()
	t.Setenv("AGE_PQC_REQUIRED", "")
	second, secondErr := svc.PostQuantumPolicy()

	// then
	require.NoError(t, firstErr)
	assert.Equal(t, entities.PostQuantumAllowOnlyDecrypt, first)
	require.NoError(t, secondErr)
	assert.Equal(t, entities.PostQuantumAllowInsecure, second)
}
