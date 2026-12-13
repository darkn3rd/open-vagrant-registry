package server

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"

	"gocloud.dev/secrets/localsecrets"

	"github.com/darkn3rd/open-vagrant-registry/internal/config"
	"github.com/darkn3rd/open-vagrant-registry/internal/db"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	d, err := db.Open(testDatabaseURL(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return store.New(d)
}

func localKeeper(t *testing.T) string {
	t.Helper()
	k, err := localsecrets.NewRandomKey()
	if err != nil {
		t.Fatal(err)
	}
	return "base64key://" + base64.URLEncoding.EncodeToString(k[:])
}

func TestSigningKey(t *testing.T) {
	ctx := context.Background()
	keeper := localKeeper(t)
	get := func(st *store.Store, k string) string {
		v, err := st.GetSetting(ctx, k)
		if errors.Is(err, store.ErrNotFound) {
			return ""
		}
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	t.Run("OVR_SECRET_KEY wins and nothing is stored", func(t *testing.T) {
		st := testStore(t)
		key, err := signingKey(ctx, st, config.Config{SecretKey: "given", SecretsKeeper: keeper})
		if err != nil || key != "given" {
			t.Fatalf("key %q err %v", key, err)
		}
		if get(st, plainKeySetting)+get(st, encryptedKeySetting) != "" {
			t.Error("a key was stored")
		}
	})

	t.Run("without a keeper the key is plain and stable", func(t *testing.T) {
		st := testStore(t)
		a, err := signingKey(ctx, st, config.Config{})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := signingKey(ctx, st, config.Config{})
		if a == "" || a != b || get(st, plainKeySetting) != a {
			t.Errorf("keys %q %q, stored %q", a, b, get(st, plainKeySetting))
		}
	})

	t.Run("with a keeper only ciphertext is stored", func(t *testing.T) {
		st := testStore(t)
		a, err := signingKey(ctx, st, config.Config{SecretsKeeper: keeper})
		if err != nil {
			t.Fatal(err)
		}
		b, err := signingKey(ctx, st, config.Config{SecretsKeeper: keeper})
		if err != nil || a != b {
			t.Fatalf("keys %q %q err %v", a, b, err)
		}
		enc := get(st, encryptedKeySetting)
		if !strings.HasPrefix(enc, "v1:base64key:") || strings.Contains(enc, a) || get(st, plainKeySetting) != "" {
			t.Errorf("stored %q, plain %q", enc, get(st, plainKeySetting))
		}
	})

	t.Run("an existing plain key is encrypted and kept", func(t *testing.T) {
		st := testStore(t)
		plain, _ := signingKey(ctx, st, config.Config{})
		key, err := signingKey(ctx, st, config.Config{SecretsKeeper: keeper})
		if err != nil {
			t.Fatal(err)
		}
		if key != plain {
			t.Errorf("key changed: signed URLs and sign-ins in flight would break")
		}
		if get(st, plainKeySetting) != "" || get(st, encryptedKeySetting) == "" {
			t.Error("plain key left behind or nothing encrypted")
		}
	})

	t.Run("an encrypted key needs its keeper", func(t *testing.T) {
		st := testStore(t)
		signingKey(ctx, st, config.Config{SecretsKeeper: keeper})
		_, err := signingKey(ctx, st, config.Config{})
		if err == nil || !strings.Contains(err.Error(), "encrypted with base64key") {
			t.Errorf("no keeper: %v", err)
		}
		_, err = signingKey(ctx, st, config.Config{SecretsKeeper: localKeeper(t)})
		if err == nil || !strings.Contains(err.Error(), "decrypting the signing key") {
			t.Errorf("wrong keeper: %v", err)
		}
	})
}

// With a Transit key in Vault: OVR_TEST_VAULT_KEEPER=hashivault://ovr-test,
// plus VAULT_ADDR and VAULT_TOKEN.
func TestSigningKeyVault(t *testing.T) {
	keeper := os.Getenv("OVR_TEST_VAULT_KEEPER")
	if keeper == "" {
		t.Skip("OVR_TEST_VAULT_KEEPER is not set")
	}
	ctx := context.Background()
	st := testStore(t)
	plain, _ := signingKey(ctx, st, config.Config{})
	key, err := signingKey(ctx, st, config.Config{SecretsKeeper: keeper})
	if err != nil {
		t.Fatal(err)
	}
	again, err := signingKey(ctx, st, config.Config{SecretsKeeper: keeper})
	if err != nil || key != plain || again != plain {
		t.Fatalf("keys %q %q %q err %v", plain, key, again, err)
	}
	enc, _ := st.GetSetting(ctx, encryptedKeySetting)
	if !strings.HasPrefix(enc, "v1:hashivault:") {
		t.Errorf("stored %q", enc)
	}
}
