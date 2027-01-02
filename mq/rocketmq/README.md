# GBL RocketMQ

This optional module registers `mq.rocketmq` with Boot. It uses the Apache RocketMQ 5 Go client and the Proxy gRPC endpoint. Use a matching GBL CLI and core checkout. The [two-service example](https://github.com/gblgo/examples/tree/main/microservices/rocketmq) shows how to publish orders and consume them in the stock service.

## Migration from Cloud Alibaba

The published `github.com/gblgo/cloud-alibaba/rocketmq@v0.2.0` module remains available. Migrate each application as a unit. The two adapters register subscriptions separately.

1. Use the [matching CLI from source](https://github.com/gblgo/examples/tree/main/microservices#run-from-sibling-checkouts) until CLI `v0.2.1` is published. CLI `v0.2.0` generates imports for the old adapter.
2. Replace the import with `github.com/gblgo/contrib/mq/rocketmq`. Keep a blank import for a consumer that only uses generated subscriptions. The `Send`, `SendContext`, `FromContext` and `@Consumer` APIs stay the same.
3. Move the YAML section from `gbl.cloud.rocketmq` to `gbl.mq.rocketmq` in every profile. Rename environment variables from `GBL_CLOUD_ROCKETMQ_*` to `GBL_MQ_ROCKETMQ_*` and update any command-line overrides. Keep the same proxy addresses, topic and consumer group.
4. After the Contrib tag `mq/rocketmq/v0.2.0` is published, run `go get github.com/gblgo/contrib/mq/rocketmq@v0.2.0`, then `go mod tidy` and `go mod verify`. Rebuild with the matching CLI.

The adapter uses GBL for startup and delivery diagnostics. It logs roles and subscription counts without logging credentials or payloads. The official SDK and server retain their own log settings.

### Maintaining the adapter

Keep the parent `google.golang.org/genproto` requirement in the adapter's `go.mod`. The SDK's OpenCensus dependencies can select an older parent in a small Go workspace, causing ambiguous imports of the API and RPC packages. Running `go mod tidy` inside the adapter alone can remove this requirement. After updating dependencies, check the diff and preserve the parent version and its checksums. Applications can run `go mod tidy` normally.

## Publish and consume

Import `github.com/gblgo/contrib/mq/rocketmq`. The CLI generates typed subscriptions for ordinary package functions at build time.

```go
type Order struct {
    Id string `json:"id"`
}

func publish(order Order) error {
    return rocketmq.Send("Orders", order.Id, order)
}

// @Consumer("Orders")
func reserve(order Order) error {
    return reserveOnce(order.Id)
}
```

Send accepts a stable business key and a JSON-encodable payload. Use `SendContext(ctx, topic, key, value)` for an explicit deadline. Synchronous `Send` inherits the HTTP handler or message consumer context on the current goroutine. The consumer scope ends before ACK, which uses its own timeout. Pass an explicit context to independently launched work. A timeout leaves the outcome uncertain. Retrying with the same business identifier requires consumer-side deduplication.

Use `func(ctx context.Context, order Order) error` when the handler needs the processing deadline or delivery metadata. `rocketmq.FromContext(ctx)` returns the message identifier, topic, keys and attempt number. A consumer-only app using a plain handler should keep a blank import of the adapter for `go mod tidy`. Register each topic once. For manual registration, call `Subscribe` or `SubscribeContext` during initialization and omit the annotation.

## Configuration

```yaml
gbl:
  mq:
    rocketmq:
      enabled: true
      endpoint: 127.0.0.1:8081
      topics: [Orders]
      group: Stock
      workers: 2
      timeout: 5s
      handler-timeout: 15s
      invisible-duration: 30s
```

- Create the normal topic and consumer group in a dedicated RocketMQ instance. Use `endpoint` for one Proxy or `endpoints` for a list. Transport settings follow the SDK process environment. For a local plaintext proxy set the process variable `rocketmq.client.enableSsl=false` before starting the process.
- `topics` lists permitted outbound topics. Omit it for consumer-only services. Omit `group` for producer-only services. A process uses one consumer group for its annotated topics. Each worker receives one delivery at a time. The default is one worker.
- Optional settings include `namespace`, `access-key` and `secret-key`. Provide both credentials together via `GBL_MQ_ROCKETMQ_ACCESS_KEY` and `GBL_MQ_ROCKETMQ_SECRET_KEY`. Keep secrets out of YAML committed to version control.
- `timeout` bounds startup waiting, publishing and ACK calls. Use a handler deadline below the invisibility duration, leaving a full timeout for ACK. The adapter accepts invisibility durations from 10 seconds through 12 hours. The broker can impose further limits.
- Consumption starts in the Boot Ready phase. Stopping prevents new polls and drains active handlers within the remaining shutdown budget. Use a context-aware handler for cooperative cancellation. A handler that ignores cancellation can continue running after its deadline.

Only successfully decoded deliveries whose handler returns nil before its deadline are acknowledged. Errors, panics and timeouts leave a message unconfirmed. The broker controls redelivery and dead-letter handling. A lost ACK can also cause a duplicate. Record the business operation and its deduplication key in one local transaction. The adapter does not promise exactly-once delivery or atomicity between a producer database write and publication.

Treat `Metadata.Attempt` as a diagnostic value. In a three-broker DLedger failover test, the new master redelivered an unacknowledged message with the original message ID and an attempt number of 1. Check the business key even on the first reported attempt.

## Multiple RocketMQ proxies

Set `endpoints` to distinct Proxy gRPC addresses in one cluster. Use either the list or the existing `endpoint`. This producer and its consumers use the same address list. Keep the consumer group and `@Consumer` on the receiving side.

```yaml
gbl:
  mq:
    rocketmq:
      enabled: true
      endpoints:
        - 127.0.0.1:8081
        - 127.0.0.1:8082
      topics: [GBL_Orders]
      timeout: 10s
```

The adapter gives one endpoint list to the SDK for each role. The SDK reconnects as needed. GBL submits each send once. Failover can delay delivery or cause transient errors. Check the outcome after a timeout, reuse the business key for any retry and deduplicate on consumption. GBL logs adapter startup and delivery warnings. The SDK retains its own internal logging.

Run `gbl run . --gbl.profiles.active=cluster` in both services of the [order and stock example](https://github.com/gblgo/examples/tree/main/microservices/rocketmq). Stop one proxy, submit a new order and verify that `/stock` eventually shows one deduction for it.

### Verify Broker failover

Use [RocketMQ Controller mode](https://rocketmq.apache.org/docs/deploymentOperations/03autofailover/) to manage the Broker role. GBL receives only Proxy addresses. In the [order and stock example](https://github.com/gblgo/examples/tree/main/microservices/rocketmq), RocketMQ 5.5.1 ran with two Proxies and three in-sync Brokers in one group. The NameServer hosted one Controller. It stayed online throughout.

With the consumer stopped, the producer received confirmation for order 88. After stopping the active Broker, `getSyncStateSet` showed a new master and a higher epoch. The restarted consumer processed 88 using the original ledger. Publishing 89 twice left three unique orders across four publications and stock at 997. Check `Stock event processed` for `applied=false` on a duplicate. The local ledger covers one consumer instance.
