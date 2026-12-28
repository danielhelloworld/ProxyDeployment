package deploy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/curve25519"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
)

var certFileSanitizer = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// GenerateX25519Keypair creates a Curve25519 keypair in xray-core's raw URL-safe base64 format.
func GenerateX25519Keypair() (privateKey, publicKey string, err error) {
	var priv [32]byte
	if _, err = rand.Read(priv[:]); err != nil {
		return "", "", err
	}
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64

	var pub [32]byte
	curve25519.ScalarBaseMult(&pub, &priv)
	return base64.RawURLEncoding.EncodeToString(priv[:]), base64.RawURLEncoding.EncodeToString(pub[:]), nil
}

// GenerateShortIDs creates REALITY hex short IDs (8 bytes each).
func GenerateShortIDs(count int) []string {
	if count <= 0 {
		count = 2
	}
	out := make([]string, 0, count)
	for range count {
		buf := make([]byte, 8)
		_, _ = rand.Read(buf)
		out = append(out, hex.EncodeToString(buf))
	}
	return out
}

// GenerateSS2022Key generates a base64 key sized to the Shadowsocks 2022 cipher.
func GenerateSS2022Key(method string) (string, error) {
	size := 16
	if strings.Contains(method, "256") || strings.Contains(method, "chacha20") {
		size = 32
	}
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

// GenerateRandomTokenHex returns a cryptographically random hex string of byteLen*2 chars.
func GenerateRandomTokenHex(byteLen int) (string, error) {
	if byteLen <= 0 {
		byteLen = 16
	}
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// GenerateSelfSignedCert writes a 10-year ECDSA P-256 certificate pair for zero-domain QUIC/TLS inbounds.
func GenerateSelfSignedCert(sni string, certDir string) (certPath, keyPath, sha256Pin string, err error) {
	host := strings.TrimSpace(sni)
	if host == "" {
		host = "bing.com"
	}
	if certDir == "" {
		certDir = filepath.Join(config.GetDBFolderPath(), "deploy-certs")
	}
	if err = os.MkdirAll(certDir, 0o700); err != nil {
		return "", "", "", fmt.Errorf("create deploy cert dir: %w", err)
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", "", err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: host},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	if ip := net.ParseIP(host); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{host}
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, priv.Public(), priv)
	if err != nil {
		return "", "", "", err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", "", err
	}

	sum := sha256.Sum256(der)
	sha256Pin = hex.EncodeToString(sum[:])

	suffix, _ := GenerateRandomTokenHex(4)
	safeHost := certFileSanitizer.ReplaceAllString(host, "_")
	if len(safeHost) > 32 {
		safeHost = safeHost[:32]
	}
	base := fmt.Sprintf("%s-%s", safeHost, suffix)
	certPath = filepath.Join(certDir, base+".crt")
	keyPath = filepath.Join(certDir, base+".key")

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err = os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return "", "", "", err
	}
	if err = os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		_ = os.Remove(certPath)
		return "", "", "", err
	}
	return certPath, keyPath, sha256Pin, nil
}
