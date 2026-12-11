//go:build !minimal

package service

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/AviaryDevs/solovey-backend/http/ratelimit"
	feature "github.com/AviaryDevs/solovey-component-fallback-html/service"
	"github.com/AviaryDevs/solovey-ui/componenthost/publicsurface"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Runtime composes the portable runtime with the existing Backend HTTP,
// registry, trusted client identity and request-limit owners.
type Runtime struct {
	*feature.Runtime
	surface *backendPublicSurface
	limiter *ratelimit.FixedWindow[string]
}

var DefaultRuntime = NewRuntime()

func NewRuntime() *Runtime {
	return newRuntime(nil)
}

func newRuntime(wrapStandalone func(http.Handler) http.Handler) *Runtime {
	r := &Runtime{limiter: ratelimit.NewFixedWindow[string](time.Minute, 240, 8192, 0)}
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.Runtime.ServeHTTP(w, req)
	})
	if wrapStandalone != nil {
		handler = wrapStandalone(handler)
	}
	serving := feature.NewStandaloneHTTP(handler)
	r.surface = &backendPublicSurface{}
	r.Runtime = feature.NewRuntime(serving, r.surface, backendRequestLimiter{runtime: r})
	return r
}
func (r *Runtime) Start(db *gorm.DB) error { return r.Runtime.Start(backendStoreFor(db, r)) }
func (r *Runtime) StartContext(ctx context.Context, db *gorm.DB) error {
	return r.Runtime.StartContext(ctx, backendStoreFor(db, r))
}
func (r *Runtime) Rebuild(db *gorm.DB) error { return r.Runtime.Rebuild(backendStoreFor(db, r)) }
func (r *Runtime) RebuildContext(ctx context.Context, db *gorm.DB) error {
	return r.Runtime.RebuildContext(ctx, backendStoreFor(db, r))
}
func (r *Runtime) ServePublic(c *gin.Context, ctx publicsurface.Context) bool {
	return serveBackendPublic(c, ctx, r.Runtime.ServePublic)
}
func serveBackendPublic(c *gin.Context, ctx publicsurface.Context, handle feature.PublicHandler) bool {
	handled := handle(c.Writer, c.Request, ctx, c.ClientIP())
	if handled {
		c.Writer.WriteHeaderNow()
		if c.Writer.Status() == http.StatusTooManyRequests || c.Writer.Status() == http.StatusNotModified {
			c.Abort()
		}
	}
	return handled
}

type backendPublicSurface struct{ registered atomic.Bool }
type backendPublicHandler struct{ handle feature.PublicHandler }

func (h backendPublicHandler) ServePublic(c *gin.Context, ctx publicsurface.Context) bool {
	return serveBackendPublic(c, ctx, h.handle)
}
func (s *backendPublicSurface) RegisterPublic(handle feature.PublicHandler) (func(), error) {
	unregister, err := publicsurface.Register("fallback-html", backendPublicHandler{handle})
	if err != nil {
		return nil, err
	}
	s.registered.Store(true)
	return func() { unregister(); s.registered.Store(false) }, nil
}
func (*backendPublicSurface) ObservationsEnabled() bool {
	return publicsurface.ObservationSubscribers() > 0
}
func (*backendPublicSurface) Observe(o publicsurface.Observation) { publicsurface.EmitObservation(o) }

type backendRequestLimiter struct{ runtime *Runtime }

func (b backendRequestLimiter) Allow(key string) feature.RequestLimitDecision {
	if b.runtime.limiter == nil {
		return feature.RequestLimitDecision{Allowed: true}
	}
	d := b.runtime.limiter.Allow(key)
	return feature.RequestLimitDecision{Allowed: d.Allowed, RetryAfter: d.RetryAfter}
}
func (b backendRequestLimiter) ResetAll() {
	if b.runtime.limiter != nil {
		b.runtime.limiter.ResetAll()
	}
}

var runtimeTargetKey = feature.RuntimeTargetKey
var recordEvent = feature.RecordEvent
