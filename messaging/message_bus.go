// The message bus interface for all messaging implementations
//

package messaging

import (
	"context"
	"io"
	"time"
)

// IMessageBus defines the interface for a message bus, which provides a unified way to handle messaging
// through various implementations (e.g., in-memory, RabbitMQ, NATS). It supports both publish-subscribe
// and queueing patterns.
type IMessageBus interface {
	// Closer includes the Close() method for releasing resources.
	io.Closer

	// Ping tests the connectivity to the message bus.
	// It attempts to connect a specified number of times with a given interval.
	Ping(ctx context.Context, retries uint, intervalInSeconds uint) error

	// CloneMessageBus creates and returns a new instance of the message bus,
	// effectively cloning the current configuration and state.
	CloneMessageBus() (IMessageBus, error)

	// Publish sends one or more messages to a topic. This is part of the publish-subscribe pattern,
	// where messages are broadcast to all subscribers of a topic.
	Publish(ctx context.Context, messages ...IMessage) error

	// Subscribe creates a subscription to one or more topics, allowing a consumer to receive messages.
	// Cancelling ctx stops the subscription.
	Subscribe(ctx context.Context, subscription string, mf MessageFactory, callback SubscriptionCallback, topics ...string) (string, error)

	// Unsubscribe removes a subscription, stopping the flow of messages to it.
	Unsubscribe(ctx context.Context, subscriptionId string) bool

	// Push adds one or more messages to a queue. This is part of the queueing pattern,
	// where messages are processed by one of the competing consumers.
	Push(ctx context.Context, messages ...IMessage) error

	// Pop removes and returns a message from a queue. It can block until a message is available,
	// ctx is cancelled, or a timeout occurs.
	Pop(ctx context.Context, mf MessageFactory, timeout time.Duration, queue ...string) (IMessage, error)

	// CreateProducer creates a message producer for a specific topic. A producer is responsible for
	// sending messages.
	CreateProducer(ctx context.Context, topic string) (IMessageProducer, error)

	// CreateConsumer creates a message consumer for one or more topics. A consumer is responsible for
	// receiving messages.
	CreateConsumer(ctx context.Context, subscription string, mf MessageFactory, topics ...string) (IMessageConsumer, error)
}

// IMessageProducer defines the interface for a message producer, which is responsible for publishing messages
// to a specific topic.
type IMessageProducer interface {
	// Closer includes the Close() method for releasing resources.
	io.Closer

	// Publish sends one or more messages to the producer's topic.
	Publish(ctx context.Context, messages ...IMessage) error
}

// IMessageConsumer defines the interface for a message consumer, which is responsible for reading messages
// from a topic.
type IMessageConsumer interface {
	// Closer includes the Close() method for releasing resources.
	io.Closer

	// Read retrieves a message from the topic, blocking until a new message arrives,
	// ctx is cancelled, or a timeout is reached. A timeout of 0 can be used to block indefinitely.
	Read(ctx context.Context, timeout time.Duration) (IMessage, error)
}
