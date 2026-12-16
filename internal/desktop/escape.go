package desktop

import (
	"context"
	"errors"
	"time"
)

// StopAll is the person's emergency stop (Esc twice, see internal/escwatch):
// every running turn is cancelled with its queue, the helpers' desktop work
// for each chat included, as "turns/cancel" does for one chat.
func (b *Backend) StopAll(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	list, err := b.client.List(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, inst := range list {
		if inst.Turn != "running" && inst.Turn != "cancelling" {
			continue
		}
		if b.helpers != nil {
			b.helpers.cancelChat(inst.Name)
		}
		errs = append(errs, b.client.Cancel(ctx, inst.Name, true))
	}
	return errors.Join(errs...)
}
