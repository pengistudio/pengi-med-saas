package rabbitmq

import (
	"errors"
	"testing"
	"time"

	"pengi-med-saas/core/logger"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
)

func TestRetryCount(t *testing.T) {
	cases := []struct {
		headers amqp.Table
		want    int
	}{
		{nil, 0},
		{amqp.Table{}, 0},
		{amqp.Table{retryCountHeader: int32(2)}, 2},
		{amqp.Table{retryCountHeader: int64(3)}, 3},
		{amqp.Table{retryCountHeader: "junk"}, 0},
	}
	for _, tc := range cases {
		if got := retryCount(tc.headers); got != tc.want {
			t.Errorf("retryCount(%v) = %d, want %d", tc.headers, got, tc.want)
		}
	}
}

func TestQueueNames(t *testing.T) {
	if got := retryQueueName("invoice_tasks", 5*time.Minute); got != "invoice_tasks.retry.300s" {
		t.Errorf("retryQueueName = %q", got)
	}
	if got := deadLetterQueueName("invoice_tasks"); got != "invoice_tasks.dlq" {
		t.Errorf("deadLetterQueueName = %q", got)
	}
}

func TestRunHandlerRecoversPanic(t *testing.T) {
	logger.Log = zap.NewNop()

	err := runHandler("q", func([]byte) error { panic("boom") }, nil)
	if !errors.Is(err, errPanic) {
		t.Fatalf("err = %v, want errPanic", err)
	}

	sentinel := errors.New("handler failed")
	if err := runHandler("q", func([]byte) error { return sentinel }, nil); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want handler error passed through", err)
	}
}

// Stopping lets the message being handled finish and handles no other one.
func TestInProgress_StopWaitsForTheMessageBeingHandled(t *testing.T) {
	var p inProgress
	msgs := make(chan amqp.Delivery, 2)
	msgs <- amqp.Delivery{DeliveryTag: 1}
	msgs <- amqp.Delivery{DeliveryTag: 2}
	started, finish, consumed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var handled []uint64
	go func() {
		defer close(consumed)
		p.consume(msgs, func(msg amqp.Delivery) {
			started <- struct{}{}
			<-finish
			handled = append(handled, msg.DeliveryTag)
		})
	}()
	<-started
	p.stop()
	idle := make(chan struct{})
	go func() { p.wg.Wait(); close(idle) }()
	select {
	case <-idle:
		t.Fatal("did not wait for the message being handled")
	case <-time.After(50 * time.Millisecond):
	}
	close(finish)
	<-idle
	<-consumed
	if len(handled) != 1 || handled[0] != 1 {
		t.Fatalf("handled %v, want only message 1", handled)
	}
}

func TestInProgress_StoppedBeforeTheFirstMessage(t *testing.T) {
	var p inProgress
	p.stop()
	msgs := make(chan amqp.Delivery, 1)
	msgs <- amqp.Delivery{}
	p.consume(msgs, func(amqp.Delivery) { t.Fatal("handled a message after stop") })
	p.wg.Wait()
}
