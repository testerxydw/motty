package dbclient

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
	"net"
	"testing"
	"time"
)

func TestRedisTLSConfig(t *testing.T) {
	t.Parallel()
	options, err := redisOptions(Config{
		Kind:       Redis,
		Address:    "db.internal:6379",
		ServerName: "certificate.example",
		TLS:        true,
		Timeout:    2 * time.Second,
	})
	if err != nil {
		t.Fatalf("redisOptions: %v", err)
	}
	if options.TLSConfig == nil {
		t.Fatal("redisOptions returned no TLS config")
	}
	if options.TLSConfig.ServerName != "certificate.example" || options.TLSConfig.InsecureSkipVerify {
		t.Fatalf("TLS config = %#v; want certificate verification for certificate.example", options.TLSConfig)
	}
	if options.TLSConfig.MinVersion < tls.VersionTLS12 {
		t.Fatalf("TLS minimum version = %x; want at least TLS 1.2", options.TLSConfig.MinVersion)
	}
}

func TestRedisInjectedDialerVerifiesTLS(t *testing.T) {
	t.Parallel()
	certificate := newRedisTestCertificate(t)
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	cfg := Config{
		Kind:       Redis,
		Address:    "db.test:6379",
		ServerName: "db.test",
		TLS:        true,
		Timeout:    time.Second,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return clientConn, nil
		},
	}
	options, err := redisOptions(cfg)
	if err != nil {
		t.Fatalf("redisOptions: %v", err)
	}
	serverDone := make(chan error, 1)
	go func() {
		conn := tls.Server(serverConn, &tls.Config{Certificates: []tls.Certificate{certificate}})
		serverDone <- conn.Handshake()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := options.Dialer(ctx, "tcp", cfg.Address)
	if conn != nil {
		_ = conn.Close()
		t.Fatal("TLS dialer accepted an untrusted certificate")
	}
	var unknownAuthority x509.UnknownAuthorityError
	if !errors.As(err, &unknownAuthority) {
		t.Fatalf("TLS dialer error = %v; want x509.UnknownAuthorityError", err)
	}
	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("TLS server handshake did not stop")
	}
}

func newRedisTestCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate TLS key: %v", err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		DNSNames:              []string{"db.test"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, publicKey, privateKey)
	if err != nil {
		t.Fatalf("create TLS certificate: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: privateKey}
}
