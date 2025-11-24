package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type ErrorResponse struct {
	Error string `json:"error"`
}

func (app *application) internalServerError(c *gin.Context, err error) {
	app.logger.Errorw(
		"internal error",
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"error", err.Error(),
	)

	c.JSON(http.StatusInternalServerError, gin.H{
		"error": "the server encountered a problem",
	})
}

func (app *application) forbiddenResponse(c *gin.Context) {
	app.logger.Warnw(
		"forbidden",
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
	)

	c.JSON(http.StatusForbidden, gin.H{
		"error": "forbidden",
	})
}

func (app *application) badRequestResponse(c *gin.Context, err error) {
	app.logger.Warnw(
		"bad request",
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"error", err.Error(),
	)

	c.JSON(http.StatusBadRequest, gin.H{
		"error": err.Error(),
	})
}

func (app *application) conflictResponse(c *gin.Context, err error) {
	app.logger.Errorw(
		"conflict",
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"error", err.Error(),
	)

	c.JSON(http.StatusConflict, gin.H{
		"error": err.Error(),
	})
}

func (app *application) notFoundResponse(c *gin.Context, err error) {
	app.logger.Warnw(
		"not found",
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"error", err.Error(),
	)

	c.JSON(http.StatusNotFound, gin.H{
		"error": "not found",
	})
}
