package security

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestKey(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "private.pem")
	data := pem.EncodeToMemory(&pem.Block{
		Type: "PRIVATE KEY", Bytes: mustPKCS8(t, key),
	})
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustPKCS8(t *testing.T, key *rsa.PrivateKey) []byte {
	t.Helper()
	data, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSigningKeyLoadedFromPEMSurvivesRestart(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	path := writeTestKey(t, key)
	first, err := LoadPrivateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadPrivateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	initial := NewRSAIssuer(first, 15*time.Minute)
	restarted := NewRSAIssuer(second, 15*time.Minute)
	if string(initial.JWKSJSON()) != string(restarted.JWKSJSON()) {
		t.Fatal("JWKS changed when Auth restarted with the same mounted key")
	}
	if _, err := LoadPrivateKey(filepath.Join(t.TempDir(), "missing.pem")); err == nil {
		t.Fatal("missing signing key must fail closed")
	}
}

func TestRotationPublishesPreviousPublicKeyWithoutPrivateMaterial(t *testing.T) {
	oldKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	currentKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "old-public.pem")
	encoded, err := x509.MarshalPKIXPublicKey(&oldKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded}), 0600); err != nil {
		t.Fatal(err)
	}
	previous, err := LoadPreviousPublicKeys([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	issuer := NewRSAIssuerWithPrevious(currentKey, previous, 15*time.Minute)
	var jwks struct {
		Keys []struct {
			Kid string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(issuer.JWKSJSON(), &jwks); err != nil {
		t.Fatal(err)
	}
	if len(jwks.Keys) != 2 || jwks.Keys[0].Kid != KidFor(&currentKey.PublicKey) ||
		jwks.Keys[1].Kid != KidFor(&oldKey.PublicKey) {
		t.Fatalf("rotation must publish both verification keys, got %+v", jwks.Keys)
	}
	if _, err := LoadPreviousPublicKeys([]string{"missing.pem"}); err == nil {
		t.Fatal("missing previous verification key must fail startup")
	}
}
