package config

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	consul "github.com/hashicorp/consul/api"
	"go.etcd.io/etcd/client/pkg/v3/transport"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// remote is a settings document kept under one key in Consul KV or etcd.
type remote struct {
	provider string // consul or etcd
	key      string
	format   string // yaml, json or toml
	timeout  time.Duration

	address string // consul; default CONSUL_HTTP_ADDR or 127.0.0.1:8500
	token   string // consul; default CONSUL_HTTP_TOKEN

	endpoints          []string // etcd
	username, password string   // etcd

	caFile, certFile, keyFile string
}

func (r *remote) String() string { return r.provider + " key " + r.key }

// remoteFrom reads the remote section; nil when it names no provider.
func remoteFrom(s settings) (*remote, error) {
	l := func(k string) string { return label("remote." + k) }
	r := &remote{
		provider: strings.ToLower(s.str("provider")),
		key:      strings.TrimPrefix(s.str("key"), "/"),
		format:   strings.ToLower(s.str("format")),
		address:  s.str("address"),
		token:    s.str("token"),
		username: s.str("username"),
		password: s.str("password"),
		caFile:   s.str("tls.ca_file"),
		certFile: s.str("tls.cert_file"),
		keyFile:  s.str("tls.key_file"),
	}
	switch r.provider {
	case "", "none":
		return nil, nil
	case "consul", "etcd":
	default:
		return nil, fmt.Errorf("%s: %q is not consul, etcd or none", l("provider"), r.provider)
	}
	if r.key == "" {
		return nil, fmt.Errorf("%s: required with remote.provider %s", l("key"), r.provider)
	}
	if r.format == "" {
		r.format = strings.TrimPrefix(filepath.Ext(r.key), ".")
		if _, err := parserFor("x." + r.format); err != nil {
			r.format = "yaml"
		}
	}
	if _, err := parserFor("x." + r.format); err != nil {
		return nil, fmt.Errorf("%s: %q is not yaml, json or toml", l("format"), r.format)
	}
	r.timeout = 10 * time.Second
	if t := s.str("timeout"); t != "" {
		d, err := time.ParseDuration(t)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("%s: %q is not a duration such as 10s", l("timeout"), t)
		}
		r.timeout = d
	}
	if (r.certFile == "") != (r.keyFile == "") {
		return nil, fmt.Errorf("%s and %s: set both or neither", l("tls.cert_file"), l("tls.key_file"))
	}
	if r.provider == "etcd" {
		r.endpoints = s.list("endpoints")
		if len(r.endpoints) == 0 {
			r.endpoints = []string{"127.0.0.1:2379"}
		}
		if r.token != "" || r.address != "" {
			return nil, fmt.Errorf("remote: etcd takes endpoints, username and password, not address or token")
		}
	} else if len(s.list("endpoints")) > 0 || r.username != "" || r.password != "" {
		return nil, fmt.Errorf("remote: consul takes address and token, not endpoints, username or password")
	}
	return r, nil
}

func (r *remote) fetch(ctx context.Context) ([]byte, error) {
	if r.provider == "consul" {
		return r.fetchConsul(ctx)
	}
	return r.fetchEtcd(ctx)
}

func (r *remote) fetchConsul(ctx context.Context) ([]byte, error) {
	// DefaultConfig reads CONSUL_HTTP_ADDR, CONSUL_HTTP_TOKEN, CONSUL_CACERT
	// and the like; settings here win.
	cfg := consul.DefaultConfig()
	if r.address != "" {
		addr := r.address
		if rest, ok := strings.CutPrefix(addr, "https://"); ok {
			cfg.Scheme, addr = "https", rest
		} else if rest, ok := strings.CutPrefix(addr, "http://"); ok {
			cfg.Scheme, addr = "http", rest
		}
		cfg.Address = strings.TrimRight(addr, "/")
	}
	if r.token != "" {
		cfg.Token = r.token
	}
	if r.caFile != "" || r.certFile != "" {
		cfg.Scheme = "https"
		cfg.TLSConfig = consul.TLSConfig{CAFile: r.caFile, CertFile: r.certFile, KeyFile: r.keyFile}
	}
	client, err := consul.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	pair, _, err := client.KV().Get(r.key, (&consul.QueryOptions{}).WithContext(ctx))
	if err != nil {
		return nil, err
	}
	if pair == nil {
		return nil, errors.New("not found")
	}
	return pair.Value, nil
}

func (r *remote) fetchEtcd(ctx context.Context) ([]byte, error) {
	cfg := clientv3.Config{
		Endpoints:   r.endpoints,
		DialTimeout: r.timeout,
		Username:    r.username,
		Password:    r.password,
		Context:     ctx,
	}
	useTLS := r.caFile != "" || r.certFile != ""
	for i, e := range cfg.Endpoints {
		if rest, ok := strings.CutPrefix(e, "https://"); ok {
			cfg.Endpoints[i], useTLS = rest, true
		} else {
			cfg.Endpoints[i] = strings.TrimPrefix(e, "http://")
		}
	}
	if useTLS {
		info := transport.TLSInfo{TrustedCAFile: r.caFile, CertFile: r.certFile, KeyFile: r.keyFile}
		tlsCfg, err := info.ClientConfig()
		if err != nil {
			return nil, err
		}
		cfg.TLS = tlsCfg
	}
	client, err := clientv3.New(cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	resp, err := client.Get(ctx, r.key)
	if err != nil {
		return nil, err
	}
	if len(resp.Kvs) == 0 {
		return nil, errors.New("not found")
	}
	return resp.Kvs[0].Value, nil
}
