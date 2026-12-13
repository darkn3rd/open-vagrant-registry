package config

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	consul "github.com/hashicorp/consul/api"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// The remote tests need a server: set OVR_TEST_CONSUL_ADDR (such as
// localhost:8500) or OVR_TEST_ETCD_ENDPOINTS (such as localhost:2379).

const remoteDoc = `
public_url: https://from-remote.example.com
database:
  url: postgres://ovr:from-remote@db:5432/ovr
log:
  level: warn
`

func testKey() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "ovr-test/" + hex.EncodeToString(b) + "/config.yaml"
}

func checkRemote(t *testing.T, file, source string) {
	t.Helper()
	clearEnv(t)
	t.Setenv("OVR_LOG_LEVEL", "error") // the environment still wins
	p := write(t, "ovr.yaml", "listen: \":9000\"\nlog:\n  level: debug\n"+file)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://from-remote.example.com" || c.DatabaseURL != "postgres://ovr:from-remote@db:5432/ovr" {
		t.Errorf("remote values missing: %q %q", c.PublicURL, c.DatabaseURL)
	}
	if c.Listen != ":9000" {
		t.Errorf("file value lost: %q", c.Listen)
	}
	if c.LogLevel.String() != "ERROR" {
		t.Errorf("log level %v, want the environment value", c.LogLevel)
	}
	if got := strings.Join(c.Sources, ", "); !strings.Contains(got, source) || !strings.HasSuffix(got, "environment") {
		t.Errorf("sources %q", got)
	}

	// A key that is not there is an error, not an empty layer.
	missing := strings.Replace(file, "config.yaml", "missing.yaml", 1)
	if _, err := Load(write(t, "ovr.yaml", missing)); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing key: %v", err)
	}
}

func TestConsulRemote(t *testing.T) {
	addr := os.Getenv("OVR_TEST_CONSUL_ADDR")
	if addr == "" {
		t.Skip("OVR_TEST_CONSUL_ADDR is not set")
	}
	cfg := consul.DefaultConfig()
	cfg.Address = addr
	client, err := consul.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	key := testKey()
	if _, err := client.KV().Put(&consul.KVPair{Key: key, Value: []byte(remoteDoc)}, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.KV().DeleteTree(strings.Split(key, "/")[0]+"/"+strings.Split(key, "/")[1], nil) })
	checkRemote(t, "remote:\n  provider: consul\n  address: "+addr+"\n  key: "+key+"\n", "consul key "+key)
}

func TestEtcdRemote(t *testing.T) {
	endpoints := os.Getenv("OVR_TEST_ETCD_ENDPOINTS")
	if endpoints == "" {
		t.Skip("OVR_TEST_ETCD_ENDPOINTS is not set")
	}
	client, err := clientv3.New(clientv3.Config{Endpoints: strings.Split(endpoints, ","), DialTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	key := testKey()
	if _, err := client.Put(ctx, key, remoteDoc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Delete(context.Background(), key) })
	checkRemote(t, "remote:\n  provider: etcd\n  endpoints: ["+endpoints+"]\n  key: "+key+"\n", "etcd key "+key)

	// The remote document cannot point at another one.
	clearEnv(t)
	if _, err := client.Put(ctx, key, "remote:\n  provider: consul\n  key: x\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(write(t, "ovr.yaml", "remote:\n  provider: etcd\n  endpoints: ["+endpoints+"]\n  key: "+key+"\n")); err == nil {
		t.Error("remote document named another remote")
	}
}
