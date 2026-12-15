package handlers

import (
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// NewRouter builds the core-api HTTP handler.
func NewRouter(api *API, authSvc *auth.Service) http.Handler {
	if api.Resources == nil {
		api.Resources = NewResourceStore()
	}
	if api.Metrics == nil {
		api.Metrics = observability.NewMetrics("core-api")
	}
	if api.RecoveryLimiter == nil {
		api.RecoveryLimiter = middleware.DefaultRecoveryLimiter()
	}

	idempotency := middleware.Idempotency(api.Redis, 24*time.Hour)

	r := chi.NewRouter()
	r.Use(middleware.TrustedRealIP)
	r.Use(chimw.Recoverer)
	r.Use(api.Metrics.Middleware)
	r.Use(middleware.RequestID)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CSRF)
	r.Use(middleware.Session(authSvc))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   authSvc.RPOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-CSRF", "X-Request-ID", "X-GEO-Bootstrap-Token", "Idempotency-Key"},
		ExposedHeaders:   []string{"X-Idempotency-Replayed"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", api.Healthz)
	r.Get("/readyz", api.Readyz)
	r.Get("/metrics", api.Metrics.Handler().ServeHTTP)

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.Use(middleware.NoStore)
			r.Get("/me", api.Me)
			r.Post("/setup/options", api.SetupOptions)
			r.Post("/setup", api.Setup)
			r.Post("/logout", api.Logout)
			r.Post("/recovery", api.Recovery)

			r.Post("/login/options", api.LoginOptions)
			r.Post("/login/verify", api.LoginVerify)

			r.Post("/register/options", api.RegisterBegin)
			r.Post("/register/verify", api.RegisterFinish)

			r.Post("/webauthn/register/begin", api.WebAuthnRegisterBegin)
			r.Post("/webauthn/register/finish", api.WebAuthnRegisterFinish)
			r.Post("/webauthn/login/begin", api.WebAuthnLoginBegin)
			r.Post("/webauthn/login/finish", api.WebAuthnLoginFinish)

			r.Group(func(r chi.Router) {
				r.Use(middleware.RequireAuth)
				r.Patch("/me", api.UpdateProfile)
				r.Get("/credentials", api.ListCredentials)
				r.Post("/step-up/clear", api.ClearStepUp)
			})
		})

		r.Route("/sessions", func(r chi.Router) {
			r.Use(middleware.RequireAuth)
			r.Get("/", api.ListAuthSessions)
			r.Delete("/{id}", api.RevokeAuthSession)
			r.Post("/rotate", api.RotateSession)
			r.With(idempotency).Post("/start", api.StartTrackingSession)
			r.Post("/pause", api.PauseTrackingSession)
			r.Post("/stop", api.StopTrackingSession)
		})

		r.Route("/devices", func(r chi.Router) {
			r.Post("/enroll/confirm", api.EnrollConfirm)
			r.Group(func(r chi.Router) {
				r.Use(middleware.RequireAuth)
				r.With(idempotency).Post("/enroll/start", api.EnrollStart)
				r.Get("/", api.ListDevices)
				r.Get("/{id}", api.GetDevice)
				r.Post("/{id}/revoke", api.RevokeDevice)
				r.Delete("/{id}", api.RevokeDevice)
			})
		})

		r.Route("/locations", func(r chi.Router) {
			r.Use(middleware.NoStore)
			r.Use(middleware.RequireAuth)
			r.Get("/live", api.LiveLocations)
			r.Get("/devices/{id}", api.DeviceLocation)
		})

		r.Route("/trust", func(r chi.Router) {
			r.Use(middleware.NoStore)
			r.Use(middleware.RequireAuth)
			r.Get("/", api.TrustAssessments)
		})

		r.Route("/geofences", func(r chi.Router) {
			r.Use(middleware.RequireAuth)
			r.Get("/", api.ListGeofences)
			r.With(idempotency).Post("/", api.CreateGeofence)
			r.Get("/{id}", api.GetGeofence)
			r.Patch("/{id}", api.UpdateGeofence)
			r.Delete("/{id}", api.DeleteGeofence)
		})

		r.Route("/trips", func(r chi.Router) {
			r.Use(middleware.RequireAuth)
			r.Get("/", api.ListTrips)
			r.With(idempotency).Post("/", api.CreateTrip)
			r.Get("/{id}", api.GetTrip)
			r.Patch("/{id}", api.UpdateTrip)
			r.Get("/{id}/points", api.TripPoints)
			r.Delete("/{id}", api.DeleteTrip)
		})

		r.Route("/alerts", func(r chi.Router) {
			r.Use(middleware.RequireAuth)
			r.Get("/", api.ListAlerts)
			r.Get("/{id}", api.GetAlert)
			r.Post("/{id}/ack", api.AckAlert)
			r.Post("/{id}/dismiss", api.DismissAlert)
		})

		r.Route("/consents", func(r chi.Router) {
			r.Use(middleware.RequireAuth)
			r.Get("/", api.ListConsents)
			r.Put("/", api.UpsertConsent)
			r.Get("/{purpose}", api.GetConsent)
			r.Delete("/{purpose}", api.RevokeConsent)
		})

		r.Route("/admin", func(r chi.Router) {
			r.Use(middleware.RequireAuth)
			r.Use(middleware.RequireStepUp)
			r.Get("/health", api.AdminHealth)
			r.Get("/carriers", api.AdminCarriers)
			r.Get("/subscriptions", api.AdminSubscriptions)
			r.With(idempotency).Post("/subscriptions", api.CreateAdminSubscription)
			r.Delete("/subscriptions/{id}", api.DeleteAdminSubscription)
			r.Get("/events", api.AdminEvents)
			r.Get("/metrics", api.AdminMetrics)
			r.Get("/audit", api.AdminAudit)
			r.Get("/backups", api.AdminBackups)
			r.Get("/config", api.AdminConfig)
		})
	})

	return r
}
