//go:build !minimal

package telegram

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/AviaryDevs/solovey-backend/http/ratelimit"
	dbsqlite "github.com/AviaryDevs/solovey-backend/storage/sqlite"
	"github.com/AviaryDevs/solovey-component-paid-subscriptions/customerbot"
	logger "github.com/AviaryDevs/solovey-ui/logger"
	"github.com/AviaryDevs/solovey-ui/service"
)

// Bot is the long-poll receiver for the client-facing Telegram bot. One Bot
// instance is the sole getUpdates consumer for its token.
type Bot struct {
	setting      paidSettings
	stats        service.StatsService
	runtime      *service.Runtime
	payments     *paymentCoordinator
	client       *http.Client
	token        string
	cmdLimiter   *ratelimit.FixedWindow[int64]
	startLimiter *ratelimit.FixedWindow[int64]
}

func newBot() *Bot {
	return &Bot{
		payments:     newPaymentCoordinator(),
		cmdLimiter:   ratelimit.NewFixedWindow[int64](time.Minute, 20, 8192, 0),
		startLimiter: ratelimit.NewFixedWindow[int64](time.Minute, 0, 8192, 0),
	}
}

func newBotWithRuntime(runtime *service.Runtime) *Bot {
	bot := newBot()
	bot.runtime = runtime
	bot.stats.Runtime = runtime
	bot.payments = newPaymentCoordinator(runtime)
	return bot
}

func nowUnix() int64 { return time.Now().Unix() }

// ---- lifecycle (package singleton) ----

var (
	botMu     sync.Mutex
	botCancel context.CancelFunc
	botDone   chan struct{}
)

// StartBot launches the receiver goroutine if not already running. Idempotent.
func StartBot(runtime *service.Runtime) {
	botMu.Lock()
	defer botMu.Unlock()
	if botCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	botCancel = cancel
	botDone = done
	b := newBotWithRuntime(runtime)
	go b.run(ctx, done)
}

// StopBot signals the receiver to stop and waits up to ctx for it to finish.
func StopBot(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	botMu.Lock()
	cancel := botCancel
	done := botDone
	botMu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		botMu.Lock()
		if botDone == done {
			botCancel = nil
			botDone = nil
		}
		botMu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// newSenderBot builds a Bot ready to SEND (not poll) — used by the payment poll
// job to notify users out-of-band. Returns an error if the bot token is unset.
func newSenderBot(runtime ...*service.Runtime) (*Bot, error) {
	var hostRuntime *service.Runtime
	if len(runtime) > 0 {
		hostRuntime = runtime[0]
	}
	b := newBotWithRuntime(hostRuntime)
	token, err := b.setting.GetPaidSubBotToken()
	if err != nil || token == "" {
		return nil, fmt.Errorf("paidsub: bot token not configured")
	}
	poll, _ := b.setting.GetPaidSubBotPollSeconds()
	client, err := newPaidSubHTTPClient(b.runtime, time.Duration(poll+10)*time.Second)
	if err != nil {
		return nil, err
	}
	b.client = client
	b.token = token
	return b, nil
}

func (b *Bot) closeIdleConnections() {
	if b != nil && b.client != nil {
		b.client.CloseIdleConnections()
	}
}

func (b *Bot) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	defer b.closeIdleConnections()
	customerbot.RunPolling(ctx, b.pollIteration)
}

// The admission remains held over exactly one finite iteration, including
// offset writes. The owner backoff is outside the SQLite generation lease.
func (b *Bot) pollIteration(ctx context.Context, backoff time.Duration) (time.Duration, time.Duration) {
	ctx, release, err := dbsqlite.AcquireOperation(ctx)
	if err != nil {
		return 5 * time.Second, backoff
	}
	defer release()
	return (customerbot.PollBindings{
		Settings: &b.setting,
		Open:     b.openPollTransport,
		BindHandler: func() customerbot.UpdateHandler {
			return b.customerHandler(dbsqlite.DB()).HandleUpdate
		},
		Warning: logger.Warning,
	}).Iterate(ctx, backoff)
}

func (b *Bot) openPollTransport(token string, seconds int) (customerbot.FetchUpdates, error) {
	client, err := newPaidSubHTTPClient(b.runtime, time.Duration(seconds+10)*time.Second)
	if err != nil {
		return nil, err
	}
	if b.client != nil && b.client != client {
		b.client.CloseIdleConnections()
	}
	b.client, b.token = client, token
	return b.getUpdates, nil
}
