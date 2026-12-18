package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/aisync/internal/domain/entities"
)

func TestRecipientKind(t *testing.T) {
	t.Parallel()

	t.Run("should return PostQuantumKey when the recipient starts with age1pq1", func(t *testing.T) {
		t.Parallel()
		// given
		recipient := "age1pq1qrestofthekey"

		// when
		kind := entities.RecipientKind(recipient)

		// then
		assert.Equal(t, entities.PostQuantumKey, kind)
	})

	t.Run("should return ClassicKey when the recipient is any other age1 recipient", func(t *testing.T) {
		t.Parallel()
		// given
		recipient := "age1qrestofthekey"

		// when
		kind := entities.RecipientKind(recipient)

		// then
		assert.Equal(t, entities.ClassicKey, kind)
	})
}

func TestParsePostQuantumPolicy(t *testing.T) {
	t.Parallel()

	t.Run("should return ALLOW_INSECURE when the value is empty, as age does when it is unset", func(t *testing.T) {
		t.Parallel()
		// given
		value := ""

		// when
		policy, err := entities.ParsePostQuantumPolicy(value)

		// then
		require.NoError(t, err)
		assert.Equal(t, entities.PostQuantumAllowInsecure, policy)
	})

	t.Run("should return each of the three values age accepts", func(t *testing.T) {
		t.Parallel()
		// given
		values := map[string]entities.PostQuantumPolicy{
			"YES":                entities.PostQuantumRequired,
			"ALLOW_ONLY_DECRYPT": entities.PostQuantumAllowOnlyDecrypt,
			"ALLOW_INSECURE":     entities.PostQuantumAllowInsecure,
		}

		for value, want := range values {
			// when
			policy, err := entities.ParsePostQuantumPolicy(value)

			// then
			require.NoError(t, err, value)
			assert.Equal(t, want, policy, value)
		}
	})

	t.Run("should return an error naming the valid values when the value is another one", func(t *testing.T) {
		t.Parallel()
		// given
		values := []string{"NO", "yes", "true", " YES"}

		for _, value := range values {
			// when
			_, err := entities.ParsePostQuantumPolicy(value)

			// then
			require.Error(t, err, value)
			assert.Contains(t, err.Error(), "invalid AGE_PQC_REQUIRED value", value)
			assert.Contains(t, err.Error(), "YES, ALLOW_ONLY_DECRYPT, and ALLOW_INSECURE", value)
		}
	})
}

func TestPostQuantumPolicy_AllowsClassic(t *testing.T) {
	t.Parallel()

	t.Run("should allow classic encryption and decryption when the policy is ALLOW_INSECURE", func(t *testing.T) {
		t.Parallel()
		// given
		policy := entities.PostQuantumAllowInsecure

		// when
		encrypts, decrypts := policy.AllowsClassicEncryption(), policy.AllowsClassicDecryption()

		// then
		assert.True(t, encrypts)
		assert.True(t, decrypts)
	})

	t.Run("should allow only classic decryption when the policy is ALLOW_ONLY_DECRYPT", func(t *testing.T) {
		t.Parallel()
		// given
		policy := entities.PostQuantumAllowOnlyDecrypt

		// when
		encrypts, decrypts := policy.AllowsClassicEncryption(), policy.AllowsClassicDecryption()

		// then
		assert.False(t, encrypts)
		assert.True(t, decrypts)
	})

	t.Run("should allow neither when the policy is YES", func(t *testing.T) {
		t.Parallel()
		// given
		policy := entities.PostQuantumRequired

		// when
		encrypts, decrypts := policy.AllowsClassicEncryption(), policy.AllowsClassicDecryption()

		// then
		assert.False(t, encrypts)
		assert.False(t, decrypts)
	})
}
