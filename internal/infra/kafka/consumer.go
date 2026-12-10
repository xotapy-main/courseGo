package kafka

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// MessageHandler processes one fetched message.
type MessageHandler func(ctx context.Context, msg kafka.Message) error

// ConsumerMetrics holds instruments reported by the consumer.
type ConsumerMetrics struct {
	Lag metric.Int64Gauge
}

type partitionState struct {
	queue chan kafka.Message
	done  chan struct{}
}

// Consumer reads a topic with manual commits: partitions are processed
// independently, messages inside a partition strictly in order.
type Consumer struct {
	reader  *kafka.Reader
	handler MessageHandler
	logger  *slog.Logger
	tracer  trace.Tracer
	lag     metric.Int64Gauge
	sem     chan struct{}

	stopOnce sync.Once
	stop     chan struct{}
	done     chan struct{}
}

// NewConsumer creates a consumer; CommitInterval zero means manual commits only.
func NewConsumer(
	brokers []string,
	topic, group string,
	maxParallel int,
	handler MessageHandler,
	logger *slog.Logger,
	metrics ConsumerMetrics,
) *Consumer {
	return &Consumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:     brokers,
			Topic:       topic,
			GroupID:     group,
			MinBytes:    1,
			MaxBytes:    10 * 1024 * 1024,
			StartOffset: kafka.LastOffset,
		}),
		handler: handler,
		logger:  logger,
		tracer:  otel.Tracer("trip-service"),
		lag:     metrics.Lag,
		sem:     make(chan struct{}, maxParallel),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
}

// Start launches the fetch loop; it keeps retrying while the broker is down.
func (c *Consumer) Start(ctx context.Context) {
	go c.run(ctx)
	c.logger.Info("consumer started",
		slog.String("topic", c.reader.Config().Topic),
		slog.String("group", c.reader.Config().GroupID),
	)
}

func (c *Consumer) run(rootCtx context.Context) {
	defer close(c.done)
	defer c.logger.Info("consumer stopped", slog.String("topic", c.reader.Config().Topic))

	ctx, cancel := context.WithCancel(rootCtx)
	defer cancel()
	go func() {
		select {
		case <-c.stop:
			cancel()
		case <-ctx.Done():
		}
	}()

	var wg sync.WaitGroup
	states := make(map[int]*partitionState)
	var mu sync.Mutex

	defer func() {
		mu.Lock()
		for _, st := range states {
			close(st.queue)
		}
		mu.Unlock()
		wg.Wait()
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		c.watchLag(ctx)
	}()

	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			c.logger.Warn("consumer fetch failed, retrying", slog.String("error", err.Error()))
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}

		mu.Lock()
		st, ok := states[msg.Partition]
		if !ok {
			st = &partitionState{queue: make(chan kafka.Message, 16), done: make(chan struct{})}
			states[msg.Partition] = st
			wg.Add(1)
			go func(st *partitionState) {
				defer wg.Done()
				defer close(st.done)
				c.processPartition(ctx, st.queue)
			}(st)
		}
		mu.Unlock()

		select {
		case st.queue <- msg:
		case <-ctx.Done():
			return
		}
	}
}

func (c *Consumer) processPartition(ctx context.Context, queue <-chan kafka.Message) {
	for msg := range queue {
		select {
		case c.sem <- struct{}{}:
		case <-ctx.Done():
			return
		}
		c.processOne(ctx, msg)
		<-c.sem
	}
}

func (c *Consumer) processOne(ctx context.Context, msg kafka.Message) {
	ctx, span := c.tracer.Start(ctx, "consume",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", msg.Topic),
			attribute.String("messaging.operation", "receive"),
			attribute.Int64("messaging.kafka.offset", msg.Offset),
			attribute.Int("messaging.kafka.partition", msg.Partition),
		),
	)
	defer span.End()

	if err := c.handler(ctx, msg); err != nil {
		c.logger.ErrorContext(ctx, "handler failed", slog.String("error", err.Error()))
	}

	// Commit after processing, regardless of the outcome: failed messages are
	// already in the DLQ, and an uncommitted offset would freeze the partition.
	if err := c.reader.CommitMessages(ctx, msg); err != nil {
		c.logger.Error("commit offset failed",
			slog.Int("partition", msg.Partition),
			slog.Int64("offset", msg.Offset),
			slog.Int("partition", msg.Partition),
		)
	}
}

func (c *Consumer) watchLag(ctx context.Context) {
	if c.lag == nil {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.lag.Record(ctx, c.reader.Lag())
		}
	}
}

// Shutdown stops fetching, waits for in-flight messages and closes the reader.
func (c *Consumer) Shutdown(ctx context.Context) error {
	c.stopOnce.Do(func() { close(c.stop) })
	select {
	case <-c.done:
		return c.reader.Close()
	case <-ctx.Done():
		c.logger.Warn("consumer shutdown timed out, forcing close")
		_ = c.reader.Close()
		return ctx.Err()
	}
}
