// In-memory implementation of a message bus (IMessageBus interface)

package messaging

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-yaaf/yaaf-common/entity"
	"github.com/go-yaaf/yaaf-common/logger"
	"github.com/go-yaaf/yaaf-common/utils/collections"
)

func normalizeContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

type inMemSubscription struct {
	id     string
	topics []string
	ch     chan []byte
	done   chan struct{}
	once   sync.Once
}

func (s *inMemSubscription) stop() {
	s.once.Do(func() { close(s.done) })
}

// InMemoryMessageBus represents an in-memory implementation of the IMessageBus interface.
// It simulates a message bus behavior within the application's memory, making it suitable for testing or simple use cases.
type InMemoryMessageBus struct {
	mu            sync.RWMutex
	topics        map[string][]*inMemSubscription
	subscriptions map[string]*inMemSubscription
	queues        map[string]collections.Queue[IMessage]
	notify        chan struct{}
	nextSubID     atomic.Uint64
	closed        bool
}

// NewInMemoryMessageBus is a factory method that creates and returns a new instance of InMemoryMessageBus.
// It initializes the topics and queues maps.
func NewInMemoryMessageBus() (mq IMessageBus, err error) {
	return &InMemoryMessageBus{
		topics:        make(map[string][]*inMemSubscription),
		subscriptions: make(map[string]*inMemSubscription),
		queues:        make(map[string]collections.Queue[IMessage]),
		notify:        make(chan struct{}),
	}, nil
}

// region IMessageBus methods implementation ---------------------------------------------------------------------------

// Ping tests the connectivity of the message bus. For the in-memory implementation, it returns ctx.Err() if cancelled, else nil.
func (m *InMemoryMessageBus) Ping(ctx context.Context, retries uint, intervalInSeconds uint) error {
	return normalizeContext(ctx).Err()
}

// Close releases any resources held by the message bus and stops all active subscription goroutines.
func (m *InMemoryMessageBus) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	for _, sub := range m.subscriptions {
		sub.stop()
	}
	clear(m.topics)
	clear(m.subscriptions)
	close(m.notify)
	m.notify = make(chan struct{})
	m.mu.Unlock()

	logger.Debug("In-memory message bus closed")
	return nil
}

// CloneMessageBus returns a clone (copy) of the message bus instance.
// In this in-memory implementation, it returns a pointer to the same instance,
// as the state is shared.
func (m *InMemoryMessageBus) CloneMessageBus() (IMessageBus, error) {
	return m, nil
}

