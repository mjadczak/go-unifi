package unifi

import (
	"context"
	"net/http/httptrace"
	"sync/atomic"
)

// UnknownOutcomeError reports a write that reached the controller but got no
// usable answer: the connection broke, the request timed out, the controller
// answered 5xx, or the body could not be read. The change may or may not have
// been made, so the client does not send it again.
type UnknownOutcomeError struct {
	Err error
}

func (err *UnknownOutcomeError) Error() string {
	return "the controller may or may not have made this change, check it before trying again: " +
		err.Err.Error()
}

func (err *UnknownOutcomeError) Unwrap() error {
	return err.Err
}

// pendingWrite tracks whether a write may have reached the controller.
type pendingWrite struct {
	sent atomic.Bool
}

type pendingWriteKey struct{}

// withPendingWrite marks the request made with ctx as a write. It counts as sent
// once a connection is established, before any byte is written, so a failure to
// connect is the only transport error that is retried.
func withPendingWrite(ctx context.Context) (context.Context, *pendingWrite) {
	w := &pendingWrite{}
	ctx = context.WithValue(ctx, pendingWriteKey{}, w)
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { w.sent.Store(true) },
	}), w
}

func writeFromContext(ctx context.Context) *pendingWrite {
	w, _ := ctx.Value(pendingWriteKey{}).(*pendingWrite)
	return w
}
