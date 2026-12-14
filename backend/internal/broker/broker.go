// Package broker esconde a mensageria: NATS JetStream em produção e uma
// implementação em memória para rodar sem nada instalado.
package broker

import "context"

// Handler devolve erro para pedir reentrega.
type Handler func(ctx context.Context, data []byte) error

type Broker interface {
	// Publish é durável: a mensagem sobrevive a queda do worker.
	Publish(ctx context.Context, subject string, data []byte) error
	// Consume processa um subject como fila de trabalho, com reentrega em erro.
	Consume(ctx context.Context, subject, durable string, h Handler) error
	// Notify e Listen são efêmeros e em leque: progresso para o SSE, sem garantia.
	Notify(subject string, data []byte) error
	Listen(subject string, fn func(data []byte)) (stop func(), err error)
	Close()
}

// MaxDeliver vale para os dois brokers: depois disso a mensagem é descartada e logada.
const MaxDeliver = 5
