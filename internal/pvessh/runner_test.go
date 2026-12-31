// Copyright dwhoban 2026
// SPDX-License-Identifier: MPL-2.0

package pvessh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const testPassword = "pw"

// fakeNode is an in-process SSH server that records exec requests and
// answers them with a canned (stdout, exit status).
type fakeNode struct {
	addr    string
	hostKey ssh.PublicKey

	mu       sync.Mutex
	commands []string
	stdins   []string
	reply    func(cmd string) (string, uint32)
}

func startFakeNode(t *testing.T, user string) *fakeNode {
	const password = testPassword
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if c.User() == user && string(pw) == password {
				return nil, nil
			}
			return nil, os.ErrPermission
		},
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	n := &fakeNode{addr: ln.Addr().String(), hostKey: signer.PublicKey(), reply: func(string) (string, uint32) { return "", 0 }}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go n.serve(conn, cfg)
		}
	}()
	return n
}

func (n *fakeNode) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	sc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer sc.Close() //nolint:errcheck
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "no")
			continue
		}
		ch, creqs, err := nc.Accept()
		if err != nil {
			return
		}
		go func() {
			for r := range creqs {
				if r.Type != "exec" {
					_ = r.Reply(false, nil)
					continue
				}
				var p struct{ Cmd string }
				_ = ssh.Unmarshal(r.Payload, &p)
				_ = r.Reply(true, nil)
				buf := make([]byte, 256)
				m, _ := ch.Read(buf) // stdin (EOF immediately when none was sent)
				n.mu.Lock()
				n.commands = append(n.commands, p.Cmd)
				n.stdins = append(n.stdins, string(buf[:m]))
				out, status := n.reply(p.Cmd)
				n.mu.Unlock()
				if status == 0 {
					_, _ = ch.Write([]byte(out))
				} else {
					_, _ = ch.Stderr().Write([]byte(out))
				}
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
				_ = ch.Close()
			}
		}()
	}
}

func (n *fakeNode) config(user string) Config {
	host, port, _ := net.SplitHostPort(n.addr)
	p := 0
	for _, c := range port {
		p = p*10 + int(c-'0')
	}
	return Config{
		Username: user, Password: testPassword, InsecureIgnoreHostKey: true,
		Nodes: []Node{{Name: "pve01", Address: host, Port: p}},
	}
}

