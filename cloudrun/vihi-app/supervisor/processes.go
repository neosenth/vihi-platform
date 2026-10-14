package main

import (
	"os"
	"strings"
)

// Proc is one managed process in the pack.
type Proc struct {
	Name string
	// Stage controls start ordering: "infra" (nats/valkey) -> "app" -> "edge" (caddy).
	Stage string
	Dir   string
	Cmd   []string
	Env   map[string]string
	// ReadyTCP, when set, is a host:port the supervisor waits for before
	// declaring the stage ready (infra stage only).
	ReadyTCP string
	// Optional processes are skipped (with a warning) when Cmd[0] is missing.
	Optional bool
	// KeepContainerPort keeps the Cloud Run injected PORT/HOSTNAME for this
	// process (only caddy wants them).
	KeepContainerPort bool
}

const (
	stageInfra = "infra"
	stageApp   = "app"
	stageEdge  = "edge"
)

// Shared env fragments -------------------------------------------------------

// db returns the per-service Postgres env. DB_HOST/DB_USER/DB_PASSWORD are
// container-level (one Neon pooled endpoint, one owner role — Phase 2.1);
// only DB_NAME and the pool sizes differ per service.
func db(name string) map[string]string {
	return map[string]string{
		"DB_HOST":              "${DB_HOST}",
		"DB_PORT":              "${DB_PORT:-5432}",
		"DB_NAME":              name,
		"DB_SSLMODE":           "${DB_SSLMODE:-require}",
		"DB_MAX_OPEN_CONNS":    "${DB_MAX_OPEN_CONNS:-3}",
		"DB_MAX_IDLE_CONNS":    "${DB_MAX_IDLE_CONNS:-2}",
		"DB_CONN_MAX_LIFETIME": "${DB_CONN_MAX_LIFETIME:-5m}",
	}
}

// databaseURL is the composed DSN some services (video, interaction, ai) read
// directly. k8s built it with $(VAR) interpolation; we do it here.
func databaseURL(name string) string {
	return "postgres://${DB_USER}:${DB_PASSWORD}@${DB_HOST}:${DB_PORT:-5432}/" + name + "?sslmode=${DB_SSLMODE:-require}"
}

func redis(prefix string) map[string]string {
	return map[string]string{
		"REDIS_MODE":       "standalone",
		"REDIS_ADDR":       "${REDIS_ADDR:-127.0.0.1:6379}",
		"REDIS_DB":         "0",
		"REDIS_KEY_PREFIX": prefix,
		"REDIS_PASSWORD":   "",
		"REDIS_POOL_SIZE":  "10",
	}
}

func nats() map[string]string {
	return map[string]string{
		"NATS_SERVERS": "${NATS_URL:-nats://127.0.0.1:4222}",
		// Optional. The in-pack nats-server runs without auth (see
		// docker/nats.conf) and every service applies the token only when it is
		// non-empty. Set NATS_AUTH_TOKEN only when NATS_URL points at an
		// external, authenticated broker.
		"NATS_AUTH_TOKEN": "${NATS_AUTH_TOKEN}",
	}
}

