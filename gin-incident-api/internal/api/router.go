package api

import (
	"log"
	"net/http"
	"time"

	"gin-incident-api/docs"
	"gin-incident-api/internal/auth"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Handler struct {
	db        *gorm.DB
	secret    string
	ttl       time.Duration
	dummyHash []byte
}

func NewRouter(db *gorm.DB, secret string, ttl time.Duration) (*gin.Engine, error) {
	if err := configureValidation(); err != nil {
		return nil, err
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("unused-login-timing-value"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	h := &Handler{db: db, secret: secret, ttl: ttl, dummyHash: dummy}
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		c.Next()
	})
	if err = router.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	router.HandleMethodNotAllowed = true
	router.NoRoute(func(c *gin.Context) { c.JSON(http.StatusNotFound, ErrorResponse{Error: "Route not found"}) })
	router.NoMethod(func(c *gin.Context) { c.JSON(http.StatusMethodNotAllowed, ErrorResponse{Error: "Method not allowed"}) })
	v1 := router.Group("/api/v1")
	v1.POST("/auth/register", h.Register)
	v1.POST("/auth/login", h.Login)
	v1.GET("/incidents", h.ListIncidents)
	v1.GET("/incidents/:id", h.GetIncident)
	private := v1.Group("", auth.AuthMiddleware(secret))
	private.POST("/incidents", h.CreateIncident)
	private.PATCH("/incidents/:id/status", h.UpdateStatus)
	private.DELETE("/incidents/:id", h.DeleteIncident)
	docs.SwaggerInfo.Host = ""
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.PersistAuthorization(false)))
	return router, nil
}

func internalError(c *gin.Context, err error) {
	log.Printf("Database operation failed for %s %s: %T", c.Request.Method, c.FullPath(), err)
	c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "Internal server error"})
}
