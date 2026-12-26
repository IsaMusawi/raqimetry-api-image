package database

import (
	"context"
	"fmt"
	"time"

	"raqimetry-image/internal/config"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func NewPostgresPool(lc fx.Lifecycle, cfg *config.Config, log *zap.SugaredLogger) (*pgxpool.Pool, error) {
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		cfg.DBUser, cfg.DBPassword, cfg.DBHost, cfg.DBPort, cfg.DBName, cfg.DBSSLMode)

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	poolCfg.MaxConns = 15
	poolCfg.MinConns = 2
	poolCfg.MaxConnLifetime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		return nil, err
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := pool.Ping(ctx); err != nil {
				log.Errorw("gagal ping postgresql", "error", err)
				return err
			}
			log.Info("terkoneksi ke raqimetry-postgres (media)")
			return nil
		},
		OnStop: func(ctx context.Context) error {
			log.Info("menutup koneksi postgresql")
			pool.Close()
			return nil
		},
	})

	return pool, nil
}

var Module = fx.Module("database", fx.Provide(NewPostgresPool))