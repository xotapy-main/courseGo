// Package push provides push functionality.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const kindRequestPosition = "REQUEST_POSITION"

var (
	// ErrClientStatus is an exported symbol.
	ErrClientStatus = errors.New("push service 4xx error")
	// ErrServerStatus indicates a 5xx response from push service.
	ErrServerStatus = errors.New("push service 5xx error")
	// ErrUnexpectedStatus indicates an unexpected HTTP status code from push service.
	ErrUnexpectedStatus = errors.New("unexpected status code")
)

// StatusError is an exported symbol.
type StatusError struct {
	StatusCode int
	Body       string
	Base       error
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("push service returned status %d: %s", e.StatusCode, e.Body)
}

func (e *StatusError) Unwrap() error {
	return e.Base
}

type sendRequest struct {
	RequestID   string            `json:"request_id"`
	RecipientID string            `json:"recipient_id"`
	Kind        string            `json:"kind"`
	Data        map[string]string `json:"data"`
}

// Client is an exported symbol.
type Client struct {
	baseURL    string
	httpClient *http.Client
	transport  *http.Transport
	logger     *slog.Logger
	tracer     trace.Tracer
}

// NewClient creates a new push service HTTP client.
func NewClient(baseURL string, timeout time.Duration, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}

	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: otelhttp.NewTransport(tr),
		},
		transport: tr,
		logger:    logger,
		tracer:    otel.Tracer("trip-service"),
	}
}

// RequestPosition is an exported symbol.
func (c *Client) RequestPosition(ctx context.Context, driverID, tripID uuid.UUID) error {
	requestID := uuid.NewString()

	ctx, span := c.tracer.Start(ctx, "push.request_position",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("push.request_id", requestID),
			attribute.String("trip.id", tripID.String()),
			attribute.String("driver.id", driverID.String()),
			attribute.String("push.kind", kindRequestPosition),
		),
	)
	defer span.End()

	payload, err := json.Marshal(sendRequest{
		RequestID:   requestID,
		RecipientID: driverID.String(),
		Kind:        kindRequestPosition,
		Data:        map[string]string{"trip_id": tripID.String()},
	})
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("error.type", "marshal_error"))
		return fmt.Errorf("marshal push request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/pushes", bytes.NewReader(payload))
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("error.type", "request_build_error"))
		return fmt.Errorf("create push request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	c.logger.DebugContext(ctx, "send push request",
		slog.String("request_id", requestID),
		slog.String("trip.id", tripID.String()),
		slog.String("driver_id", driverID.String()),
	)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("error.type", "transport_error"))
		return fmt.Errorf("send push request (request_id=%s: %w", requestID, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	if resp.StatusCode == http.StatusAccepted {
		return nil
	}

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		c.logger.WarnContext(ctx, "push service returned status code",
			slog.String("request_id", requestID),
			slog.Int("status_code", resp.StatusCode))
		return nil
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	bodyStr := strings.TrimSpace(string(bodyBytes))

	if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError {
		span.SetStatus(codes.Error, "4xx response")
		span.SetAttributes(attribute.String("error.type", "http_4xx"))
		return &StatusError{StatusCode: resp.StatusCode, Body: bodyStr, Base: ErrClientStatus}
	}

	if resp.StatusCode >= http.StatusInternalServerError {
		span.SetStatus(codes.Error, "5xx response")
		span.SetAttributes(attribute.String("error.type", "http_5xx"))
		return &StatusError{StatusCode: resp.StatusCode, Body: bodyStr, Base: ErrServerStatus}
	}

	span.SetStatus(codes.Error, "unexpected response status")
	span.SetAttributes(attribute.String("error.type", "http_unexpected"))
	return &StatusError{StatusCode: resp.StatusCode, Body: bodyStr, Base: ErrUnexpectedStatus}
}

// Close is an exported symbol.
func (c *Client) Close() {
	c.httpClient.CloseIdleConnections()
	c.transport.CloseIdleConnections()
}
