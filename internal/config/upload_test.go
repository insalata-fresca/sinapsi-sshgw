package config

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http/httptest"
	"os"
	"testing"
)

func TestUploadSettings(t *testing.T) {
	t.Setenv("SSHGW_UPLOAD_ADDR", "127.0.0.1:0")
	t.Setenv("SSHGW_UPLOAD_PEP_IP", "127.0.0.1")
	o, err := UploadFromEnvironment()
	if err != nil || o.TLS != nil || o.Limit != 4<<20 || o.TTL != 60 {
		t.Fatalf("defaults: %+v %v", o, err)
	}
	for k, v := range map[string]string{"SSHGW_UPLOAD_ADDR": "0.0.0.0:9000", "SSHGW_UPLOAD_PEP_IP": "bad", "SSHGW_UPLOAD_MAX_BYTES": "33554433", "SSHGW_UPLOAD_TTL_SECONDS": "301", "SSHGW_OPENCLOUD_HOST": "user@cloud", "SSHGW_UPLOAD_TLS_CERT": "missing", "SSHGW_OPENCLOUD_CA": "missing"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if _, err := UploadFromEnvironment(); err == nil {
				t.Fatal("unsafe setting accepted")
			}
		})
	}
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	pair := fixture.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for k, b := range map[string]*pem.Block{
		"SSHGW_UPLOAD_TLS_CERT": {Type: "CERTIFICATE", Bytes: pair.Certificate[0]},
		"SSHGW_UPLOAD_TLS_KEY":  {Type: "PRIVATE KEY", Bytes: key},
	} {
		if err := os.WriteFile(dir+"/"+k, pem.EncodeToMemory(b), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(k, dir+"/"+k)
	}
	t.Setenv("SSHGW_UPLOAD_ADDR", ":9090")
	t.Setenv("SSHGW_UPLOAD_CLIENT_CA", os.Getenv("SSHGW_UPLOAD_TLS_CERT"))
	t.Setenv("SSHGW_OPENCLOUD_CA", os.Getenv("SSHGW_UPLOAD_TLS_CERT"))
	o, err = UploadFromEnvironment()
	if err != nil || o.CloudRoots == nil || o.TLS.ClientAuth != tls.RequireAndVerifyClientCert || o.TLS.ClientCAs == nil {
		t.Fatalf("TLS options: %v", err)
	}
}
