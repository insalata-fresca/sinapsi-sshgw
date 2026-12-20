package config

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const MaxUploadBytes = 32 << 20

type UploadOptions struct {
	Address    string
	TLS        *tls.Config
	Peer       netip.Addr
	Limit, TTL int
	CloudHost  string
	CloudRoots *x509.CertPool
}

func UploadFromEnvironment() (UploadOptions, error) {
	var o UploadOptions
	o.Address = os.Getenv("SSHGW_UPLOAD_ADDR")
	if o.Address == "" {
		return o, nil
	}
	peer, err := netip.ParseAddr(os.Getenv("SSHGW_UPLOAD_PEP_IP"))
	if err != nil || peer.IsUnspecified() {
		return o, errors.New("SSHGW_UPLOAD_PEP_IP must identify the MCP policy enforcement point")
	}
	o.Peer = peer.Unmap()
	o.Limit, o.TTL = 4<<20, 60
	for _, opt := range []numericOption{{"SSHGW_UPLOAD_MAX_BYTES", &o.Limit, MaxUploadBytes}, {"SSHGW_UPLOAD_TTL_SECONDS", &o.TTL, 300}} {
		if s, ok := os.LookupEnv(opt.env); ok {
			v, err := strconv.Atoi(s)
			if err != nil || v < 1 || v > opt.ceiling {
				return o, opt.invalid()
			}
			*opt.value = v
		}
	}
	host, _, err := net.SplitHostPort(o.Address)
	if err != nil {
		return o, errors.New("invalid SSHGW_UPLOAD_ADDR")
	}
	cert, key, ca := os.Getenv("SSHGW_UPLOAD_TLS_CERT"), os.Getenv("SSHGW_UPLOAD_TLS_KEY"), os.Getenv("SSHGW_UPLOAD_CLIENT_CA")
	if cert != "" || key != "" || ca != "" {
		pair, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return o, errors.New("invalid upload TLS certificate/key pair")
		}
		o.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
		if ca != "" {
			o.TLS.ClientAuth = tls.RequireAndVerifyClientCert
			o.TLS.ClientCAs, err = roots(ca)
			if err != nil {
				return o, err
			}
		}
	} else if !net.ParseIP(host).IsLoopback() {
		return o, errors.New("upload TLS required outside literal loopback")
	}
	if h := os.Getenv("SSHGW_OPENCLOUD_HOST"); h != "" {
		u, err := url.Parse("https://" + h)
		if err != nil || u.Host != h || u.Hostname() == "" || strings.ContainsAny(h, "@%#/?\\") || strings.HasSuffix(h, ":") {
			return o, errors.New("invalid SSHGW_OPENCLOUD_HOST")
		}
		o.CloudHost = h
	}
	if ca := os.Getenv("SSHGW_OPENCLOUD_CA"); ca != "" {
		o.CloudRoots, err = roots(ca)
		if err != nil {
			return o, err
		}
	}
	return o, nil
}

func roots(file string) (*x509.CertPool, error) {
	data, err := os.ReadFile(file)
	pool := x509.NewCertPool()
	if err != nil || !pool.AppendCertsFromPEM(data) {
		return nil, errors.New("invalid upload CA file")
	}
	return pool, nil
}
