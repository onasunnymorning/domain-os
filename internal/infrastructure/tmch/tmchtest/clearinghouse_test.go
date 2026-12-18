package tmchtest

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
)

// The test Clearinghouse's marks are marks to the real reader and the
// domain's steps: otherwise the tests that use it would prove nothing.
func TestClearinghouseSignsMarksThatVerify(t *testing.T) {
	now := time.Now().UTC()
	c := New(t, now)
	mark, err := tmch.ParseEncodedSignedMark(c.Sign(t, "0000001-65535", "example", "ex-ample"))
	require.NoError(t, err)
	certs, _ := c.GetCertificates(context.Background())
	crl, _ := c.GetCRL(context.Background())
	trust := entities.SMDTrust{Certificates: certs, Revoked: crl, SMDRL: &entities.SMDRevocationList{GeneratedAt: now}}
	require.NoError(t, mark.Verify(trust, "ex-ample", now))
	require.ErrorIs(t, mark.Verify(trust, "other", now), entities.ErrSMDLabelMismatch)
}
