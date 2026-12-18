package config

import (
	shareduri "github.com/AviaryDevs/solovey-runtime/subscriptions/uri"
	subexternal "github.com/AviaryDevs/solovey-ui/internal/subscriptions/external"

	"github.com/gin-gonic/gin"
)

func (a *Handler) LinkConvert(c *gin.Context) {
	link := c.Request.FormValue("link")
	result, _, err := shareduri.Parse(link, 0)
	a.JSONObj(c, result, err)
}

func (a *Handler) SubConvert(c *gin.Context) {
	link := c.Request.FormValue("link")
	result, err := subexternal.FetchOutbounds(link)
	a.JSONObj(c, result, err)
}
