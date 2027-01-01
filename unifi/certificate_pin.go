package unifi

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// CertificateMismatchError reports a controller that presented a certificate
// other than the pinned one.
type CertificateMismatchError struct {
	Want string
	Got  string
}

func (err *CertificateMismatchError) Error() string {
	return fmt.Sprintf(
		"the controller's certificate does not match the pinned one: got SHA-256 %s, want %s",
		err.Got, err.Want,
	)
}

// pinnedTLSConfig accepts exactly the leaf certificate with the given SHA-256.
func pinnedTLSConfig(fingerprint string) (*tls.Config, error) {
	want := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(fingerprint), ":", ""))
	if raw, err := hex.DecodeString(want); err != nil || len(raw) != sha256.Size {
		return nil, errors.New("the pinned certificate must be a SHA-256 fingerprint of 64 hex digits")
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// VerifyConnection below replaces the default verification. It also runs
		// on resumed sessions, unlike VerifyPeerCertificate.
		InsecureSkipVerify: true, //nolint:gosec
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("the controller presented no certificate")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if got := hex.EncodeToString(sum[:]); got != want {
				return &CertificateMismatchError{Want: want, Got: got}
			}
			return nil
		},
	}, nil
}
