package main

import (
	"BE-intern/internal/db"
	"BE-intern/internal/repositories"
	cache "BE-intern/internal/store"
	"context"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

const version = "1.1.0"

//	@title			Async Scoring Engine API
//	@version		1.0
//	@description	Assessment Engine
//	@termsOfService	http://swagger.io/terms/

//	@contact.name	API Support
//	@contact.url	http://www.swagger.io/support
//	@contact.email	support@swagger.io

//	@license.name	Apache 2.0
//	@license.url	http://www.apache.org/licenses/LICENSE-2.0.html

// @BasePath					/v1
//
// @securityDefinitions.apikey	ApiKeyAuth
// @in							header
// @name						Authorization
// @description				Provide a valid API key or Bearer token in the Authorization header.
func main() {
	// Initialize Viper
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AddConfigPath("./config")
	viper.AddConfigPath("./cmd/config")

	err := viper.ReadInConfig()
	// Read config file
	if err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			zap.L().Info("No config file found, using defaults")
		} else {
			zap.L().Fatal("Error reading config file", zap.Error(err))
		}
	}

	// Load config from Viper
	cfg := config{
		addr:   viper.GetString("app.addr"),
		apiURL: viper.GetString("app.external_url"),
		db: dbConfig{
			addr:         viper.GetString("database.addr"),
			maxOpenConns: viper.GetInt("database.max_open_conns"),
			maxIdleConns: viper.GetInt("database.max_idle_conns"),
			maxIdleTime:  viper.GetString("database.max_idle_time"),
		},
		redisCfg: redisConfig{
			addr:    viper.GetString("redis.addr"),
			pw:      viper.GetString("redis.password"),
			db:      viper.GetInt("redis.db"),
			enabled: viper.GetBool("redis.enabled"),
		},
	}

	// Logger
	logger := zap.Must(zap.NewProduction()).Sugar()
	defer logger.Sync()

	logger.Info("configuration loaded",
		zap.String("addr", cfg.addr),
		zap.String("db", cfg.db.addr),
		zap.Bool("redis_enabled", cfg.redisCfg.enabled),
	)

	// Main Database
	db, err := db.New(
		cfg.db.addr,
		cfg.db.maxOpenConns,
		cfg.db.maxIdleConns,
		cfg.db.maxIdleTime,
	)
	if err != nil {
		logger.Fatal(err)
	}

	defer db.Close()
	logger.Info("database connection pool established")

	// Cache
	var rdb *redis.Client
	if cfg.redisCfg.enabled {
		rdb = cache.NewRedisClient(cfg.redisCfg.addr, cfg.redisCfg.pw, cfg.redisCfg.db)
		logger.Info("redis cache connection established")

		defer rdb.Close()
	}

	//store := store.NewStorage(db)
	//cacheStorage := cache.NewRedisStorage(rdb)
	// Initialize repositories
	repo := repositories.NewSubmissionRepository(db)
	scoreRepo := repositories.NewScoreRepository(db, rdb)

	// Start score worker only if redis is enabled
	if rdb != nil {
		worker := repositories.NewScoreWorker(logger, repo, scoreRepo, 1)
		// run worker(s) in background
		go worker.Start(context.Background())
	}

	app := &application{
		config: cfg,
		//store:        store,
		//cacheStorage: cacheStorage,
		logger:         logger,
		submissionRepo: repo,
		scoreRepo:      scoreRepo,
	}

	logger.Info("start app", zap.String("status", "OK"))
	mux := app.mount()
	logger.Fatal(app.run(mux))
}
