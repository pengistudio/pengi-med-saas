package main

import (
	"context"
	"net/http"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"pengi-med-saas/core/brokers/rabbitmq"
	"pengi-med-saas/core/config"
	"pengi-med-saas/core/database"
	"pengi-med-saas/core/envelope"
	"pengi-med-saas/core/logger"
	"pengi-med-saas/core/mailer"
	"pengi-med-saas/core/metrics"
	core_middleware "pengi-med-saas/core/middleware"
	"pengi-med-saas/core/secretbox"
	"pengi-med-saas/core/server"
	"pengi-med-saas/core/whatsapp"
	sri_document "pengi-med-saas/features/billing/sri-document"
	clinical_handlers "pengi-med-saas/features/clinical/handlers"
	clinical_workers "pengi-med-saas/features/clinical/workers"
	"pengi-med-saas/features/health"
	kanban_workers "pengi-med-saas/features/kanban/workers"
	notifications_workers "pengi-med-saas/features/notifications/workers"
	portal_services "pengi-med-saas/features/portal/services"
	portal_workers "pengi-med-saas/features/portal/workers"
	settings_models "pengi-med-saas/features/settings/models"
	whatsapp_services "pengi-med-saas/features/whatsapp/services"
	whatsapp_workers "pengi-med-saas/features/whatsapp/workers"
	"pengi-med-saas/i18n/catalog"
	i18n_messages "pengi-med-saas/i18n/messages"
	i18n_middleware "pengi-med-saas/i18n/middleware"
	"pengi-med-saas/migrations"
	"pengi-med-saas/routes"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var DB_CONNECTION *gorm.DB

func main() {
	// Stop before doing anything else if the environment is incomplete:
	// required variables are listed in core/config.
	cfg, err := config.Load()
	if err != nil {
		panic("Invalid environment configuration: " + err.Error())
	}

	mode := "development"
	if cfg.IsRelease() {
		mode = "production"
	}

	logger.Init(mode)
	logger.Info("Starting application...", zap.String("env", mode))

	// Electronic signatures stay disabled (E-SIGN-006) until the key is set.
	if _, err := secretbox.FromEnv(); err != nil {
		logger.Log.Warn("electronic signatures unavailable", zap.Error(err))
	}

	DB_CONNECTION, err := database.Connect()
	if err != nil {
		panic("Failed to connect to the database: " + err.Error())
	}

	err = migrations.RunAllMigrations(DB_CONNECTION)

	if err != nil {
		panic("Failed to run migrations: " + err.Error())
	}

	// Message catalog: the texts embedded in the binary (docs/adr/0003).
	messages, err := catalog.Load(i18n_messages.FS)
	if err != nil {
		panic("Failed to load the message catalog: " + err.Error())
	}
	messages.WithLogger(logger.Log)
	logger.Log.Info("message catalog loaded", zap.Strings("languages", messages.Languages()))

	// Done when the process is told to stop (a deploy, Ctrl+C): from here on it
	// finishes its work in progress before exiting (see the end of main). Until
	// here a signal still ends it at once. Repeated signals change nothing.
	stopping, stopNotify := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stopNotify()

	// Initialize RabbitMQ (reconnects on its own). HTTP handlers publish on a shared
	// channel (rabbitmq.PublishChannel); each background consumer gets its own
	// dedicated channel — amqp.Channel is not safe for concurrent use, and declaring
	// the next queue on the same channel while a previous StartConsumer goroutine is
	// still finishing its Consume() handshake races and closes the channel with a 503
	// "unexpected command received".
	sriDocuments := sri_document.NewDefault(DB_CONNECTION, logger.Log)
	sriConsumers := sriDocuments.Consumers(cfg.SRIConcurrency, sri_document.Kinds...)
	// WhatsApp appointment reminders: one consumer for whatsapp.send.
	whatsappSender := whatsapp_services.NewSender(DB_CONNECTION, logger.Log, whatsapp.NewFromEnv())
	consumers := append(sriConsumers, whatsappSender.StartConsumer)
	go rabbitmq.Run(consumers...)

	var sweeper sync.WaitGroup
	sweeper.Go(func() { sriDocuments.RunSweeper(stopping, 5*time.Minute, sri_document.Kinds...) })
	logger.Log.Info("SRI document sweeper started")

	// Initialize archive scheduler
	archiveScheduler := kanban_workers.NewArchiveScheduler(DB_CONNECTION, logger.Log)
	go archiveScheduler.Start()
	logger.Log.Info("archive scheduler started")

	// Initialize stale draft scheduler
	staleDraftScheduler := clinical_workers.NewStaleDraftScheduler(DB_CONNECTION, logger.Log)
	go staleDraftScheduler.Start()
	logger.Log.Info("stale draft scheduler started")

	// Initialize no-show scheduler (marks no-shows for clinics that turned it on;
	// removes their Google Calendar events like manual marking does)
	noShowScheduler := clinical_workers.NewNoShowScheduler(DB_CONNECTION, logger.Log, clinical_handlers.NewAppointmentHandler(DB_CONNECTION, logger.Log))
	go noShowScheduler.Start()
	logger.Log.Info("no-show scheduler started")

	// Initialize announcement scheduler (scheduled backoffice announcements)
	announcementScheduler := notifications_workers.NewAnnouncementScheduler(DB_CONNECTION, logger.Log)
	go announcementScheduler.Start()
	logger.Log.Info("announcement scheduler started")

	// Initialize WhatsApp reminder scheduler (queues due appointment reminders)
	reminderScheduler := whatsapp_workers.NewReminderScheduler(DB_CONNECTION, logger.Log, whatsapp_services.RabbitPublisher{})
	go reminderScheduler.Start()
	logger.Log.Info("whatsapp reminder scheduler started")

	// Initialize patient portal request expiry scheduler (expires undecided
	// appointment requests and tells the patient)
	portalNotices := portal_services.NewDelivery(DB_CONNECTION, logger.Log, mailer.NewMailer(), whatsapp.NewFromEnv())
	requestExpiryScheduler := portal_workers.NewRequestExpiryScheduler(DB_CONNECTION, logger.Log, portalNotices)
	go requestExpiryScheduler.Start()
	logger.Log.Info("portal request expiry scheduler started")

	// gin.Default() minus the query string in the access log (it carries the
	// waiting-room TV token).
	r := gin.New()
	// Outside gin.Recovery so a panic is logged and counted as its 500.
	r.Use(core_middleware.RequestLogger(logger.Log, time.Duration(cfg.SlowRequestMS)*time.Millisecond))
	sqlDB, err := DB_CONNECTION.DB()
	if err != nil {
		panic("Failed to get the database pool: " + err.Error())
	}
	metricsEndpoint := metrics.Install(r, sqlDB, cfg.MetricsToken)
	r.Use(core_middleware.AccessLogger(nil), gin.Recovery())

	// c.ClientIP() (per-IP rate limits) trusts X-Forwarded-For only from these
	// peers: Caddy in production, see core_middleware.DefaultTrustedProxies.
	trustedProxies := core_middleware.TrustedProxiesFromEnv()
	if err := core_middleware.ConfigureClientIP(r, trustedProxies); err != nil {
		panic("Invalid TRUSTED_PROXIES: " + err.Error())
	}
	logger.Log.Info("trusted proxies configured",
		zap.Strings("trusted_proxies", trustedProxies),
		zap.Strings("remote_ip_headers", r.RemoteIPHeaders))

	corsConfig := cors.Config{
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Requested-With", "X-tenant-Slug", "If-None-Match"},
		ExposeHeaders:    []string{"Content-Length", "Content-Disposition", "ETag"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}

	if mode == "production" {
		var corsSetting settings_models.SystemSetting
		allowedOrigins := []string{}
		if err := DB_CONNECTION.Where("key = ?", "allowed_origins").First(&corsSetting).Error; err == nil {
			for _, o := range strings.Split(corsSetting.Value, ",") {
				if trimmed := strings.TrimSpace(o); trimmed != "" {
					allowedOrigins = append(allowedOrigins, trimmed)
				}
			}
		}
		// The patient portal is a separate origin; it is allowed from the
		// environment as well as from the allowed_origins setting.
		if portalURL := config.Get().PortalURL; portalURL != "" && !slices.Contains(allowedOrigins, portalURL) {
			allowedOrigins = append(allowedOrigins, portalURL)
		}
		if len(allowedOrigins) == 0 {
			logger.Log.Warn("no allowed_origins configured — CORS will deny all cross-origin requests")
		}
		corsConfig.AllowOrigins = allowedOrigins
	} else {
		corsConfig.AllowOriginFunc = func(origin string) bool { return true }
	}

	r.Use(cors.New(corsConfig))

	r.Use(i18n_middleware.I18nMiddleware(messages))
	r.Use(core_middleware.LimitRequestBody())

	r.GET("/health", envelope.Handle(health.Health))
	// GET /metrics (Prometheus), only with METRICS_TOKEN set.
	metricsEndpoint.Route(r)

	routes.RegisterRoutes(r.Group("/api/v1"), DB_CONNECTION, messages)

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: r.Handler()}
	if err := server.Run(stopping, srv, server.ShutdownLimit, logger.Log, rabbitmq.Drain, sweeper.Wait); err != nil {
		logger.Log.Fatal("HTTP server failed", zap.Error(err))
	}
	// Last: the requests being finished may still publish.
	rabbitmq.Close()
}
