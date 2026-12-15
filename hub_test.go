package indre

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nkeys"
)

func TestHubServiceValidation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "invalid")
	if err := os.WriteFile(file, []byte("invalid key material"), 0o600); err != nil {
		t.Fatal(err)
	}
	hub := HubConfig{URL: "invalid", CredentialsFile: file}
	for _, o := range []GatewayOptions{
		{},
		{Zone: "example.test", CertFile: file},
		{Zone: "example.test", KeyFile: file},
		{Routes: map[string]string{"app.test": "testhost"}, KeyFile: file, CertFile: file},
	} {
		if err := o.Validate(); err == nil {
			t.Errorf("accepted incomplete routes %+v", o)
		}
	}
	o := GatewayOptions{Zone: "example.test", CertFile: file, KeyFile: file}
	if err := hub.RunGateway(t.Context(), o); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Errorf("gateway should check the certificate before connecting, got %v", err)
	}
	if err := hub.RunEnrollmentService(t.Context(), file, ""); err == nil || !strings.Contains(err.Error(), "signer") {
		t.Errorf("enrollment should check its signer before connecting, got %v", err)
	}
}

func TestHubServiceStartup(t *testing.T) {
	ns, err := server.NewServer(&server.Options{Host: "127.0.0.1", Port: -1, NoLog: true, NoSigs: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ns.Shutdown)
	go ns.Start()
	if !ns.ReadyForConnections(5 * time.Second) {
		t.Fatal("NATS server not ready")
	}
	dir := t.TempDir()
	account, err := nkeys.CreateAccount()
	if err != nil {
		t.Fatal(err)
	}
	defer account.Wipe()
	signerFile := filepath.Join(dir, "account.seed")
	seed, _ := account.Seed()
	if err := os.WriteFile(signerFile, append(seed, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	user, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	defer user.Wipe()
	pub, _ := user.PublicKey()
	token, err := jwt.NewUserClaims(pub).Encode(account)
	if err != nil {
		t.Fatal(err)
	}
	userSeed, _ := user.Seed()
	creds, err := jwt.FormatUserConfig(token, userSeed)
	if err != nil {
		t.Fatal(err)
	}
	hub := HubConfig{URL: ns.ClientURL(), CredentialsFile: filepath.Join(dir, "test.creds")}
	if err := os.WriteFile(hub.CredentialsFile, creds, 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	listening := false
	err = hub.RunGateway(ctx, GatewayOptions{
		Listen: "127.0.0.1:0", Routes: map[string]string{"app.test": "testhost"},
		OnListen: func() {
			listening = true
			cancel()
		},
	})
	if err != nil || !listening {
		t.Fatalf("gateway startup and shutdown: listening=%t, err=%v", listening, err)
	}
	// Cancellation before the subscription opens must still release it.
	if err := hub.RunEnrollmentService(ctx, signerFile, ""); err != nil {
		t.Fatalf("enrollment startup and shutdown: %v", err)
	}
}
