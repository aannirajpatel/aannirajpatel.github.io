package webhook

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"sync/atomic"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// The API server only calls webhooks over HTTPS, and only if it trusts their certificate.
// So at start we make a certificate and write its public half into the webhook configuration.
// The private key stays in memory. Larger projects let cert-manager do this job.

// NewCertificate makes a self-signed certificate for one DNS name.
// It returns the certificate for our server and the public PEM text for the API server.
func NewCertificate(dnsName string) (tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: dnsName},
		DNSNames:              []string{dnsName},
		NotBefore:             time.Now().Add(-time.Hour), // clocks can differ a little
		NotAfter:              time.Now().AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true, // it vouches for itself
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	public := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, public, nil
}

// CertificatePublisher keeps our certificate in the MutatingWebhookConfiguration.
// It is one more control loop: look, compare, fix.
type CertificatePublisher struct {
	Reader     client.Reader
	Writer     client.Writer
	ConfigName string
	Public     []byte

	published atomic.Bool
}

// Start runs until the program stops. The manager calls it.
func (p *CertificatePublisher) Start(ctx context.Context) error {
	log := logf.FromContext(ctx).WithName("certificate")
	for {
		changed, err := p.sync(ctx)
		if err != nil {
			log.Info("could not publish the certificate, trying again", "reason", err.Error())
		} else {
			p.published.Store(true)
		}
		if changed && err == nil {
			log.Info("published the certificate", "webhook", p.ConfigName)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
}

func (p *CertificatePublisher) sync(ctx context.Context) (changed bool, err error) {
	var config admissionv1.MutatingWebhookConfiguration
	if err := p.Reader.Get(ctx, client.ObjectKey{Name: p.ConfigName}, &config); err != nil {
		return false, err
	}
	for i := range config.Webhooks {
		if !bytes.Equal(config.Webhooks[i].ClientConfig.CABundle, p.Public) {
			config.Webhooks[i].ClientConfig.CABundle = p.Public
			changed = true
		}
	}
	if !changed {
		return false, nil
	}
	return true, p.Writer.Update(ctx, &config)
}

// Ready is a readiness check: no traffic before the API server can trust us.
func (p *CertificatePublisher) Ready(*http.Request) error {
	if !p.published.Load() {
		return errors.New("the webhook certificate is not published yet")
	}
	return nil
}
