package httpserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// LoadCertificate reads a server's key and certificate from the file that
// [EnsureCertificate] made, which it leaves to its owner alone. The error
// wraps [fs.ErrNotExist] when there is no such file.
func LoadCertificate(path string) (tls.Certificate, error) {
	info, err := os.Stat(path)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("the server's certificate: %w", err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		if err := os.Chmod(path, perm&0o700); err != nil {
			return tls.Certificate{}, fmt.Errorf("the server's certificate: %w", err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("the server's certificate: %w", err)
	}
	cert, err := tls.X509KeyPair(b, b)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("the server's certificate in %s is damaged (%w): restore the file, or delete it to have a new one made, after which every client needs a new connection code", path, err)
	}
	return cert, nil
}

// EnsureCertificate is LoadCertificate, first making the file if it is
// missing. It never replaces one, since clients trust only the key they
// were told of.
func EnsureCertificate(path string) (tls.Certificate, error) {
	cert, err := LoadCertificate(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return cert, err
	}
	b, err := newCertificate()
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("making the server's certificate: %w", err)
	}
	if err := createFile(path, b); err != nil && !errors.Is(err, fs.ErrExist) {
		return tls.Certificate{}, fmt.Errorf("saving the server's certificate: %w", err)
	}
	// If another process made the file meanwhile, that one counts.
	return LoadCertificate(path)
}

// newCertificate makes a key and a certificate for it, as PEM. Clients look
// only at the key, so the rest says as little as it can and never expires.
func newCertificate() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		Subject:     pkix.Name{CommonName: "todomux"},
		NotBefore:   time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), // a clock may be wrong
		NotAfter:    time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return append(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})...), nil
}

// createFile writes a new file that only its owner can read. It appears
// whole or not at all, and fails with [fs.ErrExist] if there is one. A
// directory it has to make, where the default database goes too, is its
// owner's alone as well.
func createFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Link(f.Name(), path) // unlike a rename, never over another
}
