package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/onasunnymorning/domain-os/cmd/api/ry-admin/config"
	"github.com/onasunnymorning/domain-os/internal/application/interfaces"
	"github.com/onasunnymorning/domain-os/internal/application/registrarcatalogue"
	appservices "github.com/onasunnymorning/domain-os/internal/application/services"
	"github.com/onasunnymorning/domain-os/internal/askg"
	anthropicprovider "github.com/onasunnymorning/domain-os/internal/askg/provider/anthropic"
	"github.com/onasunnymorning/domain-os/internal/buildinfo"
	sharedconfig "github.com/onasunnymorning/domain-os/internal/config"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/db/postgres"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/epp/lockout"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/epp/sessionstore"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/passwordhash"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/ratelimit"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/reference"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/secrets"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/snowflakeidgenerator"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/storage"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/temporal"
	"github.com/onasunnymorning/domain-os/internal/infrastructure/tmch"
	"github.com/onasunnymorning/domain-os/internal/interface/rest"
	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"go.uber.org/zap"

	"os"

	"github.com/apex/gateway"
	"github.com/gin-contrib/cors"
	ginzap "github.com/gin-contrib/zap"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	ginprometheus "github.com/zsais/go-gin-prometheus"

	docs "github.com/onasunnymorning/domain-os/docs" // Import docs pkg to be able to access docs.json https://github.com/swaggo/swag/issues/830#issuecomment-725587162
	swaggerFiles "github.com/swaggo/files"           // swagger embed files
	ginSwagger "github.com/swaggo/gin-swagger"       // gin-swagger middleware

	// NeW Relic APM
	"github.com/newrelic/go-agent/v3/newrelic"
)

const (
	APP_NAME = entities.AppAdminAPI
)

var (
	JWT_TOKEN = os.Getenv("ADMIN_TOKEN")
)

// inLambda returns true if the code is running in AWS Lambda
// adminCORSConfig is the CORS policy for a browser UI on another origin.
// AllowHeaders must name every request header the UI sends, or the browser
// refuses the preflight: If-None-Match (create-only saves) and If-Match
// (version-checked saves) are what the EPP policy and family editors use.
func adminCORSConfig(allowedOrigins string) cors.Config {
	return cors.Config{
		AllowOrigins:     strings.Split(allowedOrigins, ","),
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Tenant-ID", "If-None-Match", "If-Match"},
		ExposeHeaders:    []string{"Content-Length", "Content-Disposition", rest.SyntheticSeedHeader},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}
}

func inLambda() bool {
	if lambdaTaskRoot := os.Getenv("LAMBDA_TASK_ROOT"); lambdaTaskRoot != "" {
		return true
	}
	return false
}

// setSwaggerInfo sets the swagger API documentation variables based on the environment variables. These are used to generate the swagger documentation, such as version, address, host, etc.
func setSwaggerInfo(cfg *config.AdminApiConfig) {
	docs.SwaggerInfo.Version = fmt.Sprintf("%s+%s", buildinfo.Version, buildinfo.GitSHA)
	docs.SwaggerInfo.Host = fmt.Sprintf("%s:%s", cfg.ApiHost, cfg.ApiPort)
	docs.SwaggerInfo.Title = cfg.ApiName
}

// runningInDocker returns true if the code is running in a Docker container. We determine this by looking for the /.dockerenv file
func runningInDocker() bool {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	return false
}

// initNewRelicAPM initializes New Relic APM
func initNewRelicAPM() (*newrelic.Application, error) {
	return newrelic.NewApplication(
		newrelic.ConfigAppName(APP_NAME),
		newrelic.ConfigLicense(os.Getenv("NEW_RELIC_LICENSE_KEY")),
		newrelic.ConfigAppLogForwardingEnabled(true),
	)

}

// initPrometheusMetrics initializes Prometheus metrics middleware
func initPrometheusMetrics(r *gin.Engine) {
	p := ginprometheus.NewPrometheus("gin")
	p.Use(r) // Attach it to the Gin router
}

