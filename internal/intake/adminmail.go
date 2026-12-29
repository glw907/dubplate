package intake

import (
	"context"
	"log/slog"
)

// mailAdmins sends one mail to each live admin, one at a time. A failure
// is logged to log under kind, and the rest are still sent.
func (in *Intake) mailAdmins(ctx context.Context, log *slog.Logger, kind, subject, body string) {
	admins, err := in.cfg.Admins(ctx)
	if err != nil {
		log.Error("intake: "+kind+" mail not sent", "reason", err.Error())
		return
	}
	if len(admins) == 0 {
		log.Warn("intake: " + kind + " mail not sent: no live admin")
		return
	}
	for _, to := range admins {
		if err := in.cfg.Send(ctx, to, subject, body); err != nil {
			log.Error("intake: "+kind+" mail failed", "to", to, "reason", err.Error())
		}
	}
}
