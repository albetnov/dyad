package core

import "context"

// ChangeHook is notified after a feature service commits a ledger mutation.
type ChangeHook func(context.Context, ProjectID)

// Notify invokes a non-nil hook.
func (h ChangeHook) Notify(ctx context.Context, id ProjectID) {
	if h != nil {
		h(ctx, id)
	}
}
