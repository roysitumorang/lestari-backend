// Package router wires the application: database pools, repositories, services and controllers.
package router

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roysitumorang/lestari-backend/build"
	"github.com/roysitumorang/lestari-backend/config"
	"github.com/roysitumorang/lestari-backend/controllers"
	"github.com/roysitumorang/lestari-backend/helper"
	"github.com/roysitumorang/lestari-backend/middlewares"
	"github.com/roysitumorang/lestari-backend/migrations"
	"github.com/roysitumorang/lestari-backend/models"
	"github.com/roysitumorang/lestari-backend/repositories"
	"github.com/roysitumorang/lestari-backend/seeds"
	"github.com/roysitumorang/lestari-backend/services"
)

// Service is the composition root: everything a controller can ask for.
type Service struct {
	Config   config.Config
	DbRead   *pgxpool.Pool
	DbWrite  *pgxpool.Pool
	Kafka    *config.Kafka // nil with JOB_QUEUE_DRIVER=postgres
	Migrator *migrations.Migrator
	// AuthService issues and checks the access tokens; LoginService signs users in and registers stores.
	AuthService          *middlewares.Service
	Uploader             *controllers.Uploader
	TaxService           services.TaxService
	CategoryService      services.CategoryService
	CashDrawerService    services.CashDrawerService
	FinanceEntryService  services.FinanceEntryService
	DiscountService      services.DiscountService
	FeeService           services.FeeService
	PaymentMethodService services.PaymentMethodService
	JobService           services.JobService
	ProductService       services.ProductService
	StockService         services.StockService
	StockOpnameService   services.StockOpnameService
	StockTransferService services.StockTransferService
	BranchProductService services.BranchProductService
	NotificationService  services.NotificationService
	ActivityService      services.ActivityService
	OTPService           services.OTPService
	UploadService        services.UploadService
	RegionService        services.RegionService
	SettingService       services.SettingService
	LoginService         services.AuthService
	AccountService       services.AccountService
	BranchService        services.BranchService
	StaffService         services.StaffService
	DataResetService     services.DataResetService
	SaleService          services.SaleService
	PurchaseService      services.PurchaseService
	ReturnService        services.ReturnService
	ShiftService         services.ShiftService
	ReportService        services.ReportService
	SyncService          services.SyncService
}

// CommandLineMaxConnections is the database pool of a command (lestari migration): a few connections, whatever
// DB_MAX_CONNECTIONS says, so a command never competes with the running server for them
const CommandLineMaxConnections = 2

// DefaultShutdownTimeout is how long a stop waits, by default (env SHUTDOWN_TIMEOUT), for running requests to finish
// before the process exits anyway
const DefaultShutdownTimeout = 20 * time.Second

// ShutdownTimeout reads env SHUTDOWN_TIMEOUT (a Go duration such as 20s; DefaultShutdownTimeout when empty)
func ShutdownTimeout() (time.Duration, error) {
	value := os.Getenv("SHUTDOWN_TIMEOUT")
	if value == "" {
		return DefaultShutdownTimeout, nil
	}
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0, errors.New("env SHUTDOWN_TIMEOUT must be a positive duration such as 20s")
	}
	return timeout, nil
}

type handlerOptions struct {
	commandLine,
	withoutJobs bool
}

// HandlerOption changes what MakeHandler opens
type HandlerOption func(*handlerOptions)

// ForCommandLine makes the handler of a command, not the server: CommandLineMaxConnections connections per pool, shown as
// <app>-cli in pg_stat_activity
func ForCommandLine() HandlerOption {
	return func(q *handlerOptions) {
		q.commandLine = true
	}
}

// WithoutJobs leaves the job queue alone: this process neither starts nor runs background jobs
func WithoutJobs() HandlerOption {
	return func(q *handlerOptions) {
		q.withoutJobs = true
	}
}

