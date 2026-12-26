package logger

import (
	"raqimetry-image/internal/config"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

func NewLogger(cfg *config.Config) (*zap.SugaredLogger, error) {
	var l *zap.Logger
	var err error
	if cfg.IsProd {
		l, err = zap.NewProduction()
	} else {
		l, err = zap.NewDevelopment()
	}
	if err != nil {
		return nil, err
	}
	return l.Sugar(), nil
}

var Module = fx.Module("logger", fx.Provide(NewLogger))