package broker

import (
	"context"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const streamName = "CLAUSEGUARD"

// NATS usa JetStream para a esteira (durável, com ack) e NATS puro para o progresso.
type NATS struct {
	nc  *nats.Conn
	js  jetstream.JetStream
	ccs []jetstream.ConsumeContext
}

func NewNATS(ctx context.Context, url string) (*NATS, error) {
	nc, err := nats.Connect(url, nats.Name("clauseguard"), nats.MaxReconnects(-1))
	if err != nil {
		return nil, fmt.Errorf("nats: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		return nil, err
	}
	_, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     streamName,
		Subjects: []string{"contract.>"},
		// WorkQueue apaga a mensagem no ack: a fila não cresce para sempre.
		Retention: jetstream.WorkQueuePolicy,
		Storage:   jetstream.FileStorage,
	})
	if err != nil {
		return nil, fmt.Errorf("stream: %w", err)
	}
	return &NATS{nc: nc, js: js}, nil
}

func (n *NATS) Publish(ctx context.Context, subject string, data []byte) error {
	_, err := n.js.Publish(ctx, subject, data)
	return err
}

func (n *NATS) Consume(ctx context.Context, subject, durable string, h Handler) error {
	cons, err := n.js.CreateOrUpdateConsumer(ctx, streamName, jetstream.ConsumerConfig{
		Durable:       durable,
		FilterSubject: subject,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       2 * time.Minute, // o modelo de raciocínio pode demorar
		MaxDeliver:    MaxDeliver,
	})
	if err != nil {
		return err
	}
	cc, err := cons.Consume(func(msg jetstream.Msg) {
		if err := h(ctx, msg.Data()); err != nil {
			_ = msg.NakWithDelay(2 * time.Second)
			return
		}
		_ = msg.Ack()
	})
	if err != nil {
		return err
	}
	n.ccs = append(n.ccs, cc)
	return nil
}

func (n *NATS) Notify(subject string, data []byte) error { return n.nc.Publish(subject, data) }

func (n *NATS) Listen(subject string, fn func([]byte)) (func(), error) {
	sub, err := n.nc.Subscribe(subject, func(m *nats.Msg) { fn(m.Data) })
	if err != nil {
		return nil, err
	}
	return func() { _ = sub.Unsubscribe() }, nil
}

func (n *NATS) Close() {
	for _, cc := range n.ccs {
		cc.Stop()
	}
	_ = n.nc.Drain()
}
