// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package rocketmq

import (
	"context"
	"errors"
	"testing"

	"github.com/gblgo/gbl/requestscope"
)

func TestPlainSubscriberDecodesBeforeCallingHandler(t *testing.T) {
	const topic = "test-plain"
	defer func() {
		subscriptions.mu.Lock()
		delete(subscriptions.handlers, topic)
		subscriptions.mu.Unlock()
	}()
	var values []int
	Subscribe(topic, func(v int) error { values = append(values, v); return nil })
	h := subscriptions.handlers[topic]
	if h(t.Context(), []byte("bad")) == nil || h(t.Context(), []byte("7")) != nil || len(values) != 1 || values[0] != 7 {
		t.Fatal(values)
	}
}

type failingConsumer struct{ consumer }

func (failingConsumer) close() error { panic("failure") }

type failingProducer struct {
	producer
	err error
}

func (p failingProducer) close() error { return p.err }

func TestReleaseContinuesAfterConsumerPanic(t *testing.T) {
	want := errors.New("producer close error")
	err := release(failingProducer{err: want}, failingConsumer{})
	if !errors.Is(err, want) || err.Error() == want.Error() {
		t.Fatal("lost cleanup failure", err)
	}
}

func TestDeliveryContext(t *testing.T) {
	s := &service{opts: defaults(), handlers: map[string]handler{"orders": func(ctx context.Context, _ []byte) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("handler deadline missing")
		}
		_, deadline := requestscope.Context().Deadline()
		m, metadata := FromContext(requestscope.Context())
		if !deadline || !metadata || m.Id != "42" {
			t.Errorf("implicit deadline=%t metadata=%t id=%q", deadline, metadata, m.Id)
		}
		return nil
	}}}
	if err := s.process(context.Background(), &delivery{Metadata: Metadata{Topic: "orders", Id: "42"}, ack: func(context.Context) error { return nil }}); err != nil {
		t.Fatal(err)
	}
	if _, ok := FromContext(requestscope.Context()); ok {
		t.Fatal("delivery context leaked")
	}
}

func TestNilPanicIsNotSuccessfulDelivery(t *testing.T) {
	t.Setenv("GODEBUG", "panicnil=1")
	s := &service{opts: defaults(), handlers: map[string]handler{"orders": func(context.Context, []byte) error {
		panic(nil)
	}}}
	acked := false
	err := s.process(t.Context(), &delivery{Metadata: Metadata{Topic: "orders"}, ack: func(context.Context) error { acked = true; return nil }})
	if err == nil || acked {
		t.Fatalf("handler panic returned %v, acked=%t", err, acked)
	}
}
