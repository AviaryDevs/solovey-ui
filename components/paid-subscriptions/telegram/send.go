//go:build !minimal

package telegram

import (
	"context"

	"github.com/AviaryDevs/solovey-component-paid-subscriptions/customerbot"
	paidprovider "github.com/AviaryDevs/solovey-component-paid-subscriptions/provider"
)

// transport binds the Panel bot lifecycle to the typed transport owned by the
// Paid Subscriptions component. The Panel still owns the token and HTTP client
// lifecycle, while request projection stays with the component owner.
func (b *Bot) transport() customerbot.TelegramTransport {
	return customerbot.NewTelegramTransport(b.token, b.client)
}

func (b *Bot) getUpdates(ctx context.Context, offset int64, timeout int) ([]customerbot.Update, error) {
	return b.transport().GetUpdates(ctx, offset, timeout)
}

func (b *Bot) sendMessage(ctx context.Context, chatID int64, text string, markup *customerbot.Keyboard) error {
	return b.transport().SendMessage(ctx, chatID, text, markup)
}

func (b *Bot) answerCallback(ctx context.Context, callbackID string, text string) error {
	return b.transport().AnswerCallback(ctx, callbackID, text)
}

func (b *Bot) sendInvoice(ctx context.Context, chatID int64, inv *paidprovider.Invoice) error {
	return b.transport().SendInvoice(ctx, chatID, inv)
}

func (b *Bot) refundStarPayment(ctx context.Context, userID int64, chargeID string) error {
	return b.transport().RefundStarPayment(ctx, userID, chargeID)
}

func (b *Bot) answerPreCheckout(ctx context.Context, queryID string, ok bool, errMsg string) error {
	return b.transport().AnswerPreCheckout(ctx, queryID, ok, errMsg)
}

func (b *Bot) sendPhoto(ctx context.Context, chatID int64, png []byte, caption string) error {
	return b.transport().SendPhoto(ctx, chatID, png, caption)
}
