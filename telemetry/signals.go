package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func newTelemetryResource(ctx context.Context, name, version, environment string) (*resource.Resource, error) {
	if name == "" {
		name = "unknown_service"
	}
	attrs := []attribute.KeyValue{
		attribute.String("service.name", name),
		attribute.String("service.version", version),
		attribute.String("service.instance.id", uuid.NewString()),
	}
	if environment != "" {
		attrs = append(attrs, attribute.String("deployment.environment.name", environment))
	}
	res, err := resource.New(ctx, resource.WithFromEnv(), resource.WithAttributes(attrs...))
	if err != nil {
		return nil, fmt.Errorf("telemetry resource: %w", err)
	}
	return res, nil
}

func newTracerProvider(ctx context.Context, c Config, res *resource.Resource) (*sdktrace.TracerProvider, error) {
	exporter, err := newOTLPTraceExporter(ctx, c)
	if err != nil {
		return nil, fmt.Errorf("telemetry trace exporter: %w", err)
	}
	return sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(c.Traces.SampleRatio))),
		sdktrace.WithBatcher(safeSpanExporter{SpanExporter: exporter, maxQueryChars: queryLimit(c)},
			sdktrace.WithMaxQueueSize(2048), sdktrace.WithExportTimeout(5*time.Second)),
	), nil
}

func newLoggerProvider(ctx context.Context, c Config, res *resource.Resource) (*sdklog.LoggerProvider, slog.Handler, error) {
	exporter, err := newOTLPLogExporter(ctx, c)
	if err != nil {
		return nil, nil, fmt.Errorf("telemetry log exporter: %w", err)
	}
	provider := sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(
		sdklog.NewBatchProcessor(signalLogExporter{Exporter: exporter}, sdklog.WithMaxQueueSize(2048), sdklog.WithExportTimeout(5*time.Second)),
	))
	bridge := otelslog.NewHandler("github.com/sfperusacdev/identitysdk",
		otelslog.WithLoggerProvider(provider), otelslog.WithSource(false))
	return provider, bridge, nil
}

func newOTLPTraceExporter(ctx context.Context, c Config) (sdktrace.SpanExporter, error) {
	if c.OTLP.Protocol == "grpc" {
		opts := []otlptracegrpc.Option{
			otlptracegrpc.WithEndpointURL(c.OTLP.Endpoint), otlptracegrpc.WithTimeout(5 * time.Second),
		}
		if len(c.OTLP.Headers) > 0 {
			opts = append(opts, otlptracegrpc.WithHeaders(c.OTLP.Headers))
		}
		return otlptracegrpc.New(ctx, opts...)
	}
	opts := []otlptracehttp.Option{
		otlptracehttp.WithEndpointURL(strings.TrimRight(c.OTLP.Endpoint, "/") + "/v1/traces"),
		otlptracehttp.WithTimeout(5 * time.Second),
	}
	if len(c.OTLP.Headers) > 0 {
		opts = append(opts, otlptracehttp.WithHeaders(c.OTLP.Headers))
	}
	return otlptracehttp.New(ctx, opts...)
}

func newOTLPLogExporter(ctx context.Context, c Config) (sdklog.Exporter, error) {
	if c.OTLP.Protocol == "grpc" {
		opts := []otlploggrpc.Option{
			otlploggrpc.WithEndpointURL(c.OTLP.Endpoint), otlploggrpc.WithTimeout(5 * time.Second),
		}
		if len(c.OTLP.Headers) > 0 {
			opts = append(opts, otlploggrpc.WithHeaders(c.OTLP.Headers))
		}
		return otlploggrpc.New(ctx, opts...)
	}
	opts := []otlploghttp.Option{
		otlploghttp.WithEndpointURL(strings.TrimRight(c.OTLP.Endpoint, "/") + "/v1/logs"),
		otlploghttp.WithTimeout(5 * time.Second),
	}
	if len(c.OTLP.Headers) > 0 {
		opts = append(opts, otlploghttp.WithHeaders(c.OTLP.Headers))
	}
	return otlploghttp.New(ctx, opts...)
}

// SQL, errors and URLs can contain credentials; sanitize them before export.
func queryLimit(c Config) int {
	if c.Database.IncludeQuery {
		return c.Database.MaxQueryLength
	}
	return 0
}

type safeSpanExporter struct {
	sdktrace.SpanExporter
	maxQueryChars int
}

func (e safeSpanExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	safe := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, span := range spans {
		safe[i] = safeSpan{ReadOnlySpan: span, maxQueryChars: e.maxQueryChars}
	}
	if err := e.SpanExporter.ExportSpans(ctx, safe); err != nil {
		return &signalExportError{signal: "traces", err: err}
	}
	return nil
}

type signalLogExporter struct{ sdklog.Exporter }

func (e signalLogExporter) Export(ctx context.Context, records []sdklog.Record) error {
	if err := e.Exporter.Export(ctx, records); err != nil {
		return &signalExportError{signal: "logs", err: err}
	}
	return nil
}

type signalExportError struct {
	signal string
	err    error
}

func (e *signalExportError) Error() string { return e.signal + " export failed: " + e.err.Error() }

func (e *signalExportError) Unwrap() error { return e.err }

type safeSpan struct {
	sdktrace.ReadOnlySpan
	maxQueryChars int
}

func (s safeSpan) Attributes() []attribute.KeyValue {
	maxQueryChars := 0
	if s.InstrumentationScope().Name == "gorm.io/plugin/opentelemetry" {
		maxQueryChars = s.maxQueryChars
	}
	return safeAttributes(s.ReadOnlySpan.Attributes(), maxQueryChars)
}

func (s safeSpan) Events() []sdktrace.Event {
	events := s.ReadOnlySpan.Events()
	safe := make([]sdktrace.Event, len(events))
	for i, event := range events {
		event.Attributes = safeAttributes(event.Attributes, 0)
		safe[i] = event
	}
	return safe
}

func (s safeSpan) Status() sdktrace.Status {
	status := s.ReadOnlySpan.Status()
	status.Description = ""
	return status
}

func safeAttributes(attrs []attribute.KeyValue, maxQueryChars int) []attribute.KeyValue {
	safe := make([]attribute.KeyValue, 0, len(attrs))
	for _, attr := range attrs {
		switch string(attr.Key) {
		case "url.query", "db.statement", "db.connection_string", "exception.message", "exception.stacktrace", "echo.error", "error.message":
			continue
		case "db.query.text":
			if maxQueryChars <= 0 {
				continue
			}
			query := []rune(attr.Value.AsString())
			if len(query) > maxQueryChars {
				attr = attribute.String("db.query.text", string(query[:maxQueryChars]))
				safe = append(safe, attribute.Bool("db.query.truncated", true))
			}
		case "url.full", "http.url":
			u, err := url.Parse(attr.Value.AsString())
			if err != nil {
				continue
			}
			u.User, u.RawQuery, u.Fragment, u.RawFragment = nil, "", "", ""
			u.ForceQuery = false
			attr = attribute.String(string(attr.Key), u.String())
		}
		safe = append(safe, attr)
	}
	return safe
}
