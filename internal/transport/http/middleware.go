package http

import (
	"github.com/gin-gonic/gin"
)

func CommonMiddleware() []gin.HandlerFunc {
	return []gin.HandlerFunc{
		gin.Recovery(),
		gin.Logger(),
	}
}