func TestRunQuotesArgvAndPrefixesSudoForNonRoot(t *testing.T) {
	node := startFakeNode(t, "terraform")
	node.reply = func(string) (string, uint32) { return "ok\n", 0 }
	r, err := New(node.config("terraform"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	out, err := r.Run(context.Background(), "pve01", []string{"/usr/bin/pveceph", "install", "--version", "it's; rm -rf /"}, "y\n")
	if err != nil {
		t.Fatal(err)
	}
	if out.Stdout != "ok\n" {
		t.Fatalf("stdout = %q", out.Stdout)
	}
	want := `LC_ALL=C sudo -n '/usr/bin/pveceph' 'install' '--version' 'it'\''s; rm -rf /'`
	if got := node.commands[0]; got != want {
		t.Fatalf("remote command\n got: %s\nwant: %s", got, want)
	}
	if node.stdins[0] != "y\n" {
		t.Fatalf("stdin = %q", node.stdins[0])
	}
}

func TestRunRootSkipsSudoAndReportsFailureWithStderr(t *testing.T) {
	node := startFakeNode(t, "root")
	node.reply = func(string) (string, uint32) { return "E: unable to locate package\n", 100 }
	r, err := New(node.config("root"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	_, err = r.Run(context.Background(), "pve01", []string{"/usr/bin/pveceph", "install"}, "")
	if err == nil || !strings.Contains(err.Error(), "unable to locate package") {
		t.Fatalf("want stderr in error, got %v", err)
	}
	if want := `'/usr/bin/pveceph' 'install'`; node.commands[0] != want {
		t.Fatalf("root command\n got: %s\nwant: %s", node.commands[0], want)
	}
}

func TestRunReportsSudoRefusalWithUserAndCommand(t *testing.T) {
	// runAs runs one command as user on a node that answers reply with status.
	runAs := func(user, reply string, status uint32) error {
		node := startFakeNode(t, user)
		node.reply = func(string) (string, uint32) { return reply, status }
		r, err := New(node.config(user))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
		_, err = r.Run(context.Background(), "pve01", []string{"/usr/bin/pveceph", "install"}, "")
		return err
	}
	// What plugins/sudoers/logging.c prints for `sudo -n`; only the first
	// carries a "sudo:" prefix, and all exit 1.
	const warning = "sudo: unable to resolve host pve01: Name or service not known\n"
	refusals := []string{
		"sudo: a password is required",
		"Sorry, user terraform is not allowed to execute '/usr/bin/pveceph install --repository no-subscription' as root on pve01.\nThis incident has been reported to the administrator.",
		"terraform is not in the sudoers file.",
		"terraform is not allowed to run sudo on pve01.",
		"Sorry, user terraform may not run sudo on pve01.",
	}
	for _, refusal := range refusals {
		err := runAs("terraform", warning+refusal+"\n", 1)
		var refused *SudoRefusedError
		if !errors.As(err, &refused) {
			t.Fatalf("%q: want *SudoRefusedError, got %v", refusal, err)
		}
		if refused.Node != "pve01" || refused.User != "terraform" || !reflect.DeepEqual(refused.Argv, []string{"/usr/bin/pveceph", "install"}) {
			t.Fatalf("%+v", refused)
		}
		if want := "no passwordless sudoers rule lets user terraform run '/usr/bin/pveceph' 'install'"; !strings.Contains(err.Error(), want) {
			t.Fatalf("error lacks %q: %v", want, err)
		}
	}

	// A command that fails with its own status after mentioning sudo is not
	// a refusal: sudo always exits 1.
	var refused *SudoRefusedError
	if err := runAs("terraform", "E: unable to locate package\nsudo: a password is required\n", 100); errors.As(err, &refused) {
		t.Fatalf("exit 100 is not a sudo refusal: %v", err)
	}

	// An ordinary command failure at sudo's own exit status is not a refusal
	// either: stderr carries the command's error, not a sudo denial.
	if err := runAs("terraform", "E: unable to locate package\n", 1); exitStatus(err) != 1 || errors.As(err, &refused) || !strings.Contains(err.Error(), "E: unable to locate package") {
		t.Fatalf("ordinary exit 1 must keep stderr without a sudo refusal: %v", err)
	}

	// Root never runs through sudo, so the same stderr is the command's own.
	if err := runAs("root", "sudo: a password is required\n", 1); errors.As(err, &refused) {
		t.Fatalf("root must not report a sudo refusal: %v", err)
	}
}

func TestRootTicketIsMintedOnceAndCached(t *testing.T) {
	node := startFakeNode(t, "root")
	node.reply = func(string) (string, uint32) { return "PVE:root@pam:ABC::sig\n12345678:csrf\n", 0 }
	cfg := node.config("root")
	cfg.RootTicket = true
	r, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for range 3 {
		ticket, csrf, err := r.RootTicket(context.Background(), "pve01")
		if err != nil {
			t.Fatal(err)
		}
		if ticket != "PVE:root@pam:ABC::sig" || csrf != "12345678:csrf" {
			t.Fatalf("ticket=%q csrf=%q", ticket, csrf)
		}
	}
	if len(node.commands) != 1 {
		t.Fatalf("ticket minted %d times, want 1", len(node.commands))
	}
}

func TestForgetRootTicketForcesRemint(t *testing.T) {
	node := startFakeNode(t, "root")
	node.reply = func(string) (string, uint32) { return "PVE:root@pam:ABC::sig\n12345678:csrf\n", 0 }
	cfg := node.config("root")
	cfg.RootTicket = true
	r, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, _, err := r.RootTicket(context.Background(), "pve01"); err != nil {
		t.Fatal(err)
	}
	r.ForgetRootTicket("pve01")
	if _, _, err := r.RootTicket(context.Background(), "pve01"); err != nil {
		t.Fatal(err)
	}
	if len(node.commands) != 2 {
		t.Fatalf("ticket minted %d times, want 2", len(node.commands))
	}
}

func TestNewValidatesConfiguration(t *testing.T) {
	for name, cfg := range map[string]Config{
		"no user":                 {Password: "x"},
		"no auth":                 {Username: "root"},
		"root ticket w/ non-root": {Username: "terraform", Password: "x", RootTicket: true},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestHostKeyVerification(t *testing.T) {
	node := startFakeNode(t, "root")
	host, port, _ := net.SplitHostPort(node.addr)
	dir := t.TempDir()

	// A known_hosts entry for a different key must be rejected.
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	otherSigner, _ := ssh.NewSignerFromKey(otherPriv)
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(bad, []byte(knownhosts.Line([]string{net.JoinHostPort(host, port)}, otherSigner.PublicKey())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := node.config("root")
	cfg.InsecureIgnoreHostKey = false
	cfg.KnownHostsFile = bad
	r, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(context.Background(), "pve01", []string{"true"}, ""); err == nil {
		t.Fatal("mismatching host key must fail")
	}

	// The right key connects.
	good := filepath.Join(dir, "good")
	if err := os.WriteFile(good, []byte(knownhosts.Line([]string{net.JoinHostPort(host, port)}, node.hostKey)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.KnownHostsFile = good
	r2, _ := New(cfg)
	defer r2.Close()
	if _, err := r2.Run(context.Background(), "pve01", []string{"true"}, ""); err != nil {
		t.Fatalf("matching host key: %v", err)
	}
}
