package main

import (
	"net/http"
	"time"

	"BE-intern/cmd/docs"
	"BE-intern/internal/repositories"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
)

type application struct {
	config config
	//store         store.Storage
	//cacheStorage  cache.Storage
	logger *zap.SugaredLogger
	submissionRepo *repositories.SubmissionRepository
	scoreRepo *repositories.ScoreRepository
}

type config struct {
	addr     string
	apiURL   string
	db       dbConfig
	redisCfg redisConfig
}

type redisConfig struct {
	addr    string
	pw      string
	db      int
	enabled bool
}

type dbConfig struct {
	addr         string
	maxOpenConns int
	maxIdleConns int
	maxIdleTime  string
}

func (app *application) mount() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	v1 := r.Group("/v1")
	{
		v1.GET("/health", app.healthCheckHandler)
		v1.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
		// Submissions
		v1.POST("/submissions", app.createSubmissionHandler)
		v1.PATCH("/submissions/:submission_id", app.updateSubmissionHandler)
		v1.POST("/submissions/:submission_id/submit", app.submitSubmissionHandler)
		// Scoring jobs
		v1.POST("/score-jobs", app.postScoreJobHandler)
		v1.GET("/score-jobs/:id", app.getScoreJobHandler)
	}
	return r
}
func (app *application) run(router *gin.Engine) error {
	docs.SwaggerInfo.Version = version
	docs.SwaggerInfo.Host = app.config.apiURL
	docs.SwaggerInfo.BasePath = "/v1"

	srv := &http.Server{
		Addr:         app.config.addr,
		Handler:      router, // gin.Engine implements http.Handler
		WriteTimeout: 30 * time.Second,
		ReadTimeout:  10 * time.Second,
		IdleTimeout:  time.Minute,
	}

	app.logger.Infow("server has started")

	return srv.ListenAndServe()
}
