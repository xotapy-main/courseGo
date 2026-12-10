// Package container provides container functionality.
package container

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/xotapy-main/courseGo/internal/config"
	"github.com/xotapy-main/courseGo/internal/consumer/tripcommands"
	"github.com/xotapy-main/courseGo/internal/domain/trip"
	"github.com/xotapy-main/courseGo/internal/gateway/push"
	api "github.com/xotapy-main/courseGo/internal/generated"
	grpcserver "github.com/xotapy-main/courseGo/internal/grpc"
	grpcposcreate "github.com/xotapy-main/courseGo/internal/grpc/position/create"
	grpcposlist "github.com/xotapy-main/courseGo/internal/grpc/position/list"
	grpcwatch "github.com/xotapy-main/courseGo/internal/grpc/position/watch"
	grpccreate "github.com/xotapy-main/courseGo/internal/grpc/trip/create"
	grpcfinish "github.com/xotapy-main/courseGo/internal/grpc/trip/finish"
	grpcget "github.com/xotapy-main/courseGo/internal/grpc/trip/get"
	"github.com/xotapy-main/courseGo/internal/http/domainerror"
	httpmw "github.com/xotapy-main/courseGo/internal/http/middleware"
	httpposcreate "github.com/xotapy-main/courseGo/internal/http/position/create"
	httpposlist "github.com/xotapy-main/courseGo/internal/http/position/list"
	httpcreate "github.com/xotapy-main/courseGo/internal/http/trip/create"
	httpfinish "github.com/xotapy-main/courseGo/internal/http/trip/finish"
	httpget "github.com/xotapy-main/courseGo/internal/http/trip/get"
	"github.com/xotapy-main/courseGo/internal/infra/kafka"
	"github.com/xotapy-main/courseGo/internal/infra/postgres"
	"github.com/xotapy-main/courseGo/internal/infra/postgres/transaction"
	"github.com/xotapy-main/courseGo/internal/infra/telemetry"
	"github.com/xotapy-main/courseGo/internal/repository/command"
	repotrip "github.com/xotapy-main/courseGo/internal/repository/trip"
	ucposcreate "github.com/xotapy-main/courseGo/internal/usecase/position/create"
	ucposlist "github.com/xotapy-main/courseGo/internal/usecase/position/list"
	uccreate "github.com/xotapy-main/courseGo/internal/usecase/trip/create"
	ucfinish "github.com/xotapy-main/courseGo/internal/usecase/trip/finish"
	ucget "github.com/xotapy-main/courseGo/internal/usecase/trip/get"
	workerpositions "github.com/xotapy-main/courseGo/internal/worker/positions"
)

var _ api.ServerInterface = (*apiAdapter)(nil)

type apiAdapter struct {
	createTrip     *httpcreate.Handler
	getTrip        *httpget.Handler
	finishTrip     *httpfinish.Handler
	createPosition *httpposcreate.Handler
	listPositions  *httpposlist.Handler
	pool           *pgxpool.Pool
}

// PushClient is the outbound push gateway used by the worker pool.
type PushClient interface {
	RequestPosition(ctx context.Context, driverID, tripID uuid.UUID) error
	Close()
}

func (a *apiAdapter) CreateTrip(w http.ResponseWriter, r *http.Request, params api.CreateTripParams) {
	a.createTrip.Handle(w, r, params)
}

func (a *apiAdapter) GetTrip(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	a.getTrip.Handle(w, r, tripID)
}

func (a *apiAdapter) FinishTrip(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	a.finishTrip.Handle(w, r, tripID)
}

func (a *apiAdapter) CreateTripPosition(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	a.createPosition.Handle(w, r, tripID)
}

func (a *apiAdapter) ListTripPositions(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	a.listPositions.Handle(w, r, tripID)
}

func (a *apiAdapter) Health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(api.HealthResponse{Status: "ok"})
}

