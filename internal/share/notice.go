package share

import (
	"context"
	"fmt"
	"time"
)

// noticeWait bounds the pause notice's admin read and each send.
const noticeWait = 10 * time.Second

// A pause is a share's reaching its pause line, as the notice names it.
type pause struct {
	// member is the owner's display name, and address their mail
	// address.
	member, address string
	// title is the shared song's or album's title.
	title     string
	listeners int
}

// notify mails the pause notice to the member who made the share and to
// each live admin. It runs after the pause commits and outside the
// write, so no writer waits on the mail server, and each read and send
// has a deadline of its own, so one slow send leaves the others theirs.
// A failure is logged and changes nothing: the share stays paused.
func (rt *route) notify(ctx context.Context, p pause) {
	ctx = context.WithoutCancel(ctx)
	subject, body := memberNotice(p)
	rt.send(ctx, p.address, subject, body)
	read, cancel := context.WithTimeout(ctx, noticeWait)
	admins, err := rt.cfg.Admins(read)
	cancel()
	if err != nil {
		rt.cfg.Logger.Error("share: pause notice not sent to the admins", "reason", err.Error())
		return
	}
	subject, body = adminNotice(p)
	for _, to := range admins {
		rt.send(ctx, to, subject, body)
	}
}

func (rt *route) send(ctx context.Context, to, subject, body string) {
	ctx, cancel := context.WithTimeout(ctx, noticeWait)
	defer cancel()
	if err := rt.cfg.Send(ctx, to, subject, body); err != nil {
		rt.cfg.Logger.Error("share: pause notice failed", "reason", err.Error())
		return
	}
	rt.cfg.Logger.Info("share: pause notice sent")
}

// memberNotice is the notice to the member whose share paused, under the
// spec's words.
func memberNotice(p pause) (subject, body string) {
	return "Your shared link is paused", fmt.Sprintf("%d people opened your link to %s, so dubplate paused it. "+
		"To let more people listen, edit the share in your music app once. A second pause is final.\n", p.listeners, p.title)
}

// adminNotice is the notice to each admin, under the spec's words.
func adminNotice(p pause) (subject, body string) {
	return fmt.Sprintf("%s’s shared link is paused", p.member),
		fmt.Sprintf("%s’s link to %s reached %d listeners, and dubplate paused it.\n", p.member, p.title, p.listeners)
}