// MakeHandler connects to the database and builds repositories and services.
func MakeHandler(ctx context.Context, cfg config.Config, opts ...HandlerOption) (*Service, error) {
	ctxt := "Router-MakeHandler"
	var options handlerOptions
	for _, opt := range opts {
		opt(&options)
	}
	applicationName := build.AppName
	if options.commandLine {
		// 0 is the default of pgx
		if cfg.MaxConns == 0 || cfg.MaxConns > CommandLineMaxConnections {
			cfg.MaxConns = CommandLineMaxConnections
		}
		applicationName += "-cli"
	}
	dbWrite, err := config.CreateDbConnection(ctx, cfg.DatabaseURL, cfg.MaxConns, cfg.Timezone, applicationName)
	if err != nil {
		helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCreateDbConnection")
		return nil, err
	}
	dbRead := dbWrite
	if cfg.DatabaseReadURL != cfg.DatabaseURL {
		if dbRead, err = config.CreateDbConnection(ctx, cfg.DatabaseReadURL, cfg.MaxConns, cfg.Timezone, applicationName); err != nil {
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrCreateDbConnection")
			dbWrite.Close()
			return nil, err
		}
	}
	var kafka *config.Kafka
	if !options.commandLine && !options.withoutJobs {
		if kafka, err = config.NewKafka(ctx, cfg); err != nil {
			helper.Capture(ctx, slog.LevelError, err, ctxt, "ErrNewKafka")
			dbWrite.Close()
			if dbRead != dbWrite {
				dbRead.Close()
			}
			return nil, err
		}
	}
	return NewService(cfg, dbRead, dbWrite, kafka), nil
}