// TokenAuthMiddleware checks for the constant JWT token in the Authorization header
func TokenAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")

		// Check if the Authorization header is present and properly formatted
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Authorization header missing or malformed"})
			return
		}

		// Extract the token from the header
		token := strings.TrimPrefix(authHeader, "Bearer ")

		// Compare the token with the constant JWT token
		if token != JWT_TOKEN {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			return
		}

		// Token is valid; proceed to the next handler
		c.Next()
	}
}

// @title Domain OS Admin API
// @license.name Geoffrey De Prins All rights reserved
func main() {
	// create a new logger
	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("Failed to create logger: %s", err)
	}

	// Load the APP configuration and log it
	cfg := config.LoadConfig(buildinfo.GitSHA)
	logger.Info("Starting Admin API with following config", zap.Any("config", cfg))
	logger.Info("Build info", zap.String("version", buildinfo.Version), zap.String("git_sha", buildinfo.GitSHA))

	// init-registrars makes the reserved registrars exist; it starts no
	// workflow and reaches no network (ADR 0028).
	if len(os.Args) > 1 && os.Args[1] == "init-registrars" {
		runInitRegistrars(cfg, logger)
		return
	}

	// prune-registrars is the one-off clean-up of a database the old first
	// sync filled: a dry run unless --apply is given.
	if len(os.Args) > 1 && os.Args[1] == "prune-registrars" {
		runPruneRegistrars(logger, os.Args[2:])
		return
	}

	// Check for migrate command: the deployed path that changes the schema.
	// Runs as a one-off task before services roll; exits non-zero on failure.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrate(logger); err != nil {
			logger.Error("migrate: failed", zap.Error(err))
			_ = logger.Sync()
			os.Exit(1)
		}
		return
	}

	// Both the API and the seed mint and show ROIDs, so neither starts
	// without the registry's repository ID (ADR 0017). init-registrars, prune-registrars and
	// migrate do neither and do not need it.
	repositoryID, err := sharedconfig.LoadRepositoryID()
	if err != nil {
		logger.Fatal("Refusing to start", zap.Error(err))
	}
	logger.Info("ROID repository ID", zap.String("repository_id", repositoryID.String()))

	// Check for seed command. Unlike init-registrars, this reaches no network:
	// it is the local-development path and must work fully offline.
	if len(os.Args) > 1 && os.Args[1] == "seed" {
		runSeed(cfg, repositoryID, logger)
		return
	}

	// Try and determine the runtime environment
	if !runningInDocker() {
		if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
			logger.Info("Detected we are Running in Kubernetes")
		} else {
			logger.Warn("Could not determine runtime environment")
		}
	} else {
		logger.Info("Detected we are running in Docker")
	}

	// Initialize New Relic APM if enabled
	var nrApp *newrelic.Application
	if cfg.NewRelicEnabled {
		logger.Info("Initializing New Relic APM - remove/setFalse environment variable 'NEW_RELIC_ENABED' to disable")
		nrApp, err = initNewRelicAPM()
		if err != nil {
			logger.Error("Failed to initialize New Relic APM", zap.Error(err))
			nrApp = nil
		}
		defer func() {
			if nrApp != nil {
				nrApp.Shutdown(0)
			}
		}()
	}

	// Initialize variables for the Swagger API documentation
	setSwaggerInfo(cfg)

	// Set up the GORM DB connection: DATABASE_URL (one connection string,
	// e.g. from Neon) when set, the DB_* variables otherwise.
	dbCfg, err := sharedconfig.LoadDatabase()
	if err != nil {
		logger.Panic("Database configuration is invalid", zap.Error(err))
	}
	dbCfg.AutoMigrate = cfg.AutoMigrate
	if dbCfg.URL != "" {
		logger.Info("Connecting to database using DATABASE_URL")
	} else {
		logger.Info("Connecting to database using individual DB_* env vars")
	}
	gormDB, err := postgres.NewConnection(postgres.Config(dbCfg))
	if err != nil {
		logger.Panic("Failed to connect to the database", zap.Error(err))
	}

	// Refuse to serve on a schema older than this build. With AUTO_MIGRATE=true
	// the connection above has just migrated and recorded the version, so this
	// passes; in deployed environments the migrate step must have run first.
	schemaLog := func(format string, args ...any) { logger.Info(fmt.Sprintf(format, args...)) }
	if err := postgres.EnforceSchemaGuard(gormDB, buildinfo.Version, postgres.SchemaGuardModeFromEnv(), schemaLog); err != nil {
		// Fatal syncs the logger and exits 1, matching the other startup
		// failures in this function.
		logger.Fatal("Refusing to start: schema guard", zap.Error(err))
	}
	if err := postgres.CheckRepositoryID(context.Background(), gormDB, repositoryID); err != nil {
		logger.Fatal("Refusing to start: ROID repository ID", zap.Error(err))
	}

	// Set up EventPublisher (PostgreSQL outbox)
	eventPublisher := postgres.NewPostgresEventPublisher(gormDB, logger, cfg.LogEvents)

	// SET UP SERVICES
	// Roid
	if err := fixSnowflakeNode(); err != nil {
		logger.Fatal("Refusing to start: snowflake node", zap.Error(err))
	}
	idGenerator, err := snowflakeidgenerator.NewIDGenerator()
	if err != nil {
		logger.Panic("Failed to create ID Generator", zap.Error(err))
	}
	roidService := appservices.NewRoidService(idGenerator, repositoryID)
	log.Printf("Snowflake node %d (%s)", roidService.ListNode(), snowflakeNodeSource())
	// Registry Operators
	registryOperatorRepo := postgres.NewGORMRegistryOperatorRepository(gormDB)
	registryOperatorService := appservices.NewRegistryOperatorService(registryOperatorRepo)
	// TLDs
	tldRepo := postgres.NewGormTLDRepo(gormDB)
	dnsRecRepo := postgres.NewGormDNSRecordRepository(gormDB)
	// tldService is created below after registrar deps are initialized
	// Phases
	phaseRepo := postgres.NewGormPhaseRepository(gormDB)
	lifecyclePolicyRepo := postgres.NewLifecyclePolicyRepository(gormDB)
	launchApplicationRepo := postgres.NewLaunchApplicationRepository(gormDB, repositoryID)
	phaseService := appservices.NewPhaseService(phaseRepo, tldRepo, lifecyclePolicyRepo, launchApplicationRepo, eventPublisher).
		SerializePlanWrites(postgres.NewTransactor(gormDB), tldRepo)
	// Fees
	feeRepo := postgres.NewFeeRepository(gormDB)
	feeService := appservices.NewFeeService(phaseRepo, feeRepo)
	// Prices
	priceRepo := postgres.NewGormPriceRepository(gormDB)
	priceService := appservices.NewPriceService(phaseRepo, priceRepo)
	// Premium Lists
	premiumListRepo := postgres.NewGORMPremiumListRepository(gormDB)
	premiumListService := appservices.NewPremiumListService(premiumListRepo)
	// Premium Labels
	premiumLabelRepo := postgres.NewGORMPremiumLabelRepository(gormDB)
	premiumLabelService := appservices.NewPremiumLabelService(premiumLabelRepo)
	// NNDNs
	nndnRepo := postgres.NewGormNNDNRepository(gormDB)
	nndnService := appservices.NewNNDNService(nndnRepo)
	// FX
	fxRepo := postgres.NewFXRepository(gormDB)
	fxService := appservices.NewFXService(fxRepo)
	// TMCH data (ADR 0024 §4): the feed from the environment (INV-17); the
	// admin API reports freshness, serves it as metrics, and refreshes on
	// request. Without credentials the feed is unconfigured and a refresh
	// is refused.
	tmchCfg, err := sharedconfig.LoadTMCH()
	if err != nil {
		logger.Warn("TMCH configuration", zap.Error(err))
	}
	tmchService := appservices.NewTMCHService(postgres.NewTMCHRepository(gormDB), tmch.NewFeed(tmch.Config{
		CertificatesURL: tmchCfg.CertificatesURL, CRLURL: tmchCfg.CRLURL, SMDRLURL: tmchCfg.SMDRLURL, DNLURL: tmchCfg.DNLURL,
		Username: tmchCfg.Username, Password: tmchCfg.Password,
	}, nil), "domain-os/api")
	prometheus.MustRegister(rest.NewTMCHCollector(tmchService))
	// Ecosystem reference data (ADR 0027): the sources from the environment
	// (INV-17). The admin API answers lookups from what the worker stored
	// and refreshes on request; it is also where an administrator uploads
	// the one source that is not fetched, the 2026 round applications.
	referenceCfg, err := sharedconfig.LoadReference()
	if err != nil {
		logger.Warn("Reference data configuration", zap.Error(err))
	}
	referenceSources := reference.NewSources(reference.Config{
		GTLDsURL: referenceCfg.GTLDsURL, RootTLDsURL: referenceCfg.RootTLDsURL, RDAPBootstrapURL: referenceCfg.RDAPBootstrapURL, RootRDAPURL: referenceCfg.RootRDAPURL,
		PublicSuffixListURL: referenceCfg.PublicSuffixListURL,
		RegistrarsURL:       referenceCfg.IANARegistrarsURL, Spec5URL: referenceCfg.ICANNSpec5URL,
		AccreditedRegistrarsURL: referenceCfg.ICANNRegistrarsURL,
	}, nil)
	referenceService := appservices.NewReferenceService(postgres.NewReferenceRepository(gormDB), referenceSources,
		appservices.WithGTLDApplicationsParser(reference.ParseGTLDApplicationsCSV),
		// A registrar lookup is asked for here and made by the worker
		// (ADR 0027): the API never asks a third party itself.
		appservices.WithRegistrarLookupStarter(rest.NewRegistrarLookupStarter(temporal.NewClientConfigFromEnv(temporal.QueueScheduled))))
	// Sync: the IANA registrar list and the Spec 5 labels are fetched by
	// the same bounded fetcher as the other reference sources.
	spec5Repo := postgres.NewSpec5Repository(gormDB)
	iregistrarRepo := postgres.NewIANARegistrarRepository(gormDB)
	syncService := appservices.NewSyncService(fxRepo)
	// Spec5
	spec5Service := appservices.NewSpec5Service(spec5Repo)
	// IANA Registrars
	ianaRegistrarService := appservices.NewIANARegistrarService(iregistrarRepo)
	// Registrars
	registrarRepo := postgres.NewGormRegistrarRepository(gormDB)
	// Registrars that are not connected (ADR 0028, decision 5): the rules
	// that bound their auto-renewal, and where they stand as metrics.
	unconnectedRepo := postgres.NewUnconnectedRegistrarRepository(gormDB)
	registrarService := appservices.NewRegistrarService(registrarRepo, eventPublisher,
		appservices.WithRegistrarDirectory(iregistrarRepo), appservices.WithAutoRenewHolds(unconnectedRepo))
	// Accreditations
	accreditationRepo := postgres.NewAccreditationRepository(gormDB)
	accreditationService := appservices.NewAccreditationService(accreditationRepo, registrarRepo, tldRepo, eventPublisher)
	// Now create TLDService with operator registrar auto-provisioning deps
	tldService := appservices.NewTLDService(tldRepo, dnsRecRepo,
		appservices.WithOperatorRegistrarDeps(registrarRepo, accreditationRepo, registryOperatorRepo, eventPublisher),
	)
	// Contacts
	contactRepo := postgres.NewContactRepository(gormDB, repositoryID)
	contactService := appservices.NewContactService(contactRepo, *roidService, eventPublisher)
	// Hosts
	hostRepo := postgres.NewGormHostRepository(gormDB, repositoryID)
	hostAddressRepo := postgres.NewGormHostAddressRepository(gormDB)
	hostService := appservices.NewHostService(hostRepo, hostAddressRepo, roidService, eventPublisher)
	// Domains
	domainRepo := postgres.NewDomainRepository(gormDB, repositoryID)
	domainService := appservices.NewDomainService(domainRepo, hostRepo, *roidService, nndnRepo, tldRepo, phaseRepo, premiumLabelRepo, fxRepo, registrarRepo, eventPublisher, postgres.NewTransactor(gormDB))
	// Sunrise settles first (ADR 0026): registrations and allocations ask
	// whether a sunrise still has an application to decide.
	domainService.SetSunriseApplications(launchApplicationRepo)

	// Domain Tombstones — archival records for purged domains
	tombstoneRepo := postgres.NewGormTombstoneRepository(gormDB)
	tombstoneService := appservices.NewTombstoneService(tombstoneRepo)
	domainService.SetTombstoneRepo(tombstoneRepo)
	domainService.SetUnconnectedRegistrarRepo(unconnectedRepo)
	unconnectedService := appservices.NewUnconnectedRegistrarService(unconnectedRepo, postgres.NewTransactor(gormDB), eventPublisher, "domain-os/api")
	prometheus.MustRegister(rest.NewUnconnectedRegistrarCollector(unconnectedService))

	// Portfolio analytics: read-only counts over domains and tombstones
	portfolioAnalyticsService := appservices.NewPortfolioAnalyticsService(postgres.NewPortfolioAnalyticsRepository(gormDB))

	// Zone Slaving — SOA serial drift monitoring for zone migrations
	serialDriftRepo := postgres.NewSerialDriftRepository(gormDB)
	zoneSlavingService := appservices.NewZoneSlavingService(serialDriftRepo)

	// Event Search — unified search across hot (PG) and warm (S3) tiers
	eventRepo := postgres.NewPostgresEventRepository(gormDB)
	var archiveReader *storage.EventArchiveReader
	s3Client, s3Err := storage.NewEventLogsS3Client()
	if s3Err != nil {
		logger.Warn("S3 not configured — warm-tier event search disabled",
			zap.Error(s3Err))
	} else {
		archiveReader = storage.NewEventArchiveReader(s3Client)
	}
	eventSearchService := appservices.NewEventSearchService(eventRepo, archiveReader, 0)

	// Whois
	whoisService := appservices.NewWhoisService(domainRepo, registrarRepo)

	// Dnssec
	dnssecService := appservices.NewDnssecService()

	// Create Gin Engine/Router
	// r := gin.Default()
	// Create a new Gin router without any default middleware.
	r := gin.New()
	// Use ginzap middleware to log requests with Zap, skipping the /ping endpoint to reduce log noise
	r.Use(ginzap.GinzapWithConfig(logger, &ginzap.Config{
		TimeFormat: time.RFC3339,
		UTC:        true,
		SkipPaths:  []string{"/ping"},
	}))

	// Keep multipart memory small so large uploads spill to disk
	r.MaxMultipartMemory = 8 << 20 // 8 MiB

	// Use ginzap recovery middleware to catch panics and log with Zap
	r.Use(ginzap.RecoveryWithZap(logger, true))

	// Configure CORS middleware from CORS_ALLOWED_ORIGINS env var (comma-separated).
	allowedOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	if allowedOrigins == "" {
		allowedOrigins = "http://localhost:3000"
	}
	// ExposeHeaders: Content-Disposition and the seed let a cross-origin UI
	// name and reproduce a synthetic deposit download (POST /escrow/synthetic).
	r.Use(cors.New(adminCORSConfig(allowedOrigins)))

	// Attach context propagation middleware
	r.Use(rest.ContextMiddleware())

	// Attach the Prometheus Middleware
	if cfg.PrometheusEnabled {
		initPrometheusMetrics(r)
	}

	// Determine the authentication middleware (Hybrid: Auth0 + Legacy Token)
	logger.Info("Initializing Hybrid authentication",
		zap.Bool("auth0_enabled", cfg.Auth0Enabled),
		zap.String("auth0_domain", cfg.Auth0Domain))

	auth0Middleware := rest.Auth0Middleware(cfg.Auth0Domain, cfg.Auth0Audience, JWT_TOKEN, cfg.Auth0Enabled)
	authMiddleware := func(c *gin.Context) {
		auth0Middleware(c)
		if !c.IsAborted() {
			rest.ContextPropagationMiddleware()(c)
		}
		c.Next()
	}

	rest.NewPingController(r)
	rest.NewRegistryOperatorController(r, registryOperatorService, authMiddleware)
	rest.NewTLDController(r, tldService, domainService, authMiddleware)
	rest.NewNNDNController(r, nndnService, authMiddleware)
	rest.NewSyncController(r, syncService, authMiddleware)
	rest.NewSpec5Controller(r, spec5Service, authMiddleware)
	rest.NewIANARegistrarController(r, ianaRegistrarService, authMiddleware)
	// The termination cases the reconcile job opens (ADR 0028). The job
	// runs on the worker; the API reads the cases and records where a
	// case's domains are to land.
	terminationCases := postgres.NewRegistrarReconcileRepository(gormDB)
	rest.NewRegistrarTerminationController(r,
		appservices.NewRegistrarReconcileService(referenceService, iregistrarRepo, terminationCases, postgres.NewTransactor(gormDB), eventPublisher, "domain-os/api"),
		appservices.NewRegistrarTerminationService(terminationCases, registrarRepo, registrarService, postgres.NewTransactor(gormDB), eventPublisher, "domain-os/api"),
		authMiddleware)
	rest.NewRegistrarController(r, registrarService, ianaRegistrarService, authMiddleware)
	rest.NewUnconnectedRegistrarController(r, unconnectedService, authMiddleware)
	// EPP credentials (ADR 0014): the EPP server reads what this writes.
	eppCredentialService := appservices.NewEPPCredentialService(
		postgres.NewEPPCredentialRepository(gormDB), registrarRepo, passwordhash.New(passwordhash.DefaultParams))
	rest.NewEPPCredentialsController(r, eppCredentialService, authMiddleware)
	// EPP sessions: the registry lives in the Redis the EPP servers share.
	// Without it the session endpoints answer 503; nothing else depends on it.
	eppRedis := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(cfg.RedisHost, cfg.RedisPort), Password: cfg.RedisPassword})
	eppSessionService := appservices.NewEPPSessionService(sessionstore.NewRedis(eppRedis), entities.EPPSessionCaps{}, 0, eventPublisher)
	rest.NewEPPSessionsController(r, eppSessionService, authMiddleware)
	rest.NewEPPLockoutsController(r, appservices.NewEPPLockoutService(lockout.NewRedis(eppRedis, lockout.DefaultPolicy), postgres.NewEPPCredentialRepository(gormDB), eventPublisher), authMiddleware)
	rest.NewEPPSuspensionsController(r, appservices.NewEPPSuspensionService(ratelimit.NewRedis(eppRedis), postgres.NewEPPCredentialRepository(gormDB), eventPublisher), authMiddleware)
	// EPP policies and registrar families (ADR 0019): the EPP servers reload
	// them within their credential refresh interval.
	// One repository for EPP policies and registrar families: their changes
	// take the same lock (ADR 0025).
	eppPolicyRepo := postgres.NewEPPPolicyRepository(gormDB)
	rest.NewEPPPoliciesController(r, appservices.NewEPPPolicyService(eppPolicyRepo, eppPolicyRepo, registrarRepo, postgres.NewEPPCreateOutcomeRepository(gormDB)), authMiddleware)
	// The catalogue of known registrar groups ships in the binary; what it
	// would change is offered as suggestions (ADR 0025).
	registrarFamilyCatalogue, err := registrarcatalogue.Load()
	if err != nil {
		logger.Fatal("Refusing to start: registrar family catalogue", zap.Error(err))
	}
	rest.NewRegistrarFamiliesController(r, appservices.NewRegistrarFamilyService(eppPolicyRepo, registrarRepo, registrarFamilyCatalogue), authMiddleware)
	// RDAP publication policies (ADR 0021): the RDAP servers reload them
	// within RDAP_POLICY_REFRESH_INTERVAL.
	rest.NewRDAPPublicationController(r, appservices.NewRDAPPublicationPolicyService(postgres.NewRDAPPublicationPolicyRepository(gormDB), tldRepo), authMiddleware)
	// RDAP access policies and networks (ADR 0022), reloaded the same way.
	rest.NewRDAPAccessController(r, appservices.NewRDAPAccessPolicyService(postgres.NewRDAPAccessPolicyRepository(gormDB)), authMiddleware)
	rest.NewContactController(r, contactService, authMiddleware)
	rest.NewHostController(r, hostService, appservices.NewHostNameService(postgres.NewHostNameUsageRepository(gormDB)), authMiddleware)
	rest.NewDomainController(r, domainService, authMiddleware)
	rest.NewTombstoneController(r, tombstoneService, authMiddleware)
	rest.NewAnalyticsController(r, portfolioAnalyticsService, authMiddleware)
	rest.NewEventController(r, domainService, authMiddleware)
	rest.NewEventSearchController(r, eventSearchService, authMiddleware)
	rest.NewPhaseController(r, phaseService, authMiddleware)
	rest.NewLaunchApplicationController(r, appservices.NewLaunchAllocationService(launchApplicationRepo, phaseRepo, tldRepo, contactRepo, hostRepo, domainService, postgres.NewTransactor(gormDB), eventPublisher), authMiddleware)
	// Lifecycle policies (ADR 0023): the named timing a phase follows.
	rest.NewLifecyclePoliciesController(r, appservices.NewLifecyclePolicyService(lifecyclePolicyRepo), authMiddleware)
	rest.NewFeeController(r, feeService, authMiddleware)
	rest.NewPriceController(r, priceService, authMiddleware)
	rest.NewAccreditationController(r, accreditationService, authMiddleware)
	rest.NewPremiumController(r, premiumListService, premiumLabelService, authMiddleware)
	rest.NewFXController(r, fxService, authMiddleware)
	rest.NewTMCHController(r, tmchService, authMiddleware)
	rest.NewReferenceController(r, referenceService, authMiddleware)
	// Explore's peer links (ADR 0029, "Peer links"): an administrator's upload
	// of a reviewed file, as the 2026 round applications are.
	rest.NewPeerLinkController(r, appservices.NewPeerLinkService(postgres.NewPeerLinkRepository(gormDB), reference.ParsePeerLinkFile), authMiddleware)
	// What is stored of ICANN's monthly registry reports (ADR 0029 decision
	// 4): an administrator's view of the versions, and their withdrawal.
	rest.NewRegistryReportController(r, appservices.NewRegistryReportAdminService(postgres.NewRegistryReportRepository(gormDB), nil), authMiddleware)
	// List exports (ADR 0031): the API writes the small ones itself and
	// hands the rest to the worker. The cutoff comes from the environment
	// (INV-17).
	exportDirectRows, err := sharedconfig.LoadExportDirectRows()
	if err != nil {
		logger.Warn("List export configuration", zap.Error(err))
	}
	rest.NewExportController(r, appservices.NewExportService(postgres.NewExportRepository(gormDB), []interfaces.ExportSource{
		appservices.NewDomainExportSource(domainRepo, nil),
		appservices.NewRegistrarExportSource(registrarRepo),
		appservices.NewContactExportSource(contactRepo),
		appservices.NewHostExportSource(hostRepo),
	},
		appservices.WithExportDirectRows(exportDirectRows),
		appservices.WithExportStarter(rest.NewExportStarter(temporal.NewClientConfigFromEnv(temporal.QueueScheduled)))), authMiddleware)
	rest.NewWhoisController(r, whoisService, authMiddleware)
	rest.NewDnssecController(r, dnssecService, authMiddleware)
	// Workflows
	// The planner only checks a backfill's selection against the stored
	// reference data before a workflow is started; it has no fetcher and
	// asks ICANN for nothing.
	rest.NewWorkflowController(r, authMiddleware, rest.WithRegistryReportPlanner(
		appservices.NewRegistryReportService(postgres.NewRegistryReportRepository(gormDB), iregistrarRepo, nil,
			appservices.WithRegistryReportDelegations(postgres.NewReferenceRepository(gormDB)))))
	// Escrow
	// Escrow key registry (issue #429, ADR-0009). The API writes key material
	// to the key store but never reads it; without a configured store, public
	// keys and arrangements still work and imports report 503.
	escrowKeyStore, err := secrets.NewEscrowSecretStoreFromEnv(context.Background())
	if err != nil && !errors.Is(err, entities.ErrEscrowKeyStoreNotConfigured) {
		logger.Fatal("escrow key store", zap.Error(err))
	}
	escrowKeyService := appservices.NewEscrowKeyService(
		postgres.NewEscrowPartyRepository(gormDB), postgres.NewEscrowKeyVersionRepository(gormDB),
		postgres.NewEscrowArrangementRepository(gormDB), postgres.NewEscrowKeyAuditRepository(gormDB),
		tldRepo, escrowKeyStore, rest.TemporalEscrowKeyProbeStarter{},
	)
	rest.NewEscrowController(r, authMiddleware, rest.EscrowValidationDeps{
		TLDs:          tldRepo,
		Deposits:      postgres.NewEscrowDepositRepository(gormDB),
		Runs:          postgres.NewEscrowValidationRunRepository(gormDB),
		Sanitizations: postgres.NewEscrowSanitizationRunRepository(gormDB),
		KeyRegistry:   escrowKeyService,
	})
	// Zone Slaving (serial drift monitoring)
	rest.NewZoneSlavingController(r, zoneSlavingService, authMiddleware)

	// Agent Alpaca (Ask G) — only enabled when ANTHROPIC_API_KEY is configured.
	if apiKey := os.Getenv("ANTHROPIC_API_KEY"); apiKey != "" {
		askgModel := os.Getenv("LLM_MODEL")
		if askgModel == "" {
			askgModel = anthropicprovider.DefaultModel
		}

		askgCfg := askg.Config{
			Provider:        "anthropic",
			Model:           askgModel,
			ClassifierModel: anthropicprovider.DefaultClassifier,
			MaxIterations:   askg.DefaultMaxIterations,
			APIKey:          apiKey,
			BaseURL:         os.Getenv("ANTHROPIC_BASE_URL"),
		}

		askgProvider := anthropicprovider.NewAdapter(askgCfg)
		askgLogger := slog.Default()

		// KnowledgeService — optional; if docs/index.yaml is not found or
		// cannot be loaded, the answer_system_question tool is simply not
		// registered and the agent falls back to data-only tools.
		var knowledgeSvc interfaces.KnowledgeService
		projectRoot := os.Getenv("KNOWLEDGE_BASE_DIR")
		if projectRoot == "" {
			// Fall back to the current working directory.
			projectRoot, _ = os.Getwd()
		}
		ks, ksErr := appservices.NewKnowledgeService(projectRoot)
		if ksErr != nil {
			logger.Warn("KnowledgeService not available — answer_system_question tool disabled",
				zap.Error(ksErr),
				zap.String("project_root", projectRoot))
		} else {
			knowledgeSvc = ks
			logger.Info("KnowledgeService loaded",
				zap.Int("docs", ks.DocCount()),
				zap.Int("chunks", ks.ChunkCount()))
		}

		askgExecutor := askg.NewInProcessToolExecutor(domainService, tldService, knowledgeSvc, askgLogger)
		askgOrch := askg.NewOrchestrator(askgProvider, askgExecutor, askgCfg, askgLogger)

		rest.NewAgentController(r, askgOrch, authMiddleware)
		logger.Info("Agent Alpaca (Ask G) enabled", zap.String("model", askgCfg.Model))
	} else {
		logger.Warn("Agent Alpaca (Ask G) disabled — ANTHROPIC_API_KEY not set. Set it via Doppler to enable the /agent endpoints.")
	}

	// Serve the swagger documentation
	r.GET("/swagger/*any", ginSwagger.WrapHandler(
		swaggerFiles.Handler,
		ginSwagger.DocExpansion("none"))) // collapse all endpoints by default

	var serveErr error
	if inLambda() {
		logger.Info("Determined we are running in AWS Lambda")
		// Start the server using the AWS Lambda proxy
		serveErr = gateway.ListenAndServe(os.Getenv("API_PORT"), r)
	} else {
		// Start the server using the standard HTTP server
		serveErr = r.Run(":" + os.Getenv("API_PORT"))
	}
	if serveErr != nil {
		logger.Error("server exited", zap.Error(serveErr))
		// os.Exit skips defers, so flush New Relic explicitly first.
		if nrApp != nil {
			nrApp.Shutdown(0)
		}
		os.Exit(1) //nolint:gocritic // exitAfterDefer: the deferred Shutdown is what the three lines above just did explicitly, precisely because os.Exit skips it.
	}

}

// fixSnowflakeNode puts the process on SNOWFLAKE_NODE_ID when it is set.
func fixSnowflakeNode() error {
	id, set, err := sharedconfig.LoadSnowflakeNodeID()
	if err != nil {
		return err
	}
	if !set {
		return nil
	}
	return snowflakeidgenerator.SetNodeID(id)
}

// snowflakeNodeSource says where the process's node came from, for the log.
func snowflakeNodeSource() string {
	if _, set, _ := sharedconfig.LoadSnowflakeNodeID(); set {
		return "from SNOWFLAKE_NODE_ID"
	}
	return "derived from the host; set SNOWFLAKE_NODE_ID per replica"
}