func (a *apiAdapter) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := a.pool.Ping(ctx); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(api.HealthResponse{Status: "unavailable"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(api.HealthResponse{Status: "ok"})
}

// Container is an exported symbol.
type Container struct {
	Router         http.Handler
	GRPCServer     *grpcserver.Server
	Pool           *pgxpool.Pool
	Logger         *slog.Logger
	TracerProvider *sdktrace.TracerProvider
	MeterProvider  *sdkmetric.MeterProvider
	Poller         *workerpositions.Poller
	PushClient     PushClient
	Producer       *kafka.Producer
	DLQPublisher   *kafka.DLQPublisher
	CmdConsumer    *kafka.Consumer
	PosHub         *grpcwatch.Hub
}

// New creates and initializes the application dependency container.
func New(ctx context.Context, cfg *config.Config) (*Container, error) {
	logger := telemetry.InitLogger(cfg.LogLevel)

	tp, err := telemetry.InitTracer(ctx, "trip-service", cfg.OtelEndpoint, cfg.OtelProtocol, cfg.OtelTracesSampler)
	if err != nil {
		logger.Warn("tracer init warning", slog.String("error", err.Error()))
	}

	metrics, mp, err := telemetry.InitMetrics(ctx, "trip-service", cfg.OtelEndpoint, cfg.OtelProtocol)
	if err != nil {
		logger.Warn("metrics init warning", slog.String("error", err.Error()))
	}

	pool, err := postgres.NewPool(ctx, postgres.Config{
		URL:            cfg.DatabaseURL,
		MaxConns:       cfg.DatabaseMaxConns,
		MinConns:       cfg.DatabaseMinConns,
		MaxConnLife:    cfg.DatabaseMaxConnLife,
		ConnectTimeout: cfg.DatabaseConnectTimeout,
		DBDurationHist: metrics.DBOperationDuration,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres init: %w", err)
	}

	txMgr := transaction.New(pool)
	tripRepo := repotrip.New(pool)

	var pushClient PushClient
	switch cfg.PushTransport {
	case "http":
		pushClient = push.NewClient(cfg.PushHTTPURL, cfg.PushRequestTimeout, logger)
	default:
		gc, gerr := push.NewGRPCClient(cfg.PushGRPCAddr, cfg.PushRequestTimeout, logger, metrics.RPCClientDuration)
		if gerr != nil {
			return nil, fmt.Errorf("push grpc init: %w", gerr)
		}
		pushClient = gc
	}

	poller := workerpositions.New(
		tripRepo,
		pushClient,
		workerpositions.NewRealTicker(cfg.PositionCheckInterval),
		logger,
		workerpositions.Metrics{
			StaleChecks:     metrics.StaleChecks,
			QueueSize:       metrics.PositionQueueSize,
			WorkersActive:   metrics.PositionWorkersActive,
			Requests:        metrics.PositionRequests,
			RequestDuration: metrics.PositionRequestDuration,
		},
		workerpositions.Config{
			CheckInterval:  cfg.PositionCheckInterval,
			StaleAfter:     cfg.PositionStaleAfter,
			Workers:        cfg.PositionWorkers,
			QueueSize:      cfg.PositionQueueSize,
			RequestTimeout: cfg.PushRequestTimeout,
		},
	)

	// Usecases (business core, untouched by transport choice).
	createUC := uccreate.New(tripRepo, txMgr)
	getUC := ucget.New(tripRepo)
	finishUC := ucfinish.New(tripRepo, txMgr)
	createPosUC := ucposcreate.New(tripRepo, txMgr, poller)
	listPosUC := ucposlist.New(tripRepo)

	// Kafka: producer, DLQ, consumer with inbox-based idempotency.
	producer := kafka.NewProducer(
		cfg.BrokerBrokers,
		cfg.TripEventsTopic,
		cfg.BrokerWriteTimeout,
		logger,
		kafka.ProducerMetrics{
			Published:       metrics.EventsPublished,
			PublishDuration: metrics.MessagingPublishDuration,
		},
	)
	dlqPublisher := kafka.NewDLQPublisher(cfg.BrokerBrokers, cfg.TripCommandsDLQTopic, cfg.BrokerWriteTimeout, logger)
	commandRepo := command.New(pool)
	cmdHandler := tripcommands.New(createUC, commandRepo, txMgr, dlqPublisher, logger, metrics.CommandsConsumed)
	cmdConsumer := kafka.NewConsumer(
		cfg.BrokerBrokers,
		cfg.TripCommandsTopic,
		cfg.ConsumerGroup,
		cfg.ConsumerWorkers,
		cmdHandler.Handle,
		logger,
		kafka.ConsumerMetrics{Lag: metrics.ConsumerLag},
	)

	// Watch hub + decorated usecases: both transports publish events and notify.
	posHub := grpcwatch.NewHub(logger)
	finishDecorated := &finishWithEvents{uc: finishUC, pub: producer, hub: posHub, timeout: cfg.BrokerWriteTimeout}
	createPosDecorated := &positionWithNotify{uc: createPosUC, hub: posHub}

	grpcSrv := grpcserver.New(grpcserver.Config{
		Addr:           cfg.GRPCAddr,
		Logger:         logger,
		Tracer:         otel.Tracer("trip-service"),
		ServerDuration: metrics.RPCServerDuration,
		Handlers: grpcserver.Handlers{
			CreateTrip:         grpccreate.New(createUC),
			GetTrip:            grpcget.New(getUC),
			FinishTrip:         grpcfinish.New(finishDecorated),
			AddPosition:        grpcposcreate.New(createPosDecorated),
			ListPositions:      grpcposlist.New(listPosUC),
			WatchTripPositions: grpcwatch.NewHandler(tripRepo, posHub),
		},
	})

	createH := httpcreate.New(createUC, logger, metrics.TripsCreated)
	getH := httpget.New(getUC)
	finishH := httpfinish.New(finishDecorated, logger, metrics.TripsCompleted)
	createPosH := httpposcreate.New(createPosDecorated, logger, metrics.PositionsSaved)
	listPosH := httpposlist.New(listPosUC)

	adapter := &apiAdapter{
		createTrip:     createH,
		getTrip:        getH,
		finishTrip:     finishH,
		createPosition: createPosH,
		listPositions:  listPosH,
		pool:           pool,
	}

	r := chi.NewRouter()
	r.Use(httpmw.Recover(logger))
	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "http.server")
	})
	r.Use(httpmw.Logging(logger))
	r.Use(httpmw.Metrics(r, metrics.HTTPRequestDuration, metrics.HTTPActiveRequests))

	api.HandlerWithOptions(adapter, api.ChiServerOptions{
		BaseRouter: r,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			domainerror.Write(w, r, trip.NewValidationError("param", err.Error()))
		},
	})

	return &Container{
		Router:         r,
		GRPCServer:     grpcSrv,
		Pool:           pool,
		Logger:         logger,
		TracerProvider: tp,
		MeterProvider:  mp,
		Poller:         poller,
		PushClient:     pushClient,
		Producer:       producer,
		DLQPublisher:   dlqPublisher,
		CmdConsumer:    cmdConsumer,
		PosHub:         posHub,
	}, nil
}
