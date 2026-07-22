package whatsapp

import (
	"context"

	"github.com/google/uuid"
)

// NotificationSender adapts Service to notifications.WhatsAppSender (defined
// there, not here, to avoid this package depending on notifications):
// resolve the org's verified linked number, then send. If WhatsApp isn't
// configured, or the org hasn't linked/verified a number, this is a no-op,
// not an error — WhatsApp delivery for scheduled notifications is a bonus
// channel on top of the in-app inbox, never a requirement for it to work.
type NotificationSender struct{ svc *Service }

func NewNotificationSender(svc *Service) *NotificationSender { return &NotificationSender{svc: svc} }

func (n *NotificationSender) SendToOrg(ctx context.Context, orgID uuid.UUID, text string) error {
	if n.svc == nil || n.svc.waClient == nil {
		return nil
	}
	phone, verified, err := n.svc.LinkStatus(ctx, orgID)
	if err != nil || !verified || phone == "" {
		return nil
	}
	return n.svc.waClient.SendText(ctx, phone, text)
}
