// Package kafka provides the broker client: event producer and DLQ writer.
package kafka

import (
	"github.com/segmentio/kafka-go"
)

// headerCarrier adapts Kafka headers to the OTEL propagation carrier.
type headerCarrier []kafka.Header

// Get returns the first value of the header.
func (c headerCarrier) Get(key string) string {
	for _, h := range c {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

// Set writes the header, replacing an existing value.
func (c *headerCarrier) Set(key, value string) {
	for i := range *c {
		if (*c)[i].Key == key {
			(*c)[i].Value = []byte(value)
			return
		}
	}
	*c = append(*c, kafka.Header{Key: key, Value: []byte(value)})
}

// Keys lists all header keys.
func (c headerCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for _, h := range c {
		keys = append(keys, h.Key)
	}
	return keys
}
