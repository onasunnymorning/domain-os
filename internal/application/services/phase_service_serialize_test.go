package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type planWriteKey struct{}

// recordingTx is a Transactor that marks the context it hands out and
// records how the transaction ended.
type recordingTx struct {
	began    int
	finished []error
}

func (r *recordingTx) Begin(ctx context.Context) (context.Context, func(error) error) {
	r.began++
	return context.WithValue(ctx, planWriteKey{}, true), func(err error) error {
		r.finished = append(r.finished, err)
		return err
	}
}

// recordingLocker records the TLDs locked and whether each lock was taken
// inside the transaction.
type recordingLocker struct {
	locked []string
	inTx   []bool
	err    error
}

func (l *recordingLocker) LockTLD(ctx context.Context, name string) error {
	l.locked = append(l.locked, name)
	l.inTx = append(l.inTx, ctx.Value(planWriteKey{}) != nil)
	return l.err
}

// TestPlanWrite: a plan-affecting write takes the TLD's lock inside a
// transaction before its work reads anything, and the work runs in that
// transaction; its error rolls the transaction back.
func TestPlanWrite(t *testing.T) {
	t.Run("locks, then works, in one transaction", func(t *testing.T) {
		tx, locker := &recordingTx{}, &recordingLocker{}
		svc := (&PhaseService{}).SerializePlanWrites(tx, locker)
		got, err := planWrite(context.Background(), svc, "example", func(ctx context.Context) (string, error) {
			require.Equal(t, []string{"example"}, locker.locked, "the lock is held before the work starts")
			require.NotNil(t, ctx.Value(planWriteKey{}), "the work runs in the transaction")
			return "done", nil
		})
		require.NoError(t, err)
		assert.Equal(t, "done", got)
		assert.Equal(t, []bool{true}, locker.inTx)
		assert.Equal(t, []error{nil}, tx.finished)
	})
	t.Run("the work's error ends the transaction with it", func(t *testing.T) {
		tx := &recordingTx{}
		svc := (&PhaseService{}).SerializePlanWrites(tx, &recordingLocker{})
		refused := errors.New("refused")
		_, err := planWrite(context.Background(), svc, "example", func(context.Context) (string, error) { return "partial", refused })
		assert.ErrorIs(t, err, refused)
		assert.Equal(t, []error{refused}, tx.finished)
	})
	t.Run("a lock that fails stops the work", func(t *testing.T) {
		tx, locker := &recordingTx{}, &recordingLocker{err: errors.New("no lock")}
		svc := (&PhaseService{}).SerializePlanWrites(tx, locker)
		ran := false
		_, err := planWrite(context.Background(), svc, "example", func(context.Context) (string, error) { ran = true; return "", nil })
		assert.Error(t, err)
		assert.False(t, ran)
		assert.Len(t, tx.finished, 1)
	})
	t.Run("without a transactor the work just runs", func(t *testing.T) {
		got, err := planWrite(context.Background(), &PhaseService{}, "example", func(context.Context) (string, error) { return "plain", nil })
		require.NoError(t, err)
		assert.Equal(t, "plain", got)
	})
}