// Publish sends one or more messages to their respective topics.
// It marshals all messages before acquiring the read lock and delivers payloads outside the lock
// so subscriber callbacks may safely publish or unsubscribe without deadlocking.
func (m *InMemoryMessageBus) Publish(ctx context.Context, messages ...IMessage) error {
	ctx = normalizeContext(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}

	type encodedMsg struct {
		topic string
		data  []byte
	}
	encoded := make([]encodedMsg, 0, len(messages))
	for _, message := range messages {
		if message == nil {
			continue
		}
		data, err := entity.Marshal(message)
		if err != nil {
			return fmt.Errorf("failed to marshal message: %w", err)
		}
		encoded = append(encoded, encodedMsg{topic: message.Topic(), data: data})
	}

	type delivery struct {
		sub  *inMemSubscription
		data []byte
	}
	var deliveries []delivery

	m.mu.RLock()
	if m.closed {
		m.mu.RUnlock()
		return fmt.Errorf("message bus is closed")
	}
	for _, em := range encoded {
		if subscribers, ok := m.topics[em.topic]; ok {
			for _, sub := range subscribers {
				deliveries = append(deliveries, delivery{sub: sub, data: em.data})
			}
		}
	}
	m.mu.RUnlock()

	for _, d := range deliveries {
		select {
		case d.sub.ch <- d.data:
		case <-d.sub.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// Subscribe creates a subscription to one or more topics.
// It sets up a channel for the subscriber and starts a goroutine to listen for messages on that channel.
// When a message is received, it's unmarshalled and passed to the provided callback function.
// Cancelling ctx removes the subscription and stops its goroutine.
func (m *InMemoryMessageBus) Subscribe(ctx context.Context, subscription string, mf MessageFactory, callback SubscriptionCallback, topics ...string) (subscriptionId string, error error) {
	ctx = normalizeContext(ctx)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if callback == nil {
		return "", fmt.Errorf("callback cannot be nil")
	}
	if mf == nil {
		return "", fmt.Errorf("message factory cannot be nil")
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", fmt.Errorf("message bus is closed")
	}

	subscriptionId = strconv.FormatUint(m.nextSubID.Add(1), 10)
	sub := &inMemSubscription{
		id:     subscriptionId,
		topics: append([]string(nil), topics...),
		ch:     make(chan []byte, 1000),
		done:   make(chan struct{}),
	}
	m.subscriptions[subscriptionId] = sub
	for _, topic := range sub.topics {
		m.topics[topic] = append(m.topics[topic], sub)
	}
	m.mu.Unlock()

	go func() {
		defer m.Unsubscribe(context.Background(), sub.id)
		for {
			select {
			case <-ctx.Done():
				return
			case <-sub.done:
				return
			case data := <-sub.ch:
				message := mf()
				if err := entity.Unmarshal(data, &message); err == nil {
					callback(message)
				} else {
					logger.Error("failed to unmarshal message: %v", err)
				}
			}
		}
	}()

	return subscriptionId, nil
}

// Unsubscribe removes a subscription and stops its listener goroutine.
func (m *InMemoryMessageBus) Unsubscribe(ctx context.Context, subscriptionId string) (success bool) {
	if normalizeContext(ctx).Err() != nil {
		return false
	}
	m.mu.Lock()
	sub, ok := m.subscriptions[subscriptionId]
	if !ok {
		m.mu.Unlock()
		return false
	}
	delete(m.subscriptions, subscriptionId)
	for _, topic := range sub.topics {
		subs := m.topics[topic]
		for i, candidate := range subs {
			if candidate.id == subscriptionId {
				copy(subs[i:], subs[i+1:])
				subs[len(subs)-1] = nil
				subs = subs[:len(subs)-1]
				if len(subs) == 0 {
					delete(m.topics, topic)
				} else {
					m.topics[topic] = subs
				}
				break
			}
		}
	}
	m.mu.Unlock()

	sub.stop()
	return true
}

// Push adds one or more messages to a queue. The queue is determined by the message's topic.
// If the queue does not exist, it is created.
func (m *InMemoryMessageBus) Push(ctx context.Context, messages ...IMessage) error {
	if err := normalizeContext(ctx).Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return fmt.Errorf("message bus is closed")
	}

	pushed := false
	for _, message := range messages {
		if message == nil {
			continue
		}
		queueName := message.Topic()
		queue, ok := m.queues[queueName]
		if !ok {
			queue = collections.NewQueue[IMessage]()
			m.queues[queueName] = queue
		}
		queue.Push(message)
		pushed = true
	}

	if pushed {
		close(m.notify)
		m.notify = make(chan struct{})
	}
	return nil
}

// Pop removes and returns a message from one of the specified queues.
// If timeout <= 0, it attempts to pop a message immediately.
// Otherwise, it blocks until a message is available, ctx is cancelled, or the timeout is reached.
func (m *InMemoryMessageBus) Pop(ctx context.Context, mf MessageFactory, timeout time.Duration, queue ...string) (IMessage, error) {
	ctx = normalizeContext(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.Lock()
	if msg, ok := m.popLocked(queue...); ok {
		m.mu.Unlock()
		return msg, nil
	}
	if timeout <= 0 {
		m.mu.Unlock()
		return nil, fmt.Errorf("queues are empty")
	}
	notify := m.notify
	m.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-notify:
			m.mu.Lock()
			if msg, ok := m.popLocked(queue...); ok {
				m.mu.Unlock()
				return msg, nil
			}
			if m.closed {
				m.mu.Unlock()
				return nil, fmt.Errorf("message bus is closed")
			}
			notify = m.notify
			m.mu.Unlock()
		case <-timer.C:
			return nil, fmt.Errorf("timeout waiting for message in queue(s): %v", queue)
		}
	}
}

// CreateProducer creates a message producer for a specific topic.
// For the in-memory bus, the bus itself acts as the producer.
func (m *InMemoryMessageBus) CreateProducer(ctx context.Context, topic string) (IMessageProducer, error) {
	if err := normalizeContext(ctx).Err(); err != nil {
		return nil, err
	}
	return m, nil
}

// CreateConsumer creates a message consumer for a specific topic.
func (m *InMemoryMessageBus) CreateConsumer(ctx context.Context, subscription string, mf MessageFactory, topics ...string) (IMessageConsumer, error) {
	if err := normalizeContext(ctx).Err(); err != nil {
		return nil, err
	}
	if len(topics) == 0 {
		return nil, fmt.Errorf("at least one topic is required")
	}
	return &InMemoryMessageConsumer{
		bus:     m,
		topic:   topics[0],
		factory: mf,
	}, nil
}

// popLocked attempts to pop a message from the given queues. Caller must hold m.mu.
func (m *InMemoryMessageBus) popLocked(queue ...string) (IMessage, bool) {
	for _, qName := range queue {
		if q, ok := m.queues[qName]; ok {
			if msg, exists := q.Pop(); exists {
				return msg, true
			}
		}
	}
	return nil, false
}

// endregion

// region IMessageConsumer methods implementation ----------------------------------------------------------------------

// InMemoryMessageConsumer represents a consumer for the in-memory message bus.
type InMemoryMessageConsumer struct {
	bus     IMessageBus
	topic   string
	factory MessageFactory
}

// Close releases resources used by the consumer. For the in-memory implementation, this is a no-op.
func (m *InMemoryMessageConsumer) Close() error {
	logger.Debug("In-memory message consumer closed")
	return nil
}

// Read retrieves a message from the consumer's topic.
// It blocks until a message is available, ctx is cancelled, or the specified timeout is reached.
func (m *InMemoryMessageConsumer) Read(ctx context.Context, timeout time.Duration) (IMessage, error) {
	return m.bus.Pop(ctx, m.factory, timeout, m.topic)
}

// endregion
