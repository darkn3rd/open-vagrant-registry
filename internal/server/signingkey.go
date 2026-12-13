package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"gocloud.dev/secrets"
	_ "gocloud.dev/secrets/awskms"
	_ "gocloud.dev/secrets/azurekeyvault"
	_ "gocloud.dev/secrets/gcpkms"
	_ "gocloud.dev/secrets/hashivault"
	_ "gocloud.dev/secrets/localsecrets"

	"github.com/darkn3rd/open-vagrant-registry/internal/config"
	"github.com/darkn3rd/open-vagrant-registry/internal/store"
)

// Settings rows for the generated signing key: in plain text, or encrypted
// as "v1:<keeper scheme>:<base64 ciphertext>".
const (
	plainKeySetting     = "secret_key"
	encryptedKeySetting = "secret_key_encrypted"
)

// signingKey returns the key that signs storage URLs and the sign-in state
// cookie: OVR_SECRET_KEY when set, else one generated once and kept in the
// database, encrypted when a secrets keeper is configured.
func signingKey(ctx context.Context, st *store.Store, c config.Config) (string, error) {
	if c.SecretKey != "" {
		return c.SecretKey, nil
	}
	if c.SecretsKeeper == "" {
		return plainKey(ctx, st)
	}
	keeper, err := secrets.OpenKeeper(ctx, c.SecretsKeeper)
	if err != nil {
		return "", fmt.Errorf("secrets keeper: %w", err)
	}
	defer keeper.Close()
	scheme := schemeOf(c.SecretsKeeper)

	stored, err := st.GetSetting(ctx, encryptedKeySetting)
	if errors.Is(err, store.ErrNotFound) {
		if stored, err = encryptNewKey(ctx, st, keeper, scheme); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	key, err := decryptKey(ctx, keeper, scheme, stored)
	if err != nil {
		return "", err
	}
	// Only once the encrypted copy is stored and readable does the plain
	// one go.
	if err := st.DeleteSetting(ctx, plainKeySetting); err != nil {
		return "", err
	}
	return key, nil
}

// plainKey is the key without a keeper: generated once, kept unencrypted.
func plainKey(ctx context.Context, st *store.Store) (string, error) {
	if stored, err := st.GetSetting(ctx, encryptedKeySetting); err == nil {
		return "", fmt.Errorf("the signing key in the database is encrypted with %s; set secrets.keeper_url (OVR_SECRETS_KEEPER) to that keeper, or OVR_SECRET_KEY",
			schemeOf(stored[strings.Index(stored, ":")+1:]))
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	key, err := st.SetSettingIfAbsent(ctx, plainKeySetting, newKey())
	if err != nil {
		return "", err
	}
	slog.Warn("the generated signing key is kept unencrypted in the database; set secrets.keeper_url (OVR_SECRETS_KEEPER) to encrypt it, or set OVR_SECRET_KEY")
	return key, nil
}

// encryptNewKey stores an encrypted key: the plain one already in the
// database, so signed URLs and sign-ins in flight stay valid, or a new one.
// It returns whatever ends up stored, which is another server's key if one
// got there first.
func encryptNewKey(ctx context.Context, st *store.Store, keeper *secrets.Keeper, scheme string) (string, error) {
	key, err := st.GetSetting(ctx, plainKeySetting)
	moved := err == nil
	if errors.Is(err, store.ErrNotFound) {
		key = newKey()
	} else if err != nil {
		return "", err
	}
	ct, err := keeper.Encrypt(ctx, []byte(key))
	if err != nil {
		return "", fmt.Errorf("encrypting the signing key with %s: %w", scheme, err)
	}
	stored, err := st.SetSettingIfAbsent(ctx, encryptedKeySetting, "v1:"+scheme+":"+base64.StdEncoding.EncodeToString(ct))
	if err != nil {
		return "", err
	}
	if moved {
		slog.Info("signing key in the database is now encrypted", "keeper", scheme)
	}
	return stored, nil
}

func decryptKey(ctx context.Context, keeper *secrets.Keeper, scheme, stored string) (string, error) {
	parts := strings.SplitN(stored, ":", 3)
	if len(parts) != 3 || parts[0] != "v1" {
		return "", errors.New("the encrypted signing key in the database is not in a format this version reads")
	}
	ct, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("the encrypted signing key in the database is damaged: %w", err)
	}
	pt, err := keeper.Decrypt(ctx, ct)
	if err != nil {
		hint := ""
		if parts[1] != scheme {
			hint = fmt.Sprintf(" (it was encrypted with %s)", parts[1])
		}
		return "", fmt.Errorf("decrypting the signing key with %s%s: %w", scheme, hint, err)
	}
	return string(pt), nil
}

func newKey() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func schemeOf(keeperURL string) string {
	if u, err := url.Parse(keeperURL); err == nil && u.Scheme != "" {
		return u.Scheme
	}
	return strings.SplitN(keeperURL, ":", 2)[0]
}
