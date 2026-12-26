package main

import (
	"context"
	"net"
	"net/http"
	"time"

	"raqimetry-image/internal/config"
	"raqimetry-image/internal/database"
	"raqimetry-image/internal/engine"
	grpchandler "raqimetry-image/internal/handler/grpc"
	"raqimetry-image/internal/logger"
	"raqimetry-image/internal/repository"
	"raqimetry-image/internal/service"
	"raqimetry-image/internal/storage"
	imagev1 "raqimetry-image/proto/image/v1"

	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func runServers(
	lc fx.Lifecycle,
	cfg *config.Config,
	log *zap.SugaredLogger,
	handler *engine.RequestHandler,
	grpcSvc *grpchandler.ImageGRPCHandler,
) {
	httpSrv := &http.Server{
		Addr:    ":" + cfg.AppPort,
		Handler: handler.Gin,
	}

	grpcSrv := grpc.NewServer()
	imagev1.RegisterImageServiceServer(grpcSrv, grpcSvc)
	if !cfg.IsProd {
		reflection.Register(grpcSrv)
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			// Jalankan HTTP Server (health check & pprof)
			go func() {
				log.Infow("HTTP server api/image berjalan", "port", cfg.AppPort)
				if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					log.Fatalw("HTTP server gagal", "error", err)
				}
			}()

			// Jalankan gRPC Server
			lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
			if err != nil {
				return err
			}
			go func() {
				log.Infow("gRPC server api/image berjalan", "port", cfg.GRPCPort)
				if err := grpcSrv.Serve(lis); err != nil {
					log.Fatalw("gRPC server gagal", "error", err)
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			log.Info("mematikan HTTP dan gRPC server api/image...")
			shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()

			grpcSrv.GracefulStop()
			return httpSrv.Shutdown(shutdownCtx)
		},
	})
}

func main() {
	app := fx.New(
		config.Module,
		logger.Module,
		engine.Module,
		database.Module,
		storage.Module,
		repository.Module,
		service.Module,
		grpchandler.Module,
		fx.Invoke(runServers),
	)
	app.Run()
}