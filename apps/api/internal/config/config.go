package config

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	SMTPAddress, SMTPFrom, SMTPUser, SMTPPassword                              string
	SMTPImplicitTLS                                                            bool
	OperationLogDir                                                            string
	LogRetentionDays, BehaviorRetentionDays, LogMaxMB, LogFileMB, LogQueueSize int
	ZibalProductionMerchantID                                                  string
	TorobPayClientID, TorobPayClientSecret, TorobPayUsername, TorobPayPassword string
	TorobPayLocalSimulation                                                    bool
	MigrationsDirectory                                                        string
	MigrationDatabaseURL                                                       string
	PaymentGatewayKey                                                          string
	PaymentPublicBaseURL                                                       string
	MatomoUpstreamURL                                                          string
	StorefrontPublicBaseURL                                                    string
	StorefrontVitrineMainHosts                                                 string
	StorefrontVitrineBaseDomain                                                string
	CORSAllowedOrigins                                                         string
	NeshanWebKey                                                               string
	NeshanServiceKey                                                           string
	AddressMapDailyLimit                                                       int
	CacheHomeTTL, CacheProductTTL, CacheListingTTL, CacheSuggestionsTTL        time.Duration
	RedisURL                                                                   string
	PublicCacheEnabled                                                         bool
	CacheWarmupEnabled                                                         bool
	CampaignPreview                                                            bool
	CampaignPreviewLogDir                                                      string

	DatabaseURL       string
	WebRoot           string
	WebSurface        string
	Address           string
	Environment       string
	ReviewDatabaseURL string
	SMSIRAPIKey       string
	SMSIRTemplateID   int32
	SMSIROTPParameter string
}

func (c Config) HasSMSIROTP() bool {
	return c.SMSIRAPIKey != "" && c.SMSIRTemplateID > 0
}

func Load() Config {
	logDir := os.Getenv("OPERATION_LOG_DIR")
	if logDir == "" {
		if base, err := os.UserCacheDir(); err == nil {
			logDir = filepath.Join(base, "Cherriva", "operation-logs")
		}
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	address := net.JoinHostPort(os.Getenv("BIND_HOST"), port)

	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "local"
	}
	templateID, err := strconv.ParseUint(strings.TrimSpace(os.Getenv("SMS_IR_TEMPLATE_ID")), 10, 31)
	if err != nil {
		templateID = 0
	}
	dailyLimit, _ := strconv.Atoi(os.Getenv("ADDRESS_MAP_DAILY_LIMIT"))
	if dailyLimit < 1 || dailyLimit > 100000 {
		dailyLimit = 1000
	}
	return Config{
		SMTPAddress:                 strings.TrimSpace(os.Getenv("SMTP_ADDRESS")),
		SMTPFrom:                    strings.TrimSpace(os.Getenv("SMTP_FROM")),
		SMTPUser:                    strings.TrimSpace(os.Getenv("SMTP_USER")),
		SMTPPassword:                os.Getenv("SMTP_PASSWORD"),
		SMTPImplicitTLS:             os.Getenv("SMTP_IMPLICIT_TLS") == "true",
		OperationLogDir:             logDir,
		LogRetentionDays:            logNumber("LOG_RETENTION_DAYS", 7, 3650),
		BehaviorRetentionDays:       logNumber("LOG_BEHAVIOR_RETENTION_DAYS", 30, 3650),
		LogMaxMB:                    logNumber("LOG_MAX_MB", 500, 100000),
		LogFileMB:                   logNumber("LOG_FILE_MB", 8, 1000),
		LogQueueSize:                logNumber("LOG_QUEUE_SIZE", 1024, 65536),
		PaymentPublicBaseURL:        os.Getenv("PAYMENT_PUBLIC_BASE_URL"),
		MatomoUpstreamURL:           strings.TrimSpace(os.Getenv("MATOMO_UPSTREAM_URL")),
		StorefrontPublicBaseURL:     os.Getenv("STOREFRONT_PUBLIC_BASE_URL"),
		StorefrontVitrineMainHosts:  os.Getenv("STOREFRONT_VITRINE_MAIN_HOSTS"),
		StorefrontVitrineBaseDomain: os.Getenv("STOREFRONT_VITRINE_BASE_DOMAIN"),
		CORSAllowedOrigins:          os.Getenv("CORS_ALLOWED_ORIGINS"),
		PaymentGatewayKey:           os.Getenv("PAYMENT_GATEWAY_ENCRYPTION_KEY"),
		ZibalProductionMerchantID:   strings.TrimSpace(os.Getenv("ZIBAL_PRODUCTION_MERCHANT_ID")),
		TorobPayClientID:            os.Getenv("TOROBPAY_CLIENT_ID"),
		TorobPayClientSecret:        os.Getenv("TOROBPAY_CLIENT_SECRET"),
		TorobPayUsername:            os.Getenv("TOROBPAY_USERNAME"),
		TorobPayPassword:            os.Getenv("TOROBPAY_API_PASSWORD"),
		TorobPayLocalSimulation:     os.Getenv("TOROBPAY_ENABLE_LOCAL_SIMULATION") == "true",
		MigrationsDirectory:         os.Getenv("MIGRATIONS_DIRECTORY"),
		MigrationDatabaseURL:        os.Getenv("MIGRATION_DATABASE_URL"),
		NeshanWebKey:                os.Getenv("NESHAN_WEB_KEY"),
		NeshanServiceKey:            os.Getenv("NESHAN_SERVICE_KEY"),
		AddressMapDailyLimit:        dailyLimit,
		CacheHomeTTL:                cacheTTL("CACHE_HOME_TTL_SECONDS", 300),
		CacheProductTTL:             cacheTTL("CACHE_PRODUCT_TTL_SECONDS", 600),
		CacheListingTTL:             cacheTTL("CACHE_LISTING_TTL_SECONDS", 60),
		CacheSuggestionsTTL:         cacheTTL("CACHE_SUGGESTIONS_TTL_SECONDS", 30),
		RedisURL:                    os.Getenv("REDIS_URL"),
		PublicCacheEnabled:          os.Getenv("PUBLIC_CACHE_ENABLED") == "true",
		CacheWarmupEnabled:          os.Getenv("CACHE_WARMUP_ENABLED") != "false",
		CampaignPreview:             os.Getenv("CHERRIVA_CAMPAIGN_PREVIEW") == "true",
		CampaignPreviewLogDir:       os.Getenv("CHERRIVA_CAMPAIGN_PREVIEW_LOG_DIR"),
		DatabaseURL:                 os.Getenv("DATABASE_URL"),
		WebRoot:                     os.Getenv("WEB_ROOT"),
		WebSurface:                  os.Getenv("WEB_SURFACE"),
		Address:                     address,
		Environment:                 env,
		ReviewDatabaseURL:           os.Getenv("REVIEW_DATABASE_URL"),
		SMSIRAPIKey:                 strings.TrimSpace(os.Getenv("SMS_IR_API_KEY")),
		SMSIRTemplateID:             int32(templateID),
		SMSIROTPParameter:           strings.TrimSpace(os.Getenv("SMS_IR_OTP_PARAMETER")),
	}
}

func cacheTTL(key string, maximum int) time.Duration {
	n, e := strconv.Atoi(os.Getenv(key))
	if e != nil || n < 1 || n > maximum {
		n = maximum
	}
	return time.Duration(n) * time.Second
}

func logNumber(key string, fallback, maximum int) int {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil || n < 1 || n > maximum {
		return fallback
	}
	return n
}
