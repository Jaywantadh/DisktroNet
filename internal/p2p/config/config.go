package config

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"disktronet/internal/p2p/peer"
)

// Options controls identity and keystore selection.
type Options struct {
	// KeystoreType: "PEM" or "RAW". If empty, uses env then defaults to PEM.
	KeystoreType string
	// Paths can be overridden; if empty, sensible defaults are used.
	PEMPath  string
	RAWPath  string
	// Optional passphrase for PEM keystore.
	Passphrase []byte
	// Identity metadata
	Host string
	Port int
	Type string // NodeType
}

// DefaultPaths returns default keystore file paths in the user's home.
func DefaultPaths() (pemPath, rawPath string) {
	home, _ := os.UserHomeDir()
	base := ".disktronet"
	if runtime.GOOS == "windows" {
		// same subdir naming for Windows under USERPROFILE
	}
	dir := filepath.Join(home, base)
	return filepath.Join(dir, "identity.pem"), filepath.Join(dir, "identity.seed")
}

// ResolveStore builds a peer.KeyStore from Options and environment variables.
// Env vars:
//   DISKTRONET_KEYSTORE = PEM | RAW
//   DISKTRONET_PASSPHRASE = passphrase for PEM (optional)
//   DISKTRONET_PEM_PATH, DISKTRONET_RAW_PATH to override paths
func ResolveStore(opts Options) peer.KeyStore {
	kt := opts.KeystoreType
	if kt == "" {
		kt = os.Getenv("DISKTRONET_KEYSTORE")
	}
	pemPath := opts.PEMPath
	rawPath := opts.RAWPath
	if pemPath == "" || rawPath == "" {
		defPem, defRaw := DefaultPaths()
		if pemPath == "" {
			pemPath = os.Getenv("DISKTRONET_PEM_PATH")
			if pemPath == "" {
				pemPath = defPem
			}
		}
		if rawPath == "" {
			rawPath = os.Getenv("DISKTRONET_RAW_PATH")
			if rawPath == "" {
				rawPath = defRaw
			}
		}
	}
	pass := opts.Passphrase
	if len(pass) == 0 {
		if p := os.Getenv("DISKTRONET_PASSPHRASE"); p != "" {
			pass = []byte(p)
		}
	}
	if kt == "RAW" {
		return peer.RawSeedKeyStore{Path: rawPath}
	}
	// default PEM
	return peer.PEMKeyStore{Path: pemPath, Passphrase: pass}
}

// NewIdentity loads or creates the node identity according to the options and env.
func NewIdentity(ctx context.Context, opts Options) (*peer.Identity, error) {
	store := ResolveStore(opts)
	return peer.LoadOrCreate(ctx, peer.LoadOptions{
		Store: store,
		Host:  opts.Host,
		Port:  opts.Port,
		Type:  opts.Type,
	})
}