// NewService builds the service graph on existing pools (nil pools are enough to list the routes). Without Kafka the
// background jobs wait in the database.
func NewService(cfg config.Config, dbRead, dbWrite *pgxpool.Pool, kafka *config.Kafka) *Service {
	if location, err := time.LoadLocation(cfg.Timezone); err == nil {
		helper.Location = location
	}
	repositories.SetDbWrite(dbWrite)
	authService := &middlewares.Service{DB: dbWrite, Secret: []byte(cfg.JWTSecret), AccessTTL: cfg.AccessTokenTTL, RefreshTTL: cfg.RefreshTokenTTL, Prefix: cfg.APIPrefix}
	sender := config.NewSender(cfg)
	taxRepository := repositories.NewTaxRepository(dbRead, dbWrite)
	categoryRepository := repositories.NewCategoryRepository(dbRead, dbWrite)
	cashDrawerRepository := repositories.NewCashDrawerRepository(dbRead, dbWrite)
	financeEntryRepository := repositories.NewFinanceEntryRepository(dbRead, dbWrite)
	discountRepository := repositories.NewDiscountRepository(dbRead, dbWrite)
	feeRepository := repositories.NewFeeRepository(dbRead, dbWrite)
	paymentMethodRepository := repositories.NewPaymentMethodRepository(dbRead, dbWrite)
	jobRepository := repositories.NewJobRepository(dbRead, dbWrite)
	notificationRepository := repositories.NewNotificationRepository(dbRead, dbWrite)
	productRepository := repositories.NewProductRepository(dbRead, dbWrite)
	stockRepository := repositories.NewStockRepository(dbRead, dbWrite)
	stockOpnameRepository := repositories.NewStockOpnameRepository(dbRead, dbWrite)
	stockTransferRepository := repositories.NewStockTransferRepository(dbRead, dbWrite)
	branchProductRepository := repositories.NewBranchProductRepository(dbRead, dbWrite)
	userRepository := repositories.NewUserRepository(dbRead, dbWrite)
	storeRepository := repositories.NewStoreRepository(dbRead, dbWrite)
	settingRepository := repositories.NewSettingRepository(dbRead, dbWrite)
	otpRepository := repositories.NewOTPRepository(dbRead, dbWrite)
	activityRepository := repositories.NewActivityRepository(dbRead, dbWrite)
	uploadRepository := repositories.NewUploadRepository(dbRead, dbWrite)
	regionRepository := repositories.NewRegionRepository(dbRead, dbWrite)
	branchRepository := repositories.NewBranchRepository(dbRead, dbWrite)
	staffRepository := repositories.NewStaffRepository(dbRead, dbWrite)
	saleRepository := repositories.NewSaleRepository(dbRead, dbWrite)
	purchaseRepository := repositories.NewPurchaseRepository(dbRead, dbWrite)
	returnRepository := repositories.NewReturnRepository(dbRead, dbWrite)
	shiftRepository := repositories.NewShiftRepository(dbRead, dbWrite)
	reportRepository := repositories.NewReportRepository(dbRead, dbWrite)
	taxService := services.NewTaxService(taxRepository)
	categoryService := services.NewCategoryService(categoryRepository)
	cashDrawerService := services.NewCashDrawerService(cashDrawerRepository)
	financeEntryService := services.NewFinanceEntryService(financeEntryRepository)
	discountService := services.NewDiscountService(discountRepository)
	feeService := services.NewFeeService(feeRepository)
	paymentMethodService := services.NewPaymentMethodService(paymentMethodRepository)
	var publisher services.Publisher
	if kafka != nil {
		publisher = kafka.Client
	}
	jobService := services.NewJobService(jobRepository, publisher)
	productService := services.NewProductService(productRepository, stockRepository)
	stockService := services.NewStockService(stockRepository, productRepository, jobService)
	stockOpnameService := services.NewStockOpnameService(stockOpnameRepository, productRepository, stockRepository)
	stockTransferService := services.NewStockTransferService(stockTransferRepository, productRepository, stockRepository, notificationRepository)
	branchProductService := services.NewBranchProductService(branchProductRepository)
	notificationService := services.NewNotificationService(notificationRepository)
	activityService := services.NewActivityService(activityRepository)
	otpService := services.NewOTPService(otpRepository)
	uploadService := services.NewUploadService(uploadRepository)
	regionService := services.NewRegionService(regionRepository)
	settingService := services.NewSettingService(settingRepository, storeRepository)
	loginService := services.NewAuthService(authService, userRepository, storeRepository, settingRepository, models.Features{Branches: cfg.BranchesEnabled})
	accountService := services.NewAccountService(userRepository, otpService, sender)
	branchService := services.NewBranchService(branchRepository, storeRepository)
	staffService := services.NewStaffService(staffRepository, jobService, sender)
	dataResetService := services.NewDataResetService(storeRepository, notificationRepository, jobService)
	saleService := services.NewSaleService(saleRepository, stockRepository, settingService)
	purchaseService := services.NewPurchaseService(purchaseRepository, stockRepository)
	returnService := services.NewReturnService(returnRepository, saleRepository, stockRepository)
	shiftService := services.NewShiftService(shiftRepository)
	reportService := services.NewReportService(reportRepository)
	// the daily totals are worked out on every read, so there is nothing to rebuild
	jobService.Handle(models.JobKindRebuildDailySales, func(context.Context, pgx.Tx, *models.Job) (any, error) {
		return map[string]bool{"rebuilt": true}, nil
	})
	syncService := services.NewSyncService(repositories.NewSyncRepository(dbRead, dbWrite), saleRepository, stockRepository, notificationRepository, returnService, settingService)
	return &Service{
		Config:               cfg,
		DbRead:               dbRead,
		DbWrite:              dbWrite,
		Kafka:                kafka,
		Migrator:             migrations.NewMigrator(dbWrite),
		AuthService:          authService,
		Uploader:             controllers.NewUploader(cfg, uploadService),
		TaxService:           taxService,
		CategoryService:      categoryService,
		CashDrawerService:    cashDrawerService,
		FinanceEntryService:  financeEntryService,
		DiscountService:      discountService,
		FeeService:           feeService,
		PaymentMethodService: paymentMethodService,
		JobService:           jobService,
		ProductService:       productService,
		StockService:         stockService,
		StockOpnameService:   stockOpnameService,
		StockTransferService: stockTransferService,
		BranchProductService: branchProductService,
		NotificationService:  notificationService,
		ActivityService:      activityService,
		OTPService:           otpService,
		UploadService:        uploadService,
		RegionService:        regionService,
		SettingService:       settingService,
		LoginService:         loginService,
		AccountService:       accountService,
		BranchService:        branchService,
		StaffService:         staffService,
		DataResetService:     dataResetService,
		SaleService:          saleService,
		PurchaseService:      purchaseService,
		ReturnService:        returnService,
		ShiftService:         shiftService,
		ReportService:        reportService,
		SyncService:          syncService,
	}
}

// SeedDeps is what the demo seeder needs from the application.
func (q *Service) SeedDeps() seeds.Deps {
	return seeds.Deps{DB: q.DbWrite, Cfg: q.Config, Auth: q.AuthService, LoginService: q.LoginService}
}

// Close releases the database pools.
func (q *Service) Close() {
	q.Kafka.Close()
	if q.DbRead != nil && q.DbRead != q.DbWrite {
		q.DbRead.Close()
	}
	if q.DbWrite != nil {
		q.DbWrite.Close()
	}
}

var routeConstraint = regexp.MustCompile(`<[^>]*>`)

// Routes lists "METHOD /path" for every endpoint under the API prefix.
func (q *Service) Routes(app *fiber.App) []string {
	var out []string
	for _, r := range app.GetRoutes(true) {
		if r.Method == fiber.MethodHead || r.Method == fiber.MethodOptions || r.Method == fiber.MethodConnect || r.Method == fiber.MethodTrace {
			continue
		}
		if path, ok := strings.CutPrefix(r.Path, q.Config.APIPrefix); ok && path != "" {
			// ":id<guid>" is listed as ":id"
			out = append(out, r.Method+" "+routeConstraint.ReplaceAllString(path, ""))
		}
	}
	return out
}
