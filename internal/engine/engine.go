package engine

import (
	"net/http"
	"net/http/pprof"

	"raqimetry-image/internal/config"
	"raqimetry-image/model/constant"

	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type RequestHandler struct {
	Gin *gin.Engine
}

func NewRequestHandler(cfg *config.Config, log *zap.SugaredLogger) *RequestHandler {
	envSnap := cfg.Snapshot()
	if envSnap.IsProd {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	_ = engine.SetTrustedProxies(nil)

	// Urutan middleware default
	engine.Use(RecoveryMiddleware(log))
	engine.Use(SecurityHeaderMiddleware(envSnap))
	engine.Use(CORSMiddleware(envSnap))
	engine.Use(OptionsShortCircuitMiddleware())

	// Pprof hanya untuk non-prod
	RegisterPprof(envSnap, engine)

	// NoRoute 404 JSON
	engine.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{
			"message": "Page not found",
			"code":    http.StatusNotFound,
		})
	})

	// Base route / health check
	welcomeHandler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"service": constant.APP_NAME,
			"status":  "healthy",
			"code":    http.StatusOK,
		})
	}
	engine.GET("/"+constant.APP_NAME, welcomeHandler)
	engine.GET("/"+constant.APP_NAME+"/", welcomeHandler)

	return &RequestHandler{Gin: engine}
}

func (r *RequestHandler) Use(middleware ...gin.HandlerFunc) gin.IRoutes {
	return r.Gin.Use(middleware...)
}

func (r *RequestHandler) Group(relativePath string, handlers ...gin.HandlerFunc) *gin.RouterGroup {
	return r.Gin.Group(relativePath, handlers...)
}

func RecoveryMiddleware(log *zap.SugaredLogger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Errorw(constant.PANIC_TITLE,
					"endpoint", c.Request.URL.Path,
					"panic", rec,
				)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"data":    nil,
					"message": constant.ERR_MESSAGE_RESULT,
					"code":    http.StatusInternalServerError,
				})
			}
		}()
		c.Next()
	}
}

func SecurityHeaderMiddleware(envSnap config.EnvSnapshot) gin.HandlerFunc {
	return func(c *gin.Context) {
		if envSnap.IsProd {
			c.Header("Content-Type", "application/json; charset=utf-8")
			c.Header("X-Content-Type-Options", "nosniff")
			c.Header("X-Frame-Options", "SAMEORIGIN")
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			c.Header("Cache-Control", "no-store")
			c.Header("Pragma", "no-cache")
		}
		c.Next()
	}
}

func CORSMiddleware(envSnap config.EnvSnapshot) gin.HandlerFunc {
	return func(c *gin.Context) {
		if envSnap.IsProd {
			c.Header("Access-Control-Allow-Origin", envSnap.AccessControlAllowOrigin)
		} else {
			c.Header("Access-Control-Allow-Origin", "*")
		}
		c.Header("Access-Control-Allow-Methods", "POST,HEAD,PATCH,OPTIONS,GET,PUT")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization")
		c.Next()
	}
}

func OptionsShortCircuitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusOK)
			return
		}
		c.Next()
	}
}

func RegisterPprof(envSnap config.EnvSnapshot, engine *gin.Engine) {
	if !envSnap.IsProd {
		pprofGroup := engine.Group("/debug/pprof")
		{
			pprofGroup.GET("/", gin.WrapF(pprof.Index))
			pprofGroup.GET("/cmdline", gin.WrapF(pprof.Cmdline))
			pprofGroup.GET("/profile", gin.WrapF(pprof.Profile))
			pprofGroup.POST("/symbol", gin.WrapF(pprof.Symbol))
			pprofGroup.GET("/symbol", gin.WrapF(pprof.Symbol))
			pprofGroup.GET("/trace", gin.WrapF(pprof.Trace))
		}
	}
}

var Module = fx.Module("engine", fx.Provide(NewRequestHandler))