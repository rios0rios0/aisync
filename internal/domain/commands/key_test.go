package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/aisync/internal/domain/commands"
	"github.com/rios0rios0/aisync/internal/domain/entities"
	"github.com/rios0rios0/aisync/test/doubles"
)

func TestKeyCommand_Generate(t *testing.T) {
	t.Parallel()

	t.Run("should call GenerateKey and update config recipients", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/test-key.txt",
					Recipients: []string{},
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			GeneratedPublicKey: "age1pq1testpublickey123",
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Generate("/tmp/config.yaml", entities.PostQuantumKey)

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, encryptionService.GenerateCalls)
		assert.Equal(t, "/tmp/test-key.txt", encryptionService.GenerateOutputPath)
		assert.Equal(t, entities.PostQuantumKey, encryptionService.GenerateKind)
		assert.Equal(t, 1, configRepo.SaveCalls)
		require.NotNil(t, configRepo.SavedConfig)
		assert.Contains(t, configRepo.SavedConfig.Encryption.Recipients, "age1pq1testpublickey123")
	})

	t.Run("should not duplicate recipient when key already exists", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/test-key.txt",
					Recipients: []string{"age1pq1testpublickey123"},
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			GeneratedPublicKey: "age1pq1testpublickey123",
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Generate("/tmp/config.yaml", entities.PostQuantumKey)

		// then
		require.NoError(t, err)
		assert.Len(t, configRepo.SavedConfig.Encryption.Recipients, 1)
	})
}

func TestKeyCommand_Export(t *testing.T) {
	t.Parallel()

	t.Run("should call ExportPublicKey and return no error", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/test-key.txt",
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			ExportedPublicKey: "age1exportedkey456",
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Export("/tmp/config.yaml")

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, encryptionService.ExportCalls)
		assert.Equal(t, "/tmp/test-key.txt", encryptionService.ExportIdentityPath)
	})

	t.Run("should return error when ExportPublicKey fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/test-key.txt",
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			ExportErr: assert.AnError,
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Export("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to export public key")
	})
}

func TestKeyCommand_AddRecipient(t *testing.T) {
	t.Parallel()

	t.Run("should append public key to config recipients", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Recipients: []string{"age1existing"},
				},
			},
		}
		cmd := commands.NewKeyCommand(configRepo, &doubles.MockEncryptionService{}, nil)

		// when
		err := cmd.AddRecipient("/tmp/config.yaml", "age1newrecipient")

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, configRepo.SaveCalls)
		require.NotNil(t, configRepo.SavedConfig)
		assert.Contains(t, configRepo.SavedConfig.Encryption.Recipients, "age1existing")
		assert.Contains(t, configRepo.SavedConfig.Encryption.Recipients, "age1newrecipient")
	})

	t.Run("should not duplicate existing recipient", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Recipients: []string{"age1existing"},
				},
			},
		}
		cmd := commands.NewKeyCommand(configRepo, &doubles.MockEncryptionService{}, nil)

		// when
		err := cmd.AddRecipient("/tmp/config.yaml", "age1existing")

		// then
		require.NoError(t, err)
		assert.Len(t, configRepo.SavedConfig.Encryption.Recipients, 1)
	})
}

func TestKeyCommand_Generate_ErrorCases(t *testing.T) {
	t.Parallel()

	t.Run("should return error when config load fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{LoadErr: assert.AnError}
		cmd := commands.NewKeyCommand(configRepo, nil, nil)

		// when
		err := cmd.Generate("/tmp/config.yaml", entities.PostQuantumKey)

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to load config")
	})

	t.Run("should return error when GenerateKey fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/test-key.txt",
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			GenerateErr: assert.AnError,
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Generate("/tmp/config.yaml", entities.PostQuantumKey)

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to generate age key")
	})

	t.Run("should return error when config save fails after generate", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/test-key.txt",
					Recipients: []string{},
				},
			},
			SaveErr: assert.AnError,
		}
		encryptionService := &doubles.MockEncryptionService{
			GeneratedPublicKey: "age1key",
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Generate("/tmp/config.yaml", entities.PostQuantumKey)

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to save config")
	})
}

func TestKeyCommand_Export_ErrorCases(t *testing.T) {
	t.Parallel()

	t.Run("should return error when config load fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{LoadErr: assert.AnError}
		cmd := commands.NewKeyCommand(configRepo, nil, nil)

		// when
		err := cmd.Export("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to load config")
	})
}

func TestKeyCommand_AddRecipient_ErrorCases(t *testing.T) {
	t.Parallel()

	t.Run("should return error when config load fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{LoadErr: assert.AnError}
		cmd := commands.NewKeyCommand(configRepo, &doubles.MockEncryptionService{}, nil)

		// when
		err := cmd.AddRecipient("/tmp/config.yaml", "age1key")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to load config")
	})

	t.Run("should return error when config save fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Recipients: []string{},
				},
			},
			SaveErr: assert.AnError,
		}
		cmd := commands.NewKeyCommand(configRepo, &doubles.MockEncryptionService{}, nil)

		// when
		err := cmd.AddRecipient("/tmp/config.yaml", "age1newkey")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to save config")
	})
}

func TestKeyCommand_Import(t *testing.T) {
	t.Parallel()

	t.Run("should call ImportKey and update config with exported public key", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/dest-key.txt",
					Recipients: []string{},
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			ExportedPublicKey: "age1importedkey789",
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Import("/tmp/config.yaml", "/tmp/source-key.txt")

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, encryptionService.ImportCalls)
		assert.Equal(t, "/tmp/source-key.txt", encryptionService.ImportSourcePath)
		assert.Equal(t, "/tmp/dest-key.txt", encryptionService.ImportDestPath)
		assert.Equal(t, 1, encryptionService.ExportCalls)
		assert.Equal(t, 1, configRepo.SaveCalls)
		assert.Contains(t, configRepo.SavedConfig.Encryption.Recipients, "age1importedkey789")
	})

	t.Run("should return error when ImportKey fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/dest-key.txt",
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			ImportErr: assert.AnError,
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Import("/tmp/config.yaml", "/tmp/source-key.txt")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to import age key")
	})
}

