package peer

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// KeyStore defines save/load for identities.
type KeyStore interface {
	Load(ctx context.Context) (*Identity, error)
	Save(ctx context.Context, id *Identity) error
}

func (k RawSeedKeyStore) Save(ctx context.Context, id *Identity) error {
    _ = ctx
    if err := ensureDir(k.Path); err != nil {
        return err
    }
    if len(id.PrivKey) < ed25519.SeedSize {
        return errors.New("invalid ed25519 private key")
    }
    seed := []byte(id.PrivKey[:ed25519.SeedSize])
    return os.WriteFile(k.Path, seed, 0o600)
}
// ensureDir ensures the parent dir exists with user-only perms when possible.
func ensureDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o700)
}

// PEMKeyStore stores the private key as PKCS#8 in a PEM file.
type PEMKeyStore struct {
    Path       string
    Passphrase []byte // optional; if nil or empty, store unencrypted
}

func (k PEMKeyStore) Load(ctx context.Context) (*Identity, error) {
    _ = ctx
    b, err := os.ReadFile(k.Path)
    if err != nil {
        return nil, err
    }
    block, _ := pem.Decode(b)
    if block == nil {
        return nil, errors.New("invalid PEM data")
    }
    var der []byte
    if x509.IsEncryptedPEMBlock(block) {
        if len(k.Passphrase) == 0 {
            return nil, errors.New("keystore requires passphrase")
        }
        der, err = x509.DecryptPEMBlock(block, k.Passphrase)
        if err != nil {
            return nil, fmt.Errorf("decrypt pem: %w", err)
        }
    } else {
        der = block.Bytes
    }
    pkAny, err := x509.ParsePKCS8PrivateKey(der)
    if err != nil {
        return nil, fmt.Errorf("parse pkcs8: %w", err)
    }
    priv, ok := pkAny.(ed25519.PrivateKey)
    if !ok {
        return nil, errors.New("not an ed25519 key")
    }
    pub := priv.Public().(ed25519.PublicKey)
    return &Identity{
        PeerID:  encodePeerID(pub),
        PrivKey: priv,
        PubKey:  pub,
        Meta:    Meta{PublicKey: pub},
    }, nil
}

func (k PEMKeyStore) Save(ctx context.Context, id *Identity) error {
    _ = ctx
    if err := ensureDir(k.Path); err != nil {
        return err
    }
	der, err := x509.MarshalPKCS8PrivateKey(ed25519.PrivateKey(id.PrivKey))
	if err != nil {
		return fmt.Errorf("marshal pkcs8: %w", err)
	}
	var block *pem.Block
    if len(k.Passphrase) > 0 {
        block, err = x509.EncryptPEMBlock(nil, "PRIVATE KEY", der, k.Passphrase, x509.PEMCipherAES256)
        if err != nil {
            return fmt.Errorf("encrypt pem: %w", err)
        }
    } else {
        block = &pem.Block{Type: "PRIVATE KEY", Bytes: der}
    }
	f, err := os.OpenFile(k.Path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fs.FileMode(0o600))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := pem.Encode(f, block); err != nil {
		return err
	}
	return nil
}

// RawSeedKeyStore stores only the 32-byte seed.
type RawSeedKeyStore struct {
    Path string
}

func (k RawSeedKeyStore) Load(ctx context.Context) (*Identity, error) {
    _ = ctx
    seed, err := os.ReadFile(k.Path)
    if err != nil {
        return nil, err
    }
    if len(seed) != ed25519.SeedSize {
        return nil, fmt.Errorf("invalid seed length: %d", len(seed))
    }
    priv := ed25519.NewKeyFromSeed(seed)
    pub := priv.Public().(ed25519.PublicKey)
    return &Identity{PeerID: encodePeerID(pub), PrivKey: priv, PubKey: pub, Meta: Meta{PublicKey: pub}}, nil
}

// LoadOrCreate selects a keystore, loads identity if present, else creates and saves one.
type LoadOptions struct {
    Store KeyStore
    Host  string
    Port  int
    Type  string // NodeType
}

func LoadOrCreate(ctx context.Context, opts LoadOptions) (*Identity, error) {
    if opts.Store == nil {
        return nil, errors.New("LoadOptions.Store is required")
    }
    if id, err := opts.Store.Load(ctx); err == nil {
        // Keep existing meta, but update visible fields
        id.Meta.Host = opts.Host
        id.Meta.Port = opts.Port
        id.Meta.NodeType = opts.Type
        // Update sidecar metadata
        _ = saveSidecar(sidecarPath(opts.Store), id, false)
        return id, nil
    }
    // Create new
    id, err := Generate(opts.Host, opts.Port, opts.Type)
    if err != nil {
        return nil, err
    }
    if err := opts.Store.Save(ctx, id); err != nil {
        return nil, err
    }
    // Create sidecar metadata
    _ = saveSidecar(sidecarPath(opts.Store), id, true)
    return id, nil
}

// sidecarPath derives identity sidecar path from the keystore path.
func sidecarPath(store KeyStore) string {
    switch s := store.(type) {
    case PEMKeyStore:
        base := s.Path
        if strings.HasSuffix(strings.ToLower(base), ".pem") {
            base = strings.TrimSuffix(base, filepath.Ext(base))
        }
        return base + ".json"
    case RawSeedKeyStore:
        base := s.Path
        if strings.HasSuffix(strings.ToLower(base), ".seed") {
            base = strings.TrimSuffix(base, filepath.Ext(base))
        }
        return base + ".json"
    default:
        return "identity.json"
    }
}

// sidecar model
type identitySidecar struct {
    PeerID    string    `json:"peerId"`
    NodeType  string    `json:"nodeType"`
    CreatedAt time.Time `json:"createdAt"`
    UpdatedAt time.Time `json:"updatedAt"`
}

func saveSidecar(path string, id *Identity, isCreate bool) error {
    if err := ensureDir(path); err != nil {
        return err
    }
    now := time.Now().UTC()
    sc := identitySidecar{
        PeerID:   string(id.PeerID),
        NodeType: id.Meta.NodeType,
        UpdatedAt: now,
    }
    if isCreate {
        sc.CreatedAt = now
    } else {
        // try to preserve CreatedAt
        if prev, err := os.ReadFile(path); err == nil {
            var old identitySidecar
            if json.Unmarshal(prev, &old) == nil {
                sc.CreatedAt = old.CreatedAt
            }
        }
    }
    b, _ := json.MarshalIndent(sc, "", "  ")
    return os.WriteFile(path, b, 0o600)
}
