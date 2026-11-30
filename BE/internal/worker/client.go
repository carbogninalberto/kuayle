package worker

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kuayle/kuayle-backend/internal/machine"
	"golang.org/x/sys/unix"
	"nhooyr.io/websocket"
)

func atomicFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".worker-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}
func loadKey(dir string) (*ecdsa.PrivateKey, error) {
	path := filepath.Join(dir, "worker.key")
	raw, err := os.ReadFile(path)
	if err == nil {
		return x509.ParseECPrivateKey(raw)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err = x509.MarshalECPrivateKey(k)
	if err == nil {
		err = atomicFile(path, raw)
	}
	return k, err
}
func lock(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "worker.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("worker identity is already in use")
	}
	return func() { f.Close() }, nil
}

type Client struct {
	URL, Dir, QuotaMode string
	Roots               *x509.CertPool
	Docker              *machine.DockerRuntime
}

func (c *Client) Run(ctx context.Context, token io.Reader) error {
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("expected an HTTPS worker control URL")
	}
	base := strings.TrimRight(u.String(), "/") + "/worker/v1"
	unlock, err := lock(c.Dir)
	if err != nil {
		return err
	}
	defer unlock()
	key, err := loadKey(c.Dir)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(der)
	fingerprint := hex.EncodeToString(hash[:])
	certPath := filepath.Join(c.Dir, "worker.json")
	stored, err := os.ReadFile(certPath)
	newWorker := errors.Is(err, os.ErrNotExist)
	if err != nil && !newWorker {
		return err
	}
	marker, err := c.Docker.WorkerMarker(ctx, newWorker, fingerprint)
	if err != nil {
		return err
	}
	unlockRoot, err := c.Docker.LockWorkerRoot(ctx)
	if err != nil {
		return err
	}
	defer unlockRoot()
	var creds credential
	if !newWorker {
		if err := json.Unmarshal(stored, &creds); err != nil {
			return err
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: c.Roots}
	defer transport.CloseIdleConnections()
	httpClient := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	obtain := func(endpoint string, in any) error {
		payload, err := json.Marshal(in)
		if err != nil {
			return err
		}
		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, "POST", base+endpoint, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("worker credential request returned HTTP %d", resp.StatusCode)
		}
		var next credential
		if err = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&next); err != nil {
			return err
		}
		cert, err := x509.ParseCertificate(next.Certificate)
		if err != nil || !key.PublicKey.Equal(cert.PublicKey) || cert.Subject.CommonName != next.Target.String() || (!newWorker && next.Target != creds.Target) {
			return errIdentity
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err = atomicFile(certPath, raw); err != nil {
			return err
		}
		creds = next
		return nil
	}
	if newWorker {
		if token == nil {
			return errors.New("enrollment token required on stdin")
		}
		b, err := io.ReadAll(io.LimitReader(token, 256))
		if err != nil {
			return err
		}
		csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
		if err != nil {
			return err
		}
		if err = obtain("/enroll", enrollment{csr, strings.TrimSpace(string(b)), marker}); err != nil {
			return err
		}
		newWorker = false
	}
	for ctx.Err() == nil {
		cert, err := x509.ParseCertificate(creds.Certificate)
		if err != nil {
			return err
		}
		if !time.Now().Before(cert.NotAfter) {
			return errors.New("worker certificate expired")
		}
		// Each connection gets an immutable TLS configuration, including reconnects
		// following renewal. Never mutate a transport after its first request.
		authenticated := transport.Clone()
		authenticated.TLSClientConfig.Certificates = []tls.Certificate{{Certificate: [][]byte{creds.Certificate}, PrivateKey: key, Leaf: cert}}
		httpClient.Transport = authenticated
		if time.Until(cert.NotAfter) < 8*time.Hour {
			err = obtain("/renew", struct{}{})
			authenticated.CloseIdleConnections()
			if err == nil {
				continue
			}
		} else {
			sessionCtx, stop := context.WithDeadline(ctx, cert.NotAfter.Add(-8*time.Hour))
			conn, _, dialErr := websocket.Dial(sessionCtx, "wss"+strings.TrimPrefix(base, "https")+"/session", &websocket.DialOptions{HTTPClient: httpClient, Subprotocols: []string{protocol}})
			if dialErr == nil {
				checkRoot := func(ctx context.Context) error {
					current, err := c.Docker.WorkerMarker(ctx, false, fingerprint)
					if err != nil || current != marker {
						return errIdentity
					}
					return nil
				}
				e := Executor{Configure: func(policy machine.WorkerPolicy) machine.WorkerRuntime { return c.Docker.WithWorkerPolicy(policy) }, CheckRoot: checkRoot, Runtime: c.Docker, Key: key, Target: creds.Target, Marker: marker, Journal: Journal{Dir: c.Dir}, Health: func(ctx context.Context) (Health, error) {
					timeout, cancel := context.WithTimeout(ctx, 8*time.Second)
					defer cancel()
					if err := checkRoot(timeout); err != nil {
						return Health{}, errIdentity
					}
					h := Health{Architecture: runtime.GOARCH, QuotaMode: c.QuotaMode, DiskMinFreeGB: 5, DiskMinFreePercent: 5, Capabilities: []string{"machine-exec", "run-container"}, DockerReady: c.Docker.Ping(timeout) == nil}
					h.Resources, _ = c.Docker.HostResources(timeout)
					h.Disk, _ = c.Docker.HostDiskUsage(timeout)
					return h, nil
				}}
				err = e.serve(sessionCtx, conn)
			}
			stop()
			authenticated.CloseIdleConnections()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	return ctx.Err()
}