func TestKeyCommand_ImportFromOp(t *testing.T) {
	t.Parallel()

	t.Run("should fetch identity from 1Password and update config recipients", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/dest-key.txt",
					Recipients: []string{},
					Op: &entities.OpConfig{
						Enabled: true,
						Vault:   "Personal",
						Item:    "aisync.age",
					},
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			ExportedPublicKey: "age1importedfromop",
		}
		opRepo := &doubles.MockOpSecretRepository{
			Identity: "AGE-SECRET-KEY-1FAKEIDENTITY",
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, opRepo)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, opRepo.GetIdentityCalls)
		assert.Equal(t, "Personal", opRepo.RequestedVault)
		assert.Equal(t, "aisync.age", opRepo.RequestedItem)
		assert.Equal(t, 1, encryptionService.ImportContentCalls)
		assert.Equal(t, []byte("AGE-SECRET-KEY-1FAKEIDENTITY"), encryptionService.ImportContent)
		assert.Equal(t, "/tmp/dest-key.txt", encryptionService.ImportContentDest)
		assert.Equal(t, 1, encryptionService.ExportContentCalls)
		assert.Equal(t, []byte("AGE-SECRET-KEY-1FAKEIDENTITY"), encryptionService.ExportContent)
		assert.Equal(t, 1, configRepo.SaveCalls)
		assert.Contains(t, configRepo.SavedConfig.Encryption.Recipients, "age1importedfromop")
	})

	t.Run("should default item name to aisync.age when Op.Item is empty", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/dest-key.txt",
					Op:       &entities.OpConfig{Enabled: true, Vault: "Work"},
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{
			ExportedPublicKey: "age1key",
		}
		opRepo := &doubles.MockOpSecretRepository{Identity: "AGE-SECRET-KEY-1X"}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, opRepo)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.NoError(t, err)
		assert.Equal(t, "aisync.age", opRepo.RequestedItem)
		assert.Equal(t, "Work", opRepo.RequestedVault)
	})

	t.Run("should return error when 1Password integration is disabled", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Op: &entities.OpConfig{Enabled: false},
				},
			},
		}
		cmd := commands.NewKeyCommand(configRepo, nil, nil)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1Password integration is disabled")
	})

	t.Run("should return error when Op block is missing", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{},
			},
		}
		cmd := commands.NewKeyCommand(configRepo, nil, nil)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "1Password integration is disabled")
	})

	t.Run("should return error when GetIdentity fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/dest-key.txt",
					Op:       &entities.OpConfig{Enabled: true, Vault: "Personal"},
				},
			},
		}
		opRepo := &doubles.MockOpSecretRepository{GetIdentityErr: assert.AnError}
		cmd := commands.NewKeyCommand(configRepo, &doubles.MockEncryptionService{}, opRepo)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to fetch age identity from 1Password")
	})

	t.Run("should return error when ImportKeyContent fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/dest-key.txt",
					Op:       &entities.OpConfig{Enabled: true, Vault: "Personal"},
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{ImportContentErr: assert.AnError}
		opRepo := &doubles.MockOpSecretRepository{Identity: "AGE-SECRET-KEY-1X"}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, opRepo)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to write age identity")
	})

	t.Run("should return error and write nothing when the identity's public key cannot be read", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/dest-key.txt",
					Op:       &entities.OpConfig{Enabled: true, Vault: "Personal"},
				},
			},
		}
		encryptionService := &doubles.MockEncryptionService{ExportErr: assert.AnError}
		opRepo := &doubles.MockOpSecretRepository{Identity: "AGE-SECRET-KEY-1X"}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, opRepo)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), `failed to read the age identity of 1Password item "aisync.age"`)
		assert.Equal(t, 0, encryptionService.ImportContentCalls)
	})

	t.Run("should return error when config save fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{
			Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity: "/tmp/dest-key.txt",
					Op:       &entities.OpConfig{Enabled: true, Vault: "Personal"},
				},
			},
			SaveErr: assert.AnError,
		}
		encryptionService := &doubles.MockEncryptionService{ExportedPublicKey: "age1k"}
		opRepo := &doubles.MockOpSecretRepository{Identity: "AGE-SECRET-KEY-1X"}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, opRepo)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to save config")
	})

	t.Run("should return error when config load fails", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{LoadErr: assert.AnError}
		cmd := commands.NewKeyCommand(configRepo, nil, nil)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to load config")
	})
}