func merge(ms ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// Localhost service URLs -----------------------------------------------------

const (
	urlUser         = "http://127.0.0.1:8001"
	urlVideo        = "http://127.0.0.1:8002"
	urlInteraction  = "http://127.0.0.1:8003"
	urlChat         = "http://127.0.0.1:8004"
	urlSearch       = "http://127.0.0.1:8005"
	urlFeed         = "http://127.0.0.1:8007"
	urlNotification = "http://127.0.0.1:8008"
	urlLink         = "http://127.0.0.1:8010"
	urlBooking      = "http://127.0.0.1:8011"
	urlAI           = "http://127.0.0.1:8013"
	urlContent      = "http://127.0.0.1:8016"
	urlAdmin        = "http://127.0.0.1:8019"
	urlLocalization = "http://127.0.0.1:8021"
	urlVerification = "http://127.0.0.1:8022"
)

// Processes returns the full process table, minus anything listed in
// DISABLED_PROCS (comma separated).
func Processes() []Proc {
	disabled := map[string]bool{}
	for _, n := range strings.Split(os.Getenv("DISABLED_PROCS"), ",") {
		if n = strings.TrimSpace(n); n != "" {
			disabled[n] = true
		}
	}
	out := make([]Proc, 0, len(allProcs))
	for _, p := range allProcs {
		if disabled[p.Name] {
			continue
		}
		out = append(out, p)
	}
	return out
}

var allProcs = []Proc{
	// ---------------------------------------------------------------- infra
	{
		Name:  "nats",
		Stage: stageInfra,
		Dir:   "/tmp",
		// JetStream limits are config-file-only (the CLI exposes just -js/-sd),
		// and they matter: the store lives on /tmp, a RAM-backed tmpfs on
		// Cloud Run. See docker/nats.conf.
		Cmd:      []string{"/usr/local/bin/nats-server", "-js", "-c", "/etc/nats/nats.conf"},
		ReadyTCP: "127.0.0.1:4222",
	},
	{
		Name:     "valkey",
		Stage:    stageInfra,
		Dir:      "/tmp",
		Cmd:      []string{"/usr/local/bin/valkey-server", "--port", "6379", "--bind", "127.0.0.1", "--save", "", "--appendonly", "no", "--maxmemory", "192mb", "--maxmemory-policy", "allkeys-lru"},
		ReadyTCP: "127.0.0.1:6379",
	},

	// ------------------------------------------------------------------ app
	{
		Name:  "gateway",
		Stage: stageApp,
		Dir:   "/app/gateway",
		Cmd:   []string{"/app/gateway/server"},
		Env: merge(redis("gateway"), map[string]string{
			"PORT":                     "8000",
			"SERVICE_URL_USER":         urlUser,
			"SERVICE_URL_VIDEO":        urlVideo,
			"SERVICE_URL_INTERACTION":  urlInteraction,
			"SERVICE_URL_CHAT":         urlChat,
			"SERVICE_URL_SEARCH":       urlSearch,
			"SERVICE_URL_FEED":         urlFeed,
			"SERVICE_URL_CONTENT":      urlContent,
			"SERVICE_URL_NOTIFICATION": urlNotification,
			"SERVICE_URL_BOOKING":      urlBooking,
			"SERVICE_URL_AI":           urlAI,
			"SERVICE_URL_VERIFICATION": urlVerification,
			// SERVICE_URL_PAYMENT intentionally unset — payment-service is out
			// of the pack, the gateway simply skips that route.
			// SERVICE_URL_FEED_ML intentionally unset — prod never exposed the
			// FeedML RPCs publicly; feed-service talks to it directly.
			"ENABLE_REFLECTION":        "true",
			"CORS_ALLOWED_ORIGINS":     "${CORS_ALLOWED_ORIGINS:-*}",
			"CORS_ALLOW_CREDENTIALS":   "true",
			"RATE_LIMIT_PER_MIN":       "${RATE_LIMIT_PER_MIN:-6000}",
			"RATE_LIMIT_PER_HOUR":      "${RATE_LIMIT_PER_HOUR:-360000}",
			"TRUST_PROXY":              "true",
			"GEOIP_ENABLED":            "${GEOIP_ENABLED:-true}",
			"GEOIP_STRICT_STARTUP":     "${GEOIP_STRICT_STARTUP:-false}",
			"GEOIP_DB_PATH":            "${GEOIP_DB_PATH:-/var/lib/geoip/dbip-city-lite.mmdb}",
			"GEOIP_CACHE_ENABLED":      "true",
			"GEOIP_CACHE_MAX_ENTRIES":  "50000",
			"GEOIP_CACHE_TTL":          "24h",
			"GEOIP_NEGATIVE_CACHE_TTL": "5m",

			"PUBLIC_ENDPOINT_1":  "/health",
			"PUBLIC_ENDPOINT_2":  "/ready",
			"PUBLIC_ENDPOINT_3":  "/grpc.reflection.v1.ServerReflection/ServerReflectionInfo",
			"PUBLIC_ENDPOINT_4":  "/grpc.reflection.v1alpha.ServerReflection/ServerReflectionInfo",
			"PUBLIC_ENDPOINT_5":  "/user.v1.UserService/Register",
			"PUBLIC_ENDPOINT_6":  "/user.v1.UserService/Authenticate",
			"PUBLIC_ENDPOINT_7":  "/user.v1.UserService/ResendRegisterOTP",
			"PUBLIC_ENDPOINT_8":  "/user.v1.UserService/VerifyRegisterOTP",
			"PUBLIC_ENDPOINT_9":  "/user.v1.UserService/ValidateToken",
			"PUBLIC_ENDPOINT_10": "/user.v1.UserService/SendPhoneLoginOTP",
			"PUBLIC_ENDPOINT_11": "/user.v1.UserService/VerifyPhoneLoginOTP",
			"PUBLIC_ENDPOINT_12": "/user.v1.UserService/GoogleAuth",
			"PUBLIC_ENDPOINT_13": "/user.v1.UserService/GetGoogleAuthURL",
			"PUBLIC_ENDPOINT_14": "/user.v1.UserService/GoogleAuthCallback",
			"PUBLIC_ENDPOINT_15": "/user.v1.UserService/RefreshToken",
			"PUBLIC_ENDPOINT_16": "/user.v1.UserService/InitiateForgotPassword",
			"PUBLIC_ENDPOINT_17": "/user.v1.UserService/ConfirmForgotPassword",
			"PUBLIC_ENDPOINT_18": "/user.v1.UserService/CheckUsernameAvailability",
			"PUBLIC_ENDPOINT_19": "/user.v1.UserService/GetAppConfig",
			"PUBLIC_ENDPOINT_20": "/booking.v1.BookingService/ListServiceCategories",
			"PUBLIC_ENDPOINT_21": "/booking.v1.BookingService/ListServicesInCategory",
			"PUBLIC_ENDPOINT_22": "/booking.v1.BookingService/ListCatalogItems",
			"PUBLIC_ENDPOINT_23": "/booking.v1.BookingService/ListProsForService",
			"PUBLIC_ENDPOINT_24": "/booking.v1.BookingService/GetProStorefront",
			"PUBLIC_ENDPOINT_25": "/booking.v1.BookingService/ListHomeBanners",
			"PUBLIC_ENDPOINT_26": "/booking.v1.BookingService/ListTopPros",
			"PUBLIC_ENDPOINT_27": "/feed.v1.FeedService/GetWatchProsFeed",
			"PUBLIC_ENDPOINT_28": "/user.v1.UserService/CheckServiceability",
			"PUBLIC_ENDPOINT_29": "/user.v1.UserService/ListServedAreas",
			"PUBLIC_ENDPOINT_30": "/user.v1.UserService/IssueGuestMediaToken",
			"PUBLIC_ENDPOINT_31": "/interaction.v1.InteractionService/TrackFunnelEvent",
		}),
	},
	{
		Name:  "user-service",
		Stage: stageApp,
		Dir:   "/app/user-service",
		Cmd:   []string{"/app/user-service/server"},
		Env: merge(db("vihi_user_db"), redis("user-service"), nats(), map[string]string{
			"PORT":                  "8001",
			"SERVICE_NAME":          "user-service",
			"SHUTDOWN_TIMEOUT":      "10s",
			"ENABLE_REFLECTION":     "true",
			"ACCESS_TOKEN_EXPIRY":   "24h",
			"REFRESH_TOKEN_EXPIRY":  "2160h",
			"MAX_SESSIONS_PER_USER": "5",
			"DEFAULT_PAGE_SIZE":     "10",
			"MAX_PAGE_SIZE":         "100",

			"EMAIL_OTP_VERIFICATION_TEMPLATE":    "NEOSENTH_OTP",
			"EMAIL_OTP_SET_EMAIL_TEMPLATE":       "NEOSENTH_OTP",
			"EMAIL_OTP_FROM_NAME":                "Neosenth Auth",
			"EMAIL_OTP_FROM_EMAIL":               "noreply@neosenth.com",
			"EMAIL_OTP_SUBJECT":                  "Your OTP Code - NEOSENTH",
			"EMAIL_OTP_SET_EMAIL_SUBJECT":        "Verify Your Email Address - NEOSENTH",
			"EMAIL_OTP_EXPIRY_MINUTES":           "10",
			"EMAIL_OTP_COMPANY_NAME":             "NEOSENTH",
			"EMAIL_OTP_PASSWORD_CHANGE_TEMPLATE": "NEOSENTH_OTP",
			"EMAIL_OTP_PASSWORD_CHANGE_SUBJECT":  "Password Change Verification - NEOSENTH",
			"SMS_OTP_VERIFICATION_TEMPLATE":      "NEOSENTH_OTP",
			"SMS_OTP_SET_PHONE_TEMPLATE":         "NEOSENTH_OTP",
			"SMS_OTP_PASSWORD_CHANGE_TEMPLATE":   "NEOSENTH_OTP",
			"OTP_EXPIRY":                         "10m",
			"OTP_COOLDOWN":                       "60s",

			"PASSWORD_MIN_LENGTH":        "12",
			"PASSWORD_REQUIRE_UPPERCASE": "true",
			"PASSWORD_REQUIRE_LOWERCASE": "true",
			"PASSWORD_REQUIRE_NUMBER":    "true",
			"PASSWORD_REQUIRE_SPECIAL":   "true",

			"RL_AUTH_LIMIT":                  "20",
			"RL_AUTH_WINDOW":                 "1h",
			"RL_SEND_OTP_LIMIT":              "5",
			"RL_SEND_OTP_WINDOW":             "1h",
			"RL_VERIFY_OTP_LIMIT":            "10",
			"RL_VERIFY_OTP_WINDOW":           "15m",
			"RL_CREATE_USER_LIMIT":           "5",
			"RL_CREATE_USER_WINDOW":          "24h",
			"RL_PHONE_OTP_LIMIT":             "20",
			"RL_PHONE_OTP_WINDOW":            "10m",
			"RL_VERIFY_PHONE_OTP_LIMIT":      "5",
			"RL_VERIFY_PHONE_OTP_WINDOW":     "15m",
			"RL_CHECK_USERNAME_LIMIT":        "20",
			"RL_CHECK_USERNAME_WINDOW":       "10m",
			"RL_GET_USER_BY_USERNAME_LIMIT":  "30",
			"RL_GET_USER_BY_USERNAME_WINDOW": "10m",

			"NATS_SUBJECT_EMAIL":       "vihi.notification.email.commands.v1",
			"NATS_SUBJECT_SMS":         "vihi.notification.sms.commands.v1",
			"NATS_SUBJECT_USER_EVENTS": "vihi.user.events.v1",

			"S3_USE_PATH_STYLE": "true",
		}),
	},
	{
		Name:  "video-service",
		Stage: stageApp,
		Dir:   "/app/video-service",
		Cmd:   []string{"/app/video-service/server"},
		Env: merge(db("vihi_video_db"), redis("video-service"), nats(), map[string]string{
			"SERVER_PORT":              "8002",
			"SERVER_HOST":              "0.0.0.0",
			"SERVER_READ_TIMEOUT":      "30s",
			"SERVER_WRITE_TIMEOUT":     "30s",
			"SERVER_SHUTDOWN_TIMEOUT":  "15s",
			"SERVER_ENABLE_REFLECTION": "true",
			"SERVICE_NAME":             "video-service",
			"DATABASE_URL":             databaseURL("vihi_video_db"),

			"S3_USE_PATH_STYLE":   "true",
			"S3_UPLOAD_EXPIRY":    "15m",
			"S3_MULTIPART_SIZE":   "104857600",
			"MAX_VIDEO_SIZE":      "524288000",
			"MAX_THUMBNAIL_SIZE":  "5242880",
			"DEFAULT_PAGE_SIZE":   "20",
			"MAX_PAGE_SIZE":       "100",
			"TRENDING_SOUNDS_MIN": "10",

			"NATS_SUBJECT_PROCESSING": "vihi.video.lifecycle.events.v1",
			"NATS_SUBJECT_STATUS":     "vihi.video.processing.events.v1",
			// config validates this one as required (it has a default, but be explicit)
			"NATS_SUBJECT_SUBTITLE_REQUESTS": "vihi.localization.subtitles.requested.v1",
			"NATS_WRITE_TIMEOUT":             "10s",
			"NATS_REQUIRED_ACKS":             "-1",

			"USER_SERVICE_URL":        urlUser,
			"USER_SERVICE_TIMEOUT":    "5s",
			"USER_SERVICE_CACHE_TTL":  "5m",
			"CONTENT_SERVICE_URL":     urlContent,
			"CONTENT_SERVICE_TIMEOUT": "5s",

			"SEARCH_INDEX_REFRESH_ENABLED":  "true",
			"SEARCH_INDEX_REFRESH_INTERVAL": "5m",
			"SEARCH_INDEX_LOCK_TTL":         "10m",
		}),
	},
	{
		Name:  "interaction-service",
		Stage: stageApp,
		Dir:   "/app/interaction-service",
		Cmd:   []string{"/app/interaction-service/server"},
		Env: merge(db("vihi_interaction_db"), redis("interaction-service"), nats(), map[string]string{
			"SERVER_PORT":              "8003",
			"SERVER_HOST":              "0.0.0.0",
			"SERVER_READ_TIMEOUT":      "30s",
			"SERVER_WRITE_TIMEOUT":     "30s",
			"SERVER_SHUTDOWN_TIMEOUT":  "15s",
			"SERVER_ENABLE_REFLECTION": "true",
			"SERVICE_NAME":             "interaction-service",
			"DATABASE_URL":             databaseURL("vihi_interaction_db"),

			"NATS_SUBJECT_EVENTS": "vihi.interaction.engagement.events.v1",
			"NATS_WRITE_TIMEOUT":  "10s",
			"NATS_REQUIRED_ACKS":  "-1",

			"MAX_COMMENT_LENGTH":     "1000",
			"MAX_COMMENTS_PER_VIDEO": "10000",
			"VIEW_SESSION_WINDOW":    "30m",
			"LIKE_RATE_LIMIT":        "100",
			"COMMENT_RATE_LIMIT":     "30",
			"EVENT_BATCH_SIZE":       "50",
			"DEFAULT_PAGE_SIZE":      "20",
			"MAX_PAGE_SIZE":          "100",

			"USER_SERVICE_URL":        urlUser,
			"USER_SERVICE_TIMEOUT":    "5s",
			"USER_SERVICE_CACHE_TTL":  "5m",
			"CONTENT_SERVICE_URL":     urlContent,
			"CONTENT_SERVICE_TIMEOUT": "5s",
			"VIDEO_SERVICE_URL":       urlVideo,
			"VIDEO_SERVICE_TIMEOUT":   "10s",
		}),
	},
	{
		Name:  "chat-service",
		Stage: stageApp,
		Dir:   "/app/chat-service",
		Cmd:   []string{"/app/chat-service/server"},
		Env: merge(db("vihi_chat_db"), redis("chat-service"), nats(), map[string]string{
			"SERVER_PORT":              "8004",
			"SERVER_HOST":              "0.0.0.0",
			"SERVER_SHUTDOWN_TIMEOUT":  "15s",
			"SERVER_ENABLE_REFLECTION": "true",
			"SERVICE_NAME":             "chat-service",

			"S3_USE_PATH_STYLE": "true",
			"S3_USE_SSL":        "true",
			"S3_UPLOAD_EXPIRY":  "24h",
			"MAX_MEDIA_SIZE":    "104857600",
			"DEFAULT_PAGE_SIZE": "20",
			"MAX_PAGE_SIZE":     "100",

			"NATS_SUBJECT_CHAT_EVENTS": "vihi.chat.events.v1",
			"USER_SERVICE_URL":         urlUser,
			"USER_SERVICE_TIMEOUT":     "5s",
		}),
	},
	{
		Name:  "search-service",
		Stage: stageApp,
		Dir:   "/app/search-service",
		Cmd:   []string{"/app/search-service/server"},
		Env: merge(redis("search-service"), map[string]string{
			"PORT":              "8005",
			"HOST":              "0.0.0.0",
			"SHUTDOWN_TIMEOUT":  "10s",
			"ENABLE_REFLECTION": "true",
			"SERVICE_NAME":      "search-service",

			"USER_SERVICE_URL":            urlUser,
			"USER_SERVICE_TIMEOUT":        "5s",
			"VIDEO_SERVICE_URL":           urlVideo,
			"VIDEO_SERVICE_TIMEOUT":       "5s",
			"FEED_SERVICE_URL":            urlFeed,
			"FEED_SERVICE_TIMEOUT":        "10s",
			"INTERACTION_SERVICE_URL":     urlInteraction,
			"INTERACTION_SERVICE_TIMEOUT": "5s",

			"CACHE_ENABLED":     "true",
			"CACHE_USER_TTL":    "5m",
			"CACHE_VIDEO_TTL":   "2m",
			"CACHE_HASHTAG_TTL": "10m",
			"DEFAULT_PAGE_SIZE": "20",
			"MAX_PAGE_SIZE":     "100",
			"MAX_QUERY_LENGTH":  "100",
			"DEFAULT_LIMIT":     "20",

			"RATE_LIMIT_ENABLED":             "true",
			"RATE_LIMIT_FAIL_OPEN":           "true",
			"RATE_LIMIT_TRUST_PROXY_HEADERS": "true",
			"RATE_LIMIT_KEY_PREFIX":          "search-service:rate-limit",
			"SEARCH_RATE_LIMIT_RPM":          "60",
			"SEARCH_RATE_LIMIT_BURST":        "20",
			"AUTOCOMPLETE_RATE_LIMIT_RPM":    "120",
			"AUTOCOMPLETE_RATE_LIMIT_BURST":  "30",
		}),
	},
	{
		Name:  "feed-service",
		Stage: stageApp,
		Dir:   "/app/feed-service",
		Cmd:   []string{"/app/feed-service/server"},
		Env: merge(db("vihi_feed_db"), redis("feed-service"), nats(), map[string]string{
			"SERVICE_NAME":                "vihi-feed-service",
			"SERVICE_HOST":                "0.0.0.0",
			"SERVICE_PORT":                "8007",
			"ENABLE_REFLECTION":           "true",
			"SERVICE_READ_TIMEOUT":        "30s",
			"SERVICE_WRITE_TIMEOUT":       "30s",
			"SERVICE_IDLE_TIMEOUT":        "120s",
			"SERVICE_READ_HEADER_TIMEOUT": "10s",
			"SERVICE_MAX_HEADER_BYTES":    "1048576",
			"DB_CONN_MAX_IDLE_TIME":       "2m",
			"REDIS_MIN_IDLE_CONNS":        "2",

			"NATS_DURABLE":                 "feed-service-group",
			"NATS_SUBJECT_EVENTS":          "vihi.interaction.engagement.events.v1",
			"NATS_SUBJECT_VIDEO_LIFECYCLE": "vihi.video.lifecycle.events.v1",
			"NATS_SUBJECT_CONTENT_EVENTS":  "vihi.content.events.v1",

			"VIDEO_SERVICE_URL":           urlVideo,
			"VIDEO_SERVICE_TIMEOUT":       "10s",
			"CONTENT_SERVICE_URL":         urlContent,
			"CONTENT_SERVICE_TIMEOUT":     "10s",
			"USER_SERVICE_URL":            urlUser,
			"USER_SERVICE_TIMEOUT":        "10s",
			"INTERACTION_SERVICE_URL":     urlInteraction,
			"INTERACTION_SERVICE_ENABLED": "true",
			"SHARE_LINK_BASE_URL":         "${SHARE_BASE_URL:-https://vihi.now}",

			"FEED_PROJECTION_BACKFILL_ENABLED":    "true",
			"FEED_PROJECTION_BACKFILL_INTERVAL":   "10m",
			"FEED_PROJECTION_BACKFILL_BATCH_SIZE": "200",
			"FEED_PROJECTION_FALLBACK_QUEUE_MAX":  "5000",

			// prod overrides (clusters/prod/.../patch-env-config.yaml)
			"FEED_ML_ENABLED":                           "${FEED_ML_ENABLED:-true}",
			"FEED_ML_ENABLE_FYP_RERANK":                 "${FEED_ML_ENABLE_FYP_RERANK:-true}",
			"FEED_ML_ENABLE_FOLLOWING_RERANK":           "${FEED_ML_ENABLE_FOLLOWING_RERANK:-true}",
			"FEED_ML_ENABLE_DISCOVER_RERANK":            "${FEED_ML_ENABLE_DISCOVER_RERANK:-true}",
			"FEED_ML_ENABLE_SEARCH_RERANK":              "${FEED_ML_ENABLE_SEARCH_RERANK:-true}",
			"FEED_ML_ROLLOUT_PERCENT_FYP":               "${FEED_ML_ROLLOUT_PERCENT_FYP:-100}",
			"FEED_ML_ROLLOUT_PERCENT_FOLLOWING":         "${FEED_ML_ROLLOUT_PERCENT_FOLLOWING:-100}",
			"FEED_ML_ROLLOUT_PERCENT_DISCOVER":          "${FEED_ML_ROLLOUT_PERCENT_DISCOVER:-100}",
			"FEED_ML_ROLLOUT_PERCENT_SEARCH":            "${FEED_ML_ROLLOUT_PERCENT_SEARCH:-100}",
			"FEED_ML_COHORT_SALT":                       "${FEED_ML_COHORT_SALT:-prod-phase8-cohort}",
			"FEED_ML_HOST":                              "http://127.0.0.1",
			"FEED_ML_PORT":                              "50051",
			"FEED_ML_MODEL_VERSION":                     "phase7-v1",
			"FEED_ML_TIMEOUT":                           "${FEED_ML_TIMEOUT:-150ms}",
			"FEED_ML_NOTIFICATION_TIMEOUT":              "4s",
			"FEED_ML_DEBUG_SCORE_BREAKDOWN_SAMPLE_RATE": "0.01",
			"FEED_ML_FALLBACK_CACHE_TTL":                "30s",

			"RATE_LIMIT_ENABLED":               "true",
			"RATE_LIMIT_FAIL_OPEN":             "true",
			"RATE_LIMIT_TRUST_PROXY_HEADERS":   "true",
			"RATE_LIMIT_KEY_PREFIX":            "feed-service:rate-limit",
			"RATE_LIMIT_FEED_RPM":              "60",
			"RATE_LIMIT_FEED_BURST":            "20",
			"RATE_LIMIT_DISCOVER_RPM":          "60",
			"RATE_LIMIT_DISCOVER_BURST":        "20",
			"RATE_LIMIT_UPDATE_LOCATION_RPM":   "24",
			"RATE_LIMIT_UPDATE_LOCATION_BURST": "6",
		}),
	},
	{
		Name:  "notification-service",
		Stage: stageApp,
		Dir:   "/app/notification-service",
		Cmd:   []string{"/app/notification-service/server"},
		Env: merge(db("vihi_notification_db"), redis("notification-service"), nats(), map[string]string{
			"SERVICE_NAME":              "notification-service",
			"SERVICE_HOST":              "0.0.0.0",
			"SERVICE_PORT":              "8008",
			"SERVICE_ENABLE_REFLECTION": "true",
			"REDIS_MIN_IDLE_CONNS":      "2",

			"FCM_ENABLED":       "${FCM_ENABLED:-true}",
			"FCM_CREDENTIALS":   "${FCM_CREDENTIALS:-/etc/notification-service/fcm-credentials.json}",
			"PUSH_WORKER_COUNT": "10",
			"PUSH_QUEUE_SIZE":   "256",

			"NATS_DURABLE":                     "notification-service",
			"NATS_SUBJECT_INTERACTION_EVENTS":  "vihi.interaction.engagement.events.v1",
			"NATS_SUBJECT_USER_EVENTS":         "vihi.user.events.v1",
			"NATS_SUBJECT_VIDEO_EVENTS":        "vihi.video.processing.events.v1",
			"NATS_SUBJECT_CHAT_EVENTS":         "vihi.chat.events.v1",
			"NATS_SUBJECT_CONTENT_EVENTS":      "vihi.content.events.v1",
			"NATS_SUBJECT_VERIFICATION_EVENTS": "vihi.verification.events.v1",

			"USER_SERVICE_URL":     urlUser,
			"USER_SERVICE_TIMEOUT": "5s",
			"FEED_SERVICE_URL":     urlFeed,
			"FEED_SERVICE_TIMEOUT": "5s",

			// prod overrides
			"NEW_POST_NOTIFICATIONS_ENABLED":              "${NEW_POST_NOTIFICATIONS_ENABLED:-true}",
			"NEW_POST_NOTIFICATIONS_ENABLE_INTEREST_LANE": "${NEW_POST_NOTIFICATIONS_ENABLE_INTEREST_LANE:-true}",
		}),
	},
	{
		Name:  "link-service",
		Stage: stageApp,
		// CWD matters: the handler resolves static assets relative to the
		// process working directory (public/…).
		Dir: "/app/link-service",
		Cmd: []string{"/app/link-service/server"},
		Env: merge(db("vihi_share_link_db"), redis("link-service"), nats(), map[string]string{
			"SERVICE_NAME":          "link-service",
			"SERVICE_HOST":          "0.0.0.0",
			"SERVICE_PORT":          "8010",
			"SERVICE_READ_TIMEOUT":  "10s",
			"SERVICE_WRITE_TIMEOUT": "15s",
			"SERVICE_IDLE_TIMEOUT":  "60s",
			"REDIS_MIN_IDLE_CONNS":  "2",

			"NATS_DURABLE":                "link-service",
			"NATS_SUBJECT_EVENTS":         "vihi.share.events.v1",
			"NATS_SUBJECT_CONTENT_EVENTS": "vihi.content.events.v1",

			"SHARE_BASE_URL":                    "${SHARE_BASE_URL:-https://vihi.now}",
			"SHARE_HOMEPAGE_REDIRECT_URL":       "${SHARE_BASE_URL:-https://vihi.now}",
			"SHARE_SHORT_CODE_LEN":              "10",
			"SHARE_RATE_LIMIT_CREATE_PER_MIN":   "10",
			"SHARE_RATE_LIMIT_REDIRECT_PER_MIN": "60",
			"SHARE_RATE_LIMIT_PREVIEW_PER_MIN":  "30",
			"SHARE_PREVIEW_CACHE_TTL":           "5m",
			"SHARE_PREVIEW_CACHE_STALE_TTL":     "30m",

			"FEED_SERVICE_URL":     urlFeed,
			"FEED_SERVICE_TIMEOUT": "12s",
			"USER_SERVICE_URL":     urlUser,
			"USER_SERVICE_TIMEOUT": "5s",

			"OPEN_APP_DEEPLINK_TEMPLATE":  "${OPEN_APP_DEEPLINK_TEMPLATE:-vihi://vihi.now/v/%s}",
			"ANDROID_PLAY_STORE_URL":      "${ANDROID_PLAY_STORE_URL:-https://play.google.com/store/apps/details?id=com.neosenth.vihi}",
			"ANDROID_PACKAGE_NAME":        "${APPLINKS_ANDROID_PACKAGE_NAME}",
			"ANDROID_SHA256_FINGERPRINTS": "${APPLINKS_ANDROID_SHA256_FINGERPRINTS}",
			"APPLE_TEAM_ID":               "${APPLINKS_APPLE_TEAM_ID}",
			"APPLE_BUNDLE_ID":             "${APPLINKS_APPLE_BUNDLE_ID}",
		}),
	},
	{
		Name:  "booking-service",
		Stage: stageApp,
		Dir:   "/app/booking-service",
		Cmd:   []string{"/app/booking-service/server"},
		Env: merge(db("vihi_booking_db"), redis("booking-service"), nats(), map[string]string{
			"SERVICE_NAME":              "booking-service",
			"SERVICE_HOST":              "0.0.0.0",
			"SERVICE_PORT":              "8011",
			"SERVICE_ENABLE_REFLECTION": "true",
			"REDIS_MIN_IDLE_CONNS":      "2",
			"NATS_DURABLE":              "booking-service-group",

			"USER_SERVICE_BASE_URL":    urlUser,
			"CHAT_SERVICE_BASE_URL":    urlChat,
			"CONTENT_SERVICE_BASE_URL": urlContent,
			"VIDEO_SERVICE_BASE_URL":   urlVideo,
			// localization / verification upstreams (catalog). NB: booking
			// reads LOCALIZATION_SERVICE_URL but VERIFICATION_SERVICE_BASE_URL.
			"LOCALIZATION_SERVICE_URL":         urlLocalization,
			"LOCALIZATION_SERVICE_TIMEOUT":     "3s",
			"VERIFICATION_SERVICE_BASE_URL":    urlVerification,
			"VERIFICATION_SERVICE_TIMEOUT":     "3s",
			"VERIFICATION_ENFORCEMENT_ENABLED": "true",

			"S3_USE_PATH_STYLE": "true",
			"S3_USE_SSL":        "true",
			"S3_UPLOAD_EXPIRY":  "24h",
		}),
	},
	{
		Name:  "content-service",
		Stage: stageApp,
		Dir:   "/app/content-service",
		Cmd:   []string{"/app/content-service/server"},
		Env: merge(db("vihi_content_db"), nats(), map[string]string{
			"SERVICE_NAME":                 "content-service",
			"SERVICE_HOST":                 "0.0.0.0",
			"SERVICE_PORT":                 "8016",
			"SERVICE_ENABLE_REFLECTION":    "true",
			"NATS_SUBJECT_CONTENT_EVENTS":  "vihi.content.events.v1",
			"USER_SERVICE_URL":             urlUser,
			"USER_SERVICE_TIMEOUT":         "5s",
			"LOCALIZATION_SERVICE_URL":     urlLocalization,
			"LOCALIZATION_SERVICE_TIMEOUT": "3s",
		}),
	},
	{
		Name:  "admin-service",
		Stage: stageApp,
		Dir:   "/app/admin-service",
		Cmd:   []string{"/app/admin-service/server"},
		Env: merge(db("vihi_admin_db"), map[string]string{
			"SERVICE_NAME":              "vihi-admin-service",
			"INTERNAL_SERVICE_NAME":     "vihi-admin-service",
			"SERVICE_HOST":              "0.0.0.0",
			"SERVICE_PORT":              "8019",
			"SERVICE_ENABLE_REFLECTION": "true",
			"ADMIN_TOTP_ISSUER":         "ViHi Console",
			"VIDEO_SERVICE_BASE_URL":    urlVideo,
			"ADMIN_SESSION_TTL":         "8h",
			"ADMIN_LOGIN_CHALLENGE_TTL": "10m",
			"DB_CONN_MAX_LIFETIME":      "30m",

			"USER_SERVICE_BASE_URL":         urlUser,
			"CONTENT_SERVICE_BASE_URL":      urlContent,
			"VERIFICATION_SERVICE_BASE_URL": urlVerification,
			"BOOKING_SERVICE_BASE_URL":      urlBooking,
			"INTERACTION_SERVICE_BASE_URL":  urlInteraction,
			// PAYMENT_SERVICE_BASE_URL intentionally unset (service excluded).
		}),
	},
	{
		Name:  "localization-service",
		Stage: stageApp,
		Dir:   "/app/localization-service",
		Cmd:   []string{"/app/localization-service/localization-server"},
		Env: merge(db("vihi_localization_db"), map[string]string{
			"SERVICE_NAME":              "localization-service",
			"SERVICE_HOST":              "0.0.0.0",
			"SERVICE_PORT":              "8021",
			"SERVICE_ENABLE_REFLECTION": "true",
			"SUPPORTED_LOCALES":         "en-IN,hi-IN,ta-IN,te-IN,bn-IN,or-IN,mr-IN,gu-IN,kn-IN,ml-IN",
			"DEFAULT_LOCALE":            "en-IN",
			"NORMALIZATION_VERSION":     "1",
			"GLOSSARY_VERSION":          "v1",
			"MAX_TEXT_LENGTH":           "5000",
		}),
	},
	{
		Name:  "localization-worker",
		Stage: stageApp,
		Dir:   "/app/localization-service",
		Cmd:   []string{"/app/localization-service/localization-worker"},
		Env: merge(db("vihi_localization_db"), nats(), map[string]string{
			"SERVICE_NAME":          "localization-worker",
			"TARGET":                "worker",
			"SUPPORTED_LOCALES":     "en-IN,hi-IN,ta-IN,te-IN,bn-IN,or-IN,mr-IN,gu-IN,kn-IN,ml-IN",
			"DEFAULT_LOCALE":        "en-IN",
			"NORMALIZATION_VERSION": "1",
			"GLOSSARY_VERSION":      "v1",
			"MAX_TEXT_LENGTH":       "5000",
			"SUBTITLE_JOB_TIMEOUT":  "15m",

			"NATS_DURABLE":                      "localization-worker",
			"NATS_PULL_BATCH_SIZE":              "2",
			"NATS_TEXT_UPSERT_CONCURRENCY":      "2",
			"NATS_TEXT_DELETE_CONCURRENCY":      "1",
			"NATS_SUBTITLE_REQUEST_CONCURRENCY": "2",
			"NATS_FETCH_TIMEOUT":                "5s",
			"NATS_ACK_WAIT":                     "30s",
			"NATS_ACK_PROGRESS_INTERVAL":        "10s",
			"NATS_TEXT_UPSERT_SUBJECT":          "vihi.localization.text.upserted.v1",
			"NATS_TEXT_DELETE_SUBJECT":          "vihi.localization.text.deleted.v1",
			"NATS_SUBTITLE_REQUEST_SUBJECT":     "vihi.localization.subtitles.requested.v1",

			// prod overrides (patch-env-config.yaml)
			"GOOGLE_CLOUD_PROJECT":         "${GOOGLE_CLOUD_PROJECT:-vihi-prod}",
			"GOOGLE_CLOUD_LOCATION":        "global",
			"GOOGLE_TRANSLATE_MODEL":       "general/nmt",
			"GOOGLE_SPEECH_LOCATION":       "${GOOGLE_SPEECH_LOCATION:-asia-southeast1}",
			"GOOGLE_SPEECH_ENDPOINT":       "${GOOGLE_SPEECH_ENDPOINT:-asia-southeast1-speech.googleapis.com:443}",
			"GOOGLE_SPEECH_MODEL":          "chirp_2",
			"GOOGLE_SPEECH_STAGING_BUCKET": "${GOOGLE_SPEECH_STAGING_BUCKET:-vihi-prod-localization-speech-staging}",
			"GOOGLE_GLOSSARY_BUCKET":       "${GOOGLE_GLOSSARY_BUCKET:-vihi-prod-localization-glossary}",

			"S3_USE_PATH_STYLE":     "true",
			"VIDEO_SERVICE_URL":     urlVideo,
			"VIDEO_SERVICE_TIMEOUT": "10s",
		}),
	},
	{
		Name:  "verification-service",
		Stage: stageApp,
		Dir:   "/app/verification-service",
		Cmd:   []string{"/app/verification-service/server"},
		Env: merge(db("vihi_verification_db"), nats(), map[string]string{
			"SERVICE_NAME":              "vihi-verification-service",
			"SERVICE_HOST":              "0.0.0.0",
			"SERVICE_PORT":              "8022",
			"SERVICE_ENABLE_REFLECTION": "true",

			"NATS_DURABLE":                     "verification-service",
			"NATS_SUBJECT_AI_EVENTS":           "vihi.ai.analysis.events.v1",
			"NATS_SUBJECT_VERIFICATION_EVENTS": "vihi.verification.events.v1",

			"VERIFICATION_ARTIFACT_ENDPOINT":          "${S3_ENDPOINT}",
			"VERIFICATION_ARTIFACT_REGION":            "${S3_REGION:-auto}",
			"VERIFICATION_ARTIFACT_BUCKET":            "${S3_VERIFICATION_BUCKET:-vihi-verification-artifacts-prod}",
			"VERIFICATION_ARTIFACT_USE_PATH_STYLE":    "true",
			"VERIFICATION_ARTIFACT_UPLOAD_EXPIRY":     "15m",
			"VERIFICATION_ARTIFACT_ACCESS_KEY_ID":     "${S3_ACCESS_KEY_ID}",
			"VERIFICATION_ARTIFACT_SECRET_ACCESS_KEY": "${S3_SECRET_ACCESS_KEY}",

			// prod overrides
			"DIGIO_BASE_URL":                 "${DIGIO_BASE_URL:-https://api.digio.in}",
			"DIGIO_FRONTEND_BASE_URL":        "${DIGIO_FRONTEND_BASE_URL:-https://app.digio.in}",
			"DIGIO_ENVIRONMENT":              "${DIGIO_ENVIRONMENT:-production}",
			"DIGIO_WEBHOOK_IP_ALLOWLIST":     "${DIGIO_WEBHOOK_IP_ALLOWLIST:-13.126.198.236,52.66.66.81}",
			"DIGIO_DIGILOCKER_TEMPLATE_NAME": "VIHI_DIGILOCKERAADHAAR",
			"DIGIO_LIVENESS_MIN_SCORE":       "75",

			"AI_SERVICE_URL":                              urlAI,
			"AI_SERVICE_TIMEOUT":                          "10s",
			"USER_SERVICE_URL":                            urlUser,
			"USER_SERVICE_TIMEOUT":                        "5s",
			"VIHI_LIVENESS_MIN_SCORE":                     "0.80",
			"FACE_MATCH_MIN_SIMILARITY":                   "90",
			"VERIFICATION_CONSENT_VERSION":                "identity-verification-v1",
			"VERIFICATION_ENABLE_TEST_STATE_ENDPOINTS":    "false",
			"VERIFICATION_ENABLE_ADMIN_ENDPOINTS":         "false",
			"VERIFICATION_ADMIN_SERVICE_NAMES":            "vihi-admin-service,vihi-ops-service",
			"VERIFICATION_SELFIE_MAX_ATTEMPTS_PER_DAY":    "5",
			"SELFIE_FAILURE_COOLDOWN_THRESHOLD":           "3",
			"SELFIE_FAILURE_COOLDOWN_DURATION":            "30m",
			"VERIFICATION_SELFIE_PHOTO_MAX_BYTES":         "8388608",
			"VERIFICATION_SELFIE_VIDEO_MAX_BYTES":         "52428800",
			"VERIFICATION_SELFIE_VIDEO_MIN_DURATION":      "2s",
			"VERIFICATION_SELFIE_VIDEO_MAX_DURATION":      "12s",
			"VERIFICATION_SELFIE_ARTIFACT_RETENTION":      "4320h",
			"VERIFICATION_DIGIO_ARTIFACT_RETENTION":       "2160h",
			"VERIFICATION_ARTIFACT_RETENTION_JOB_ENABLED": "false",
			"VERIFICATION_ARTIFACT_RETENTION_DRY_RUN":     "true",
			"VERIFICATION_ARTIFACT_RETENTION_INTERVAL":    "24h",
			"VERIFICATION_ARTIFACT_RETENTION_BATCH_SIZE":  "100",
			"VERIFICATION_ATTEMPT_TTL":                    "30m",
		}),
	},
	{
		Name:  "ai-service",
		Stage: stageApp,
		Dir:   "/opt/ai-service",
		Cmd:   []string{"/opt/venv/ai/bin/python", "-m", "app.main"},
		Env: merge(db("vihi_ai_db"), redis("ai-service"), nats(), map[string]string{
			"SERVICE_NAME":             "vihi-ai-service",
			"SERVER_HOST":              "0.0.0.0",
			"SERVER_PORT":              "8013",
			"SERVER_ENABLE_REFLECTION": "true",
			"DB_MAX_OPEN_CONNS":        "${DB_MAX_OPEN_CONNS:-3}",
			// 0, not 1: ai-service uses asyncpg, whose create_pool() opens
			// min_size connections EAGERLY during startup. At 1 this env var
			// overrode the service's own lazy default and made every container
			// boot dial Postgres -- including boots caused by bots hitting the
			// static marketing site -- waking the database for ~20 minutes
			// before anyone had asked this service for anything.
			// Measured: boot 00:55:36, ai-service "Initializing" 00:56:18,
			// Neon start_compute 00:56:34, "initialized" 00:56:38 -- the 20s
			// gap was this service waiting for the database to wake up.
			// See LAZY_DB_PLAN.md.
			"DB_MIN_OPEN_CONNS":        "0",
			"DATABASE_URL":             databaseURL("vihi_ai_db"),
			"PYTHONUNBUFFERED":         "1",

			"S3_USE_PATH_STYLE":        "true",
			"S3_UPLOAD_EXPIRY_SECONDS": "900",
			"S3_MULTIPART_SIZE":        "104857600",

			"NATS_SUBJECT_AI_EVENTS": "vihi.ai.analysis.events.v1",
			"NATS_SUBJECT_AI_DLQ":    "vihi.ai.analysis.dlq.v1",

			"MAX_VIDEO_SIZE":                           "104857600",
			"AI_INLINE_PREVIEW_MAX_BYTES":              "20971520",
			"AI_INLINE_ANALYSIS_MAX_IN_FLIGHT_PER_POD": "12",
			"AI_ARCHIVE_UPLOAD_TIMEOUT_SECONDS":        "30",
		}),
	},
	{
		Name:  "ai-worker",
		Stage: stageApp,
		Dir:   "/opt/ai-service",
		Cmd:   []string{"/opt/venv/ai/bin/python", "-m", "app.worker"},
		Env: merge(db("vihi_ai_db"), nats(), map[string]string{
			"SERVICE_NAME":     "vihi-ai-worker",
			"NATS_DURABLE":     "vihi-ai-worker",
			"DATABASE_URL":     databaseURL("vihi_ai_db"),
			"PYTHONUNBUFFERED": "1",

			"NATS_SUBJECT_AI_EVENTS": "vihi.ai.analysis.events.v1",
			"NATS_SUBJECT_AI_DLQ":    "vihi.ai.analysis.dlq.v1",

			"GEMINI_MODEL":                         "${GEMINI_MODEL:-gemini-2.5-flash}",
			"FACE_MATCH_PROVIDER":                  "aws_rekognition",
			"AWS_REKOGNITION_REGION":               "${AWS_REKOGNITION_REGION:-ap-south-1}",
			"FACE_MATCH_MIN_SIMILARITY":            "90",
			"FACE_MATCH_MIN_FACE_CONFIDENCE":       "95",
			"FACE_MATCH_QUALITY_FILTER":            "AUTO",
			"WORKER_CONCURRENCY":                   "${WORKER_CONCURRENCY:-2}",
			"WORKER_ACK_PROGRESS_INTERVAL_SECONDS": "10",
			"S3_USE_PATH_STYLE":                    "true",
		}),
	},
	{
		Name:  "feed-ml",
		Stage: stageApp,
		Dir:   "/opt/feed-ml",
		Cmd:   []string{"/opt/venv/feed-ml/bin/python", "-m", "app.main", "serve"},
		Env: merge(db("vihi_feed_ml_db"), nats(), map[string]string{
			"SERVICE_NAME":      "vihi-feed-ml",
			"SERVICE_HOST":      "0.0.0.0",
			"SERVICE_PORT":      "50051",
			"ENABLE_REFLECTION": "true",
			"LOG_LEVEL":         "INFO",
			"PYTHONUNBUFFERED":  "1",
			"DB_ECHO":           "false",
			"DB_POOL_SIZE":      "${FEED_ML_DB_POOL_SIZE:-3}",
			"DB_MAX_OVERFLOW":   "${FEED_ML_DB_MAX_OVERFLOW:-2}",

			"NATS_DURABLE_PREFIX":        "feed-ml",
			"NATS_PULL_WAIT_SECONDS":     "5",
			"NATS_ACK_WAIT_SECONDS":      "30",
			"NATS_MAX_DELIVERY_ATTEMPTS": "5",
			"NATS_RETRY_DELAY_SECONDS":   "5",
			"ENABLE_CONSUMERS":           "true",

			"CONNECT_TIMEOUT_MS":                         "4000",
			"CANDIDATE_POOL_SIZE":                        "500",
			"FINAL_RECOMMENDATIONS":                      "50",
			"FEED_ML_ADMIN_PORT":                         "9090",
			"FEED_ML_MAX_IN_FLIGHT":                      "200",
			"FEED_ML_DEPENDENCY_CHECK_INTERVAL_SECONDS":  "10",
			"FEED_ML_READY_STALE_AFTER_SECONDS":          "45",
			"MODEL_VERSION":                              "phase7-v1",
			"INTERACTION_CONSUMER_BATCH_SIZE":            "50",
			"CONTENT_CONSUMER_BATCH_SIZE":                "20",
			"USER_CONSUMER_BATCH_SIZE":                   "20",
			"EMBEDDING_JOB_BATCH_SIZE":                   "32",
			"ENABLE_BACKGROUND_JOBS":                     "true",
			"ENABLE_EMBEDDING_WORKER":                    "true",
			"RECOMPUTE_CANDIDATE_STATS_INTERVAL_SECONDS": "3600",
			"INCREMENTAL_BOOTSTRAP_INTERVAL_SECONDS":     "1800",
			"INTEGRITY_SWEEP_INTERVAL_SECONDS":           "86400",
			"METRICS_REFRESH_INTERVAL_SECONDS":           "30",

			"CONTENT_SERVICE_URL": urlContent,
			"USER_SERVICE_URL":    urlUser,
		}),
	},
	{
		Name:  "comms-service",
		Stage: stageApp,
		Dir:   "/opt/comms-service",
		Cmd:   []string{"node", "dist/index.js"},
		Env: merge(nats(), map[string]string{
			"NODE_ENV":       "production",
			"NATS_CLIENT_ID": "vihi-comms-service",
			"NATS_DURABLE":   "comms-service-group",

			"NATS_SUBJECT_EMAIL":        "vihi.notification.email.commands.v1",
			"NATS_SUBJECT_SMS":          "vihi.notification.sms.commands.v1",
			"NATS_SUBJECT_EMAIL_DLQ":    "vihi.notification.email.commands.dlq.v1",
			"NATS_SUBJECT_SMS_DLQ":      "vihi.notification.sms.commands.dlq.v1",
			"NATS_MAX_DELIVER_ATTEMPTS": "5",
			"NATS_NOTIFICATIONS_TOPIC":  "vihi.notification.push.commands.v1",
			"NATS_CONNECTION_TIMEOUT":   "3000",
			"NATS_REQUEST_TIMEOUT":      "30000",
			"NATS_SESSION_TIMEOUT":      "30000",
			"NATS_HEARTBEAT_INTERVAL":   "3000",

			"SMTP_HOST":     "${SMTP_HOST:-smtp.neosenth.com}",
			"SMTP_PORT":     "${SMTP_PORT:-2525}",
			"SMTP_SECURE":   "${SMTP_SECURE:-false}",
			"SMTP_FROM":     "${SMTP_FROM:-noreply@neosenth.com}",
			"SMTP_USER":     "${SMTP_USERNAME}",
			"SMTP_PASSWORD": "${SMTP_PASSWORD}",

			"TWO_FACTOR_BASE_URL":   "https://2factor.in/API/V1",
			"TWO_FACTOR_R1_URL":     "https://2factor.in/API/R1/",
			"TWO_FACTOR_SMS_MODULE": "TRANS_SMS",
			"TWO_FACTOR_SENDER_ID":  "NEOSNT",
			"TWO_FACTOR_PEID":       "1201176501431605595",
			"TWO_FACTOR_CTID":       "1207177740894917588",
		}),
		Optional: true,
	},
	{
		Name:  "vihi-web",
		Stage: stageApp,
		Dir:   "/opt/vihi-web",
		Cmd:   []string{"node", "server.js"},
		Env: merge(db("vihi_web_db"), map[string]string{
			"NODE_ENV":          "production",
			"PORT":              "8090",
			"HOSTNAME":          "0.0.0.0",
			"DB_MAX_OPEN_CONNS": "3",
			"RATE_LIMIT_MAX":    "${WEB_RATE_LIMIT_MAX:-5}",
			"RATE_LIMIT_WINDOW": "${WEB_RATE_LIMIT_WINDOW:-3600}",
			"SMTP_USER":         "${SMTP_USERNAME}",
			"SMTP_PASS":         "${SMTP_PASSWORD}",
		}),
		Optional: true,
	},

	// ----------------------------------------------------------------- edge
	{
		Name:              "caddy",
		Stage:             stageEdge,
		Dir:               "/etc/caddy",
		Cmd:               []string{"/usr/local/bin/caddy", "run", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"},
		KeepContainerPort: true,
		Env: map[string]string{
			"PORT":            "${PORT:-8080}",
			"XDG_DATA_HOME":   "/tmp/caddy",
			"XDG_CONFIG_HOME": "/tmp/caddy",
		},
	},
}
