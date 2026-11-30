package worker

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/hpke"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/repository"
)

const protocol = "kuayle.worker.v1"
const certLifetime = 24 * time.Hour

var errIdentity = errors.New("invalid worker identity")

type Authority struct {
	cert *x509.Certificate
	key  ed25519.PrivateKey
}

func NewAuthority(secret []byte) (*Authority, error) {
	if len(secret) < 32 {
		return nil, errIdentity
	}
	seed, err := hkdf.Key(sha256.New, secret, nil, "kuayle worker client CA v1", 32)
	if err != nil {
		return nil, err
	}
	key := ed25519.NewKeyFromSeed(seed)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Kuayle worker CA"}, NotBefore: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2125, 1, 1, 0, 0, 0, 0, time.UTC), BasicConstraintsValid: true, IsCA: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	return &Authority{cert, key}, err
}
func (a *Authority) TLSConfig() *tls.Config {
	roots := x509.NewCertPool()
	roots.AddCert(a.cert)
	return &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: roots}
}
func (a *Authority) issue(target uuid.UUID, key *ecdsa.PublicKey, until time.Time) ([]byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: target.String()}, NotBefore: time.Now().Add(-time.Minute), NotAfter: until, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	return x509.CreateCertificate(rand.Reader, tmpl, a.cert, key, a.key)
}

type identity struct {
	target      uuid.UUID
	fingerprint []byte
	public      *ecdsa.PublicKey
	expires     time.Time
}

func peer(r *http.Request) (identity, error) {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
		return identity{}, errIdentity
	}
	cert := r.TLS.VerifiedChains[0][0]
	target, err := uuid.Parse(cert.Subject.CommonName)
	key, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if err != nil || !ok || key.Curve != elliptic.P256() || !time.Now().Before(cert.NotAfter) {
		return identity{}, errIdentity
	}
	digest := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return identity{target, digest[:], key, cert.NotAfter}, nil
}

type enrollment struct {
	CSR    []byte
	Token  string
	Marker uuid.UUID
}
type credential struct {
	Target      uuid.UUID
	Certificate []byte
}

func (s *Server) enroll(w http.ResponseWriter, r *http.Request) {
	var in enrollment
	if r.TLS == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in) != nil || len(in.Token) != 43 || in.Marker == uuid.Nil {
		http.Error(w, "invalid enrollment", 400)
		return
	}
	csr, err := x509.ParseCertificateRequest(in.CSR)
	if err != nil || csr.CheckSignature() != nil {
		http.Error(w, "invalid csr", 400)
		return
	}
	key, ok := csr.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		http.Error(w, "invalid key", 400)
		return
	}
	until := time.Now().Add(certLifetime)
	token := sha256.Sum256([]byte(in.Token))
	fingerprint := sha256.Sum256(csr.RawSubjectPublicKeyInfo)
	target, err := s.store.Enroll(r.Context(), token[:], fingerprint[:], in.Marker, until)
	if err != nil {
		http.Error(w, "enrollment denied", 403)
		return
	}
	s.issue(w, target, key, until)
}
func (s *Server) renew(w http.ResponseWriter, r *http.Request) {
	id, err := peer(r)
	until := time.Now().Add(certLifetime)
	if err != nil || s.store.Renew(r.Context(), id.target, id.fingerprint, until) != nil {
		http.Error(w, "renewal denied", 403)
		return
	}
	s.issue(w, id.target, id.public, until)
}
func (s *Server) issue(w http.ResponseWriter, target uuid.UUID, key *ecdsa.PublicKey, until time.Time) {
	cert, err := s.authority.issue(target, key, until)
	if err != nil {
		http.Error(w, "issuance failed", 500)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(credential{target, cert})
}
func seal(key *ecdsa.PublicKey, header commandHeader, data []byte) ([]byte, error) {
	pub, err := key.ECDH()
	if err != nil {
		return nil, err
	}
	k, err := hpke.NewDHKEMPublicKey(pub)
	if err != nil {
		return nil, err
	}
	info, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	return hpke.Seal(k, hpke.HKDFSHA256(), hpke.AES256GCM(), info, data)
}
func openCommand(key *ecdsa.PrivateKey, header commandHeader, data []byte) ([]byte, error) {
	priv, err := key.ECDH()
	if err != nil {
		return nil, err
	}
	k, err := hpke.NewDHKEMPrivateKey(priv)
	if err != nil {
		return nil, err
	}
	info, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	return hpke.Open(k, hpke.HKDFSHA256(), hpke.AES256GCM(), info, data)
}

type grantCheck func(context.Context, repository.WorkerGrant, func(time.Time) error) error
