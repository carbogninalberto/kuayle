package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

// Run the actual binary entry point with an empty environment apart from the
// fixture's server trust bundle. The daemon fixture implements its control-plane
// probes, including the persistent volume used as the data-root marker.
func TestWorkerStartsWithOnlyEnrollment(t *testing.T) {
	if os.Getenv("KUAYLE_WORKER_TEST_PROCESS") == "1" {
		os.Args = append([]string{os.Args[0]}, os.Args[4:]...)
		main()
		return
	}
	dir := t.TempDir()
	sock := filepath.Join(dir, "docker.sock")
	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)
	labels := map[string]string{}
	daemon := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("API-Version", "1.54")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Write([]byte("OK"))
		case strings.HasSuffix(r.URL.Path, "/volumes/create"):
			var v struct{ Labels map[string]string }
			json.NewDecoder(r.Body).Decode(&v)
			labels = v.Labels
			w.WriteHeader(201)
			fallthroughVolume(w, dir, labels)
		case strings.Contains(r.URL.Path, "/volumes/"):
			if len(labels) == 0 {
				w.WriteHeader(404)
				w.Write([]byte(`{"message":"no volume"}`))
				return
			}
			fallthroughVolume(w, dir, labels)
		default:
			w.Write([]byte(`{"NCPU":4,"MemTotal":4294967296}`))
		}
	})}
	go daemon.Serve(ln)
	defer daemon.Close()
	const version = "kuayle.worker.v1"
	target := uuid.New()
	connected := make(chan bool, 1)
	var serverCert *x509.Certificate
	var serverKey any
	handler := http.NewServeMux()
	handler.HandleFunc("/worker/v1/enroll", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			CSR    []byte
			Token  string
			Marker uuid.UUID
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Token != "bootstrap" || in.Marker == uuid.Nil {
			http.Error(w, "bad enrollment", 400)
			return
		}
		csr, err := x509.ParseCertificateRequest(in.CSR)
		if err != nil || csr.CheckSignature() != nil {
			http.Error(w, "bad CSR", 400)
			return
		}
		cert, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: target.String()}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(24 * time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}, serverCert, csr.PublicKey, serverKey)
		if err != nil {
			http.Error(w, "signing failed", 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"target": target, "certificate": cert})
	})
	handler.HandleFunc("/worker/v1/session", func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.PeerCertificates) != 1 || r.TLS.PeerCertificates[0].Subject.CommonName != target.String() {
			http.Error(w, "cert required", 403)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{version}})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		var hello struct{ Health struct{ DockerReady bool } }
		if wsjson.Read(r.Context(), conn, &hello) != nil {
			return
		}
		if wsjson.Write(r.Context(), conn, map[string]any{"Type": "welcome", "Policy": map[string]any{}, "Target": target, "Epoch": 1}) != nil {
			return
		}
		var pull struct{ Type string }
		if wsjson.Read(r.Context(), conn, &pull) == nil {
			connected <- hello.Health.DockerReady && pull.Type == "pull"
		}
	})
	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = &tls.Config{ClientAuth: tls.RequestClientCert}
	srv.StartTLS()
	defer srv.Close()
	serverCert = srv.Certificate()
	serverKey = srv.TLS.Certificates[0].PrivateKey
	bundle := filepath.Join(dir, "tls.pem")
	require.NoError(t, os.WriteFile(bundle, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: serverCert.Raw}), 0600))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWorkerStartsWithOnlyEnrollment$", "--", "worker", "-url", srv.URL, "-state", filepath.Join(dir, "state"), "-quota", "monitored", "-socket", sock, "-data-root", dir)
	cmd.Env = []string{"SSL_CERT_FILE=" + bundle, "KUAYLE_WORKER_TEST_PROCESS=1"}
	cmd.Stdin = strings.NewReader("bootstrap\n")
	var logs strings.Builder
	cmd.Stderr = &logs
	require.NoError(t, cmd.Start())
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	select {
	case ready := <-connected:
		cancel()
		<-finished
		require.True(t, ready)
	case err := <-finished:
		t.Fatalf("worker exited: %v: %s", err, logs.String())
	case <-ctx.Done():
		<-finished
		t.Fatalf("worker did not connect: %s", logs.String())
	}
}
func fallthroughVolume(w http.ResponseWriter, path string, labels map[string]string) {
	json.NewEncoder(w).Encode(map[string]any{"Name": "kuayle-worker-identity-v1", "Driver": "local", "Mountpoint": path, "Labels": labels})
}