func TestKeyCommand_PostQuantum(t *testing.T) {
	t.Parallel()

	t.Run("should generate a classic key when asked for one and the policy allows it", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
			Encryption: entities.EncryptionConfig{
				Identity:   "/tmp/test-key.txt",
				Recipients: []string{"age1classicother"},
			},
		}}
		encryptionService := &doubles.MockEncryptionService{GeneratedPublicKey: "age1classicnew"}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Generate("/tmp/config.yaml", entities.ClassicKey)

		// then
		require.NoError(t, err)
		assert.Equal(t, entities.ClassicKey, encryptionService.GenerateKind)
		assert.Equal(t, []string{"age1classicother", "age1classicnew"}, configRepo.SavedConfig.Encryption.Recipients)
	})

	t.Run("should refuse a classic key and write nothing when the policy refuses to encrypt to one",
		func(t *testing.T) {
			t.Parallel()
			for _, policy := range []entities.PostQuantumPolicy{
				entities.PostQuantumRequired, entities.PostQuantumAllowOnlyDecrypt,
			} {
				// given
				configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
					Encryption: entities.EncryptionConfig{Identity: "/tmp/test-key.txt"},
				}}
				encryptionService := &doubles.MockEncryptionService{Policy: policy}
				cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

				// when
				err := cmd.Generate("/tmp/config.yaml", entities.ClassicKey)

				// then
				require.Error(t, err, policy)
				assert.Contains(t, err.Error(), "classic X25519 key", policy)
				assert.Contains(t, err.Error(), "AGE_PQC_REQUIRED="+string(policy), policy)
				assert.Equal(t, 0, encryptionService.GenerateCalls, policy)
				assert.Equal(t, 0, configRepo.SaveCalls, policy)
			}
		})

	t.Run("should refuse a post-quantum key and keep the identity when the recipients are classic",
		func(t *testing.T) {
			t.Parallel()
			// given
			configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/test-key.txt",
					Recipients: []string{"age1classic"},
				},
			}}
			encryptionService := &doubles.MockEncryptionService{GeneratedPublicKey: "age1pq1new"}
			cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

			// when
			err := cmd.Generate("/tmp/config.yaml", entities.PostQuantumKey)

			// then
			require.Error(t, err)
			assert.Contains(t, err.Error(), "age cannot encrypt one file to both post-quantum and classic keys")
			assert.Contains(t, err.Error(), "aisync key rekey")
			assert.Contains(t, err.Error(), "--classic")
			assert.Equal(t, 0, encryptionService.GenerateCalls)
			assert.Equal(t, 0, configRepo.SaveCalls)
		})

	t.Run("should refuse a classic key when the recipients are post-quantum", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
			Encryption: entities.EncryptionConfig{Identity: "/tmp/test-key.txt", Recipients: []string{"age1pq1other"}},
		}}
		encryptionService := &doubles.MockEncryptionService{}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Generate("/tmp/config.yaml", entities.ClassicKey)

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "the new key is classic while 1 recipient(s)")
		assert.NotContains(t, err.Error(), "--classic")
		assert.Equal(t, 0, encryptionService.GenerateCalls)
	})

	t.Run("should return the policy's error and generate nothing when AGE_PQC_REQUIRED is invalid",
		func(t *testing.T) {
			t.Parallel()
			// given
			configRepo := &doubles.MockConfigRepository{Config: &entities.Config{}}
			encryptionService := &doubles.MockEncryptionService{PolicyErr: assert.AnError}
			cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

			// when
			err := cmd.Generate("/tmp/config.yaml", entities.PostQuantumKey)

			// then
			require.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, 0, encryptionService.GenerateCalls)
		})

	t.Run("should refuse to import a key of the other kind than the recipients and import nothing",
		func(t *testing.T) {
			t.Parallel()
			// given
			configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/dest-key.txt",
					Recipients: []string{"age1pq1other"},
				},
			}}
			encryptionService := &doubles.MockEncryptionService{ExportedPublicKey: "age1classic"}
			cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

			// when
			err := cmd.Import("/tmp/config.yaml", "/tmp/source-key.txt")

			// then
			require.Error(t, err)
			assert.Contains(t, err.Error(), "the key in /tmp/source-key.txt is classic")
			assert.Equal(t, "/tmp/source-key.txt", encryptionService.ExportIdentityPath)
			assert.Equal(t, 0, encryptionService.ImportCalls)
			assert.Equal(t, 0, configRepo.SaveCalls)
		})

	t.Run("should refuse to import a classic key when the policy refuses to encrypt to one", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
			Encryption: entities.EncryptionConfig{Identity: "/tmp/dest-key.txt"},
		}}
		encryptionService := &doubles.MockEncryptionService{
			ExportedPublicKey: "age1classic",
			Policy:            entities.PostQuantumAllowOnlyDecrypt,
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Import("/tmp/config.yaml", "/tmp/source-key.txt")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT refuses to encrypt to")
		assert.Equal(t, 0, encryptionService.ImportCalls)
	})

	t.Run("should import a post-quantum key under YES when the recipients are post-quantum", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
			Encryption: entities.EncryptionConfig{Identity: "/tmp/dest-key.txt", Recipients: []string{"age1pq1other"}},
		}}
		encryptionService := &doubles.MockEncryptionService{
			ExportedPublicKey: "age1pq1imported",
			Policy:            entities.PostQuantumRequired,
		}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.Import("/tmp/config.yaml", "/tmp/source-key.txt")

		// then
		require.NoError(t, err)
		assert.Equal(t, 1, encryptionService.ImportCalls)
		assert.Equal(t, []string{"age1pq1other", "age1pq1imported"}, configRepo.SavedConfig.Encryption.Recipients)
	})

	t.Run("should refuse a 1Password key of the other kind than the recipients and write nothing",
		func(t *testing.T) {
			t.Parallel()
			// given
			configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
				Encryption: entities.EncryptionConfig{
					Identity:   "/tmp/dest-key.txt",
					Recipients: []string{"age1classic"},
					Op:         &entities.OpConfig{Enabled: true, Vault: "Personal"},
				},
			}}
			encryptionService := &doubles.MockEncryptionService{ExportedPublicKey: "age1pq1fromop"}
			opRepo := &doubles.MockOpSecretRepository{Identity: "fixture-identity-placeholder"}
			cmd := commands.NewKeyCommand(configRepo, encryptionService, opRepo)

			// when
			err := cmd.ImportFromOp("/tmp/config.yaml")

			// then
			require.Error(t, err)
			assert.Contains(t, err.Error(), `the key in 1Password item "aisync.age" is post-quantum`)
			assert.Equal(t, 0, encryptionService.ImportContentCalls)
			assert.Equal(t, 0, configRepo.SaveCalls)
		})

	t.Run("should refuse a classic 1Password key under YES and write nothing", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
			Encryption: entities.EncryptionConfig{
				Identity: "/tmp/dest-key.txt",
				Op:       &entities.OpConfig{Enabled: true, Vault: "Personal"},
			},
		}}
		encryptionService := &doubles.MockEncryptionService{
			ExportedPublicKey: "age1classic",
			Policy:            entities.PostQuantumRequired,
		}
		opRepo := &doubles.MockOpSecretRepository{Identity: "fixture-identity-placeholder"}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, opRepo)

		// when
		err := cmd.ImportFromOp("/tmp/config.yaml")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "AGE_PQC_REQUIRED=YES")
		assert.Equal(t, 0, encryptionService.ImportContentCalls)
	})

	t.Run("should refuse a recipient of the other kind than the recipients listed", func(t *testing.T) {
		t.Parallel()
		cases := map[string][]string{
			"age1pq1newrecipient": {"age1classic"},
			"age1classicnew":      {"age1pq1existing"},
		}
		for recipient, listed := range cases {
			// given
			configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
				Encryption: entities.EncryptionConfig{Recipients: listed},
			}}
			cmd := commands.NewKeyCommand(configRepo, &doubles.MockEncryptionService{}, nil)

			// when
			err := cmd.AddRecipient("/tmp/config.yaml", recipient)

			// then
			require.Error(t, err, recipient)
			assert.Contains(
				t,
				err.Error(),
				"age cannot encrypt one file to both post-quantum and classic keys",
				recipient,
			)
			assert.Equal(t, 0, configRepo.SaveCalls, recipient)
		}
	})

	t.Run("should refuse a classic recipient when the policy refuses to encrypt to one", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{}}
		encryptionService := &doubles.MockEncryptionService{Policy: entities.PostQuantumRequired}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.AddRecipient("/tmp/config.yaml", "age1classic")

		// then
		require.Error(t, err)
		assert.Contains(t, err.Error(), "the recipient age1classic is a classic X25519 key")
		assert.Equal(t, 0, configRepo.SaveCalls)
	})

	t.Run("should refuse a recipient age cannot encrypt to", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{}}
		encryptionService := &doubles.MockEncryptionService{EncryptErr: assert.AnError}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.AddRecipient("/tmp/config.yaml", "age1pq1notarecipient")

		// then
		require.ErrorIs(t, err, assert.AnError)
		assert.Contains(t, err.Error(), "cannot be encrypted to")
		assert.Equal(t, 0, configRepo.SaveCalls)
	})

	t.Run("should add a post-quantum recipient to post-quantum recipients under YES", func(t *testing.T) {
		t.Parallel()
		// given
		configRepo := &doubles.MockConfigRepository{Config: &entities.Config{
			Encryption: entities.EncryptionConfig{Recipients: []string{"age1pq1existing"}},
		}}
		encryptionService := &doubles.MockEncryptionService{Policy: entities.PostQuantumRequired}
		cmd := commands.NewKeyCommand(configRepo, encryptionService, nil)

		// when
		err := cmd.AddRecipient("/tmp/config.yaml", "age1pq1phone")

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"age1pq1existing", "age1pq1phone"}, configRepo.SavedConfig.Encryption.Recipients)
	})
}
