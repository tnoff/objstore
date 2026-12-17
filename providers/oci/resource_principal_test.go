// Copyright (c) The Thanos Authors.
// Licensed under the Apache License 2.0.

package oci

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/efficientgo/core/testutil"
	"github.com/go-kit/log"
)

func testJWT(t *testing.T, exp time.Time, marker string) string {
	t.Helper()
	enc := func(v any) string {
		b, err := json.Marshal(v)
		testutil.Ok(t, err)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	// The SDK only parses the payload, so the signature is a placeholder.
	return enc(map[string]string{"alg": "RS256"}) + "." +
		enc(map[string]any{"exp": exp.Unix(), "marker": marker, "res_tenant": "ocid1.tenancy.oc1..test", "res_compartment": "ocid1.compartment.oc1..test"}) + ".sig"
}

func writeResourcePrincipalFiles(t *testing.T, token string) (rpstPath string) {
	t.Helper()
	dir := t.TempDir()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	testutil.Ok(t, err)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	pemPath := filepath.Join(dir, "private.pem")
	testutil.Ok(t, os.WriteFile(pemPath, pemBytes, 0o600))

	rpstPath = filepath.Join(dir, "rpst")
	testutil.Ok(t, os.WriteFile(rpstPath, []byte(token), 0o600))

	t.Setenv("OCI_RESOURCE_PRINCIPAL_VERSION", "2.2")
	t.Setenv("OCI_RESOURCE_PRINCIPAL_RPST", rpstPath)
	t.Setenv("OCI_RESOURCE_PRINCIPAL_PRIVATE_PEM", pemPath)
	t.Setenv("OCI_RESOURCE_PRINCIPAL_REGION", "us-sanjose-1")
	return rpstPath
}

func TestResourcePrincipalProvider(t *testing.T) {
	t.Run("region from environment", func(t *testing.T) {
		writeResourcePrincipalFiles(t, testJWT(t, time.Now().Add(time.Hour), "a"))
		p, err := newResourcePrincipalConfigurationProvider("")
		testutil.Ok(t, err)
		region, err := p.Region()
		testutil.Ok(t, err)
		testutil.Equals(t, "us-sanjose-1", region)
	})

	t.Run("region from config wins", func(t *testing.T) {
		writeResourcePrincipalFiles(t, testJWT(t, time.Now().Add(time.Hour), "a"))
		p, err := newResourcePrincipalConfigurationProvider("us-ashburn-1")
		testutil.Ok(t, err)
		region, err := p.Region()
		testutil.Ok(t, err)
		testutil.Equals(t, "us-ashburn-1", region)
	})

	t.Run("missing environment is an error", func(t *testing.T) {
		t.Setenv("OCI_RESOURCE_PRINCIPAL_VERSION", "")
		testutil.Ok(t, os.Unsetenv("OCI_RESOURCE_PRINCIPAL_VERSION"))
		_, err := newResourcePrincipalConfigurationProvider("us-sanjose-1")
		testutil.NotOk(t, err)
	})

	t.Run("token file is re-read once the cached token expires", func(t *testing.T) {
		// Already inside the SDK's expiry buffer, so every call re-reads the file.
		rpst := writeResourcePrincipalFiles(t, testJWT(t, time.Now().Add(-time.Minute), "old"))
		p, err := newResourcePrincipalConfigurationProvider("")
		testutil.Ok(t, err)

		first, err := p.KeyID()
		testutil.Ok(t, err)
		testutil.Equals(t, "ST$"+tokenOf(t, rpst), first)

		// The sidecar replaces the file by rename; the next signature must use the new token.
		fresh := testJWT(t, time.Now().Add(time.Hour), "new")
		tmp := rpst + ".tmp"
		testutil.Ok(t, os.WriteFile(tmp, []byte(fresh), 0o600))
		testutil.Ok(t, os.Rename(tmp, rpst))

		second, err := p.KeyID()
		testutil.Ok(t, err)
		testutil.Equals(t, "ST$"+fresh, second)

		// A still-valid token is cached, not re-read.
		testutil.Ok(t, os.WriteFile(rpst, []byte(testJWT(t, time.Now().Add(2*time.Hour), "ignored")), 0o600))
		third, err := p.KeyID()
		testutil.Ok(t, err)
		testutil.Equals(t, "ST$"+fresh, third)
	})
}

func tokenOf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	testutil.Ok(t, err)
	return string(b)
}

func TestNewBucketResourcePrincipalSkipsNamespaceLookup(t *testing.T) {
	writeResourcePrincipalFiles(t, testJWT(t, time.Now().Add(time.Hour), "a"))
	cfg := []byte("provider: resource-principal\nbucket: b\nregion: us-sanjose-1\nnamespace: tnoff\n")

	// A namespace in the config means no GetNamespace call, so this needs no network.
	bkt, err := NewBucket(log.NewNopLogger(), cfg, nil)
	testutil.Ok(t, err)
	testutil.Equals(t, "tnoff", bkt.namespace)
	testutil.Equals(t, "b", bkt.Name())
}
