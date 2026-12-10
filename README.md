# Trip Service

Сервис управления поездками и сбора координат водителей на Go.

## Конфигурация и запуск

Сервис настраивается через переменные окружения (значения локального окружения генерируются в `.env` командой `tripgoctl environment start`):

| Переменная | Описание | По умолчанию |
|---|---|---|
| `HTTP_ADDR` | Адрес и порт HTTP-сервера | `:8080` |
| `DATABASE_URL` | Строка подключения к PostgreSQL | *(обязательно)* |
| `LOG_LEVEL` | Уровень логирования (`debug`, `info`, `warn`, `error`) | `info` |
| `SHUTDOWN_TIMEOUT` | Таймаут корректной остановки сервиса | `10s` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Адрес OTLP-коллектора для трейсов и метрик | `localhost:4318` |
| `POSITION_CHECK_INTERVAL` | Период тикера сканера (пауза между повторными пушами) | `30s` |
| `POSITION_STALE_AFTER` | Время без координат, после которого поездка считается устаревшей | `60s` |
| `POSITION_WORKERS` | Количество воркеров в пуле | `4` |
| `POSITION_QUEUE_SIZE` | Размер ограниченной очереди задач | `100` |
| `PUSH_HTTP_URL` | Базовый URL Push Service (из `.env`) | `http://localhost:8081` |
| `PUSH_REQUEST_TIMEOUT` | Таймаут запроса в Push Service | `1s` |

```zsh
tripgoctl cluster start
tripgoctl environment start 
tripgoctl connect
set -a; source .env; set +a
make migrate
make run
```

## Опрос устаревших поездок

### Схема работы

```text
PostgreSQL (trips) --> Сканер (Ticker) --> Очередь (chan) --> Воркеры (Pool) --> Push Service
                                                ^
                                                |  (отмена при приходе координаты)
                                     POST /trips/{id}/positions
```

1. **Сканер:** одна горутина с тикером раз в `POSITION_CHECK_INTERVAL` выбирает активные поездки, по которым координат не было дольше `POSITION_STALE_AFTER` (считается в SQL по индексу `idx_trips_active_stale`).
2. **Очередь:** буферизованный канал ёмкостью `POSITION_QUEUE_SIZE` с дедупликацией в памяти (`inFlight`), чтобы одна поездка не попадала в очередь дважды. Если приходит координата, поездка снимается с опроса.
3. **Воркеры и Push Service:** фиксированный пул из `POSITION_WORKERS` горутин читает задачи из канала и отправляет `REQUEST_POSITION` в Push Service с таймаутом `PUSH_REQUEST_TIMEOUT`.

### Что происходит при исчерпании очереди

Запись в очередь выполняется неблокирующим `select` с веткой `default`. Если очередь заполнена (`POSITION_QUEUE_SIZE` достигнут), задача отбрасывается (`dropped`), сканер не блокируется и продолжает работу, инкрементируются метрики `tripgo.stale_checks{result="dropped"}` и `tripgo.position_requests{result="dropped"}`, а в лог пишется предупреждение (`Warn`). Поездка повторно попадёт в выборку на следующем тике сканера.

## Лабораторная работа 4

### gRPC-транспорт
Сервис слушает `GRPC_ADDR` (по умолчанию `:9091`) параллельно с HTTP. Оба транспорта работают над одними usecase, бизнес-логика не дублирована.

Методы:
| Метод | Описание |
|---|---|
| `CreateTrip` | создать поездку |
| `GetTrip` | получить поездку по id |
| `FinishTrip` | завершить поездку |
| `AddPosition` | сохранить координату |
| `ListPositions` | список координат с фильтром `from/to/limit` |
| `WatchTripPositions` (★) | server-streaming подписка на координаты |

Включены: health (`grpc.health.v1`), reflection (работает `grpcurl` без `.proto`), 4 interceptor'а: recover, tracing, logging, metrics.

### Маппинг ошибок
| Доменная ошибка | gRPC код | HTTP код |
|---|---|---|
| ValidationError | INVALID_ARGUMENT | 400 |
| ErrTripNotFound | NOT_FOUND | 404 |
| ErrTripCompleted | FAILED_PRECONDITION | 409 |
| ErrDriverBusy | ALREADY_EXISTS | 409 |
| прочее | INTERNAL | 500 |

### Kafka
**Producer** публикует `TripCompletedEvent` в топик `trip.events.v1` при успешном `FinishTrip` (и по HTTP, и по gRPC — через декоратор). Формат JSON, ключ `trip_id`, заголовки `event_type`, `event_id`, `content-type`. Ошибка публикации логируется `Error` и учитывается в метрике `tripgo.events.published{result="error"}`, но не откатывает завершённую поездку.

**Consumer** читает `CreateTripCommand` из `trip.commands.v1` (группа `trip-service`). Оффсеты коммитятся вручную после обработки. Идемпотентность через таблицу `processed_commands` в одной транзакции с созданием поездки.

**DLQ** `trip.commands.v1.dlq` — сюда уезжают битые JSON, невалидные поля, доменные и инфраструктурные ошибки. 6 заголовков: `dlq.reason`, `dlq.error`, `dlq.original_topic`, `dlq.original_partition`, `dlq.original_offset`, `dlq.occurred_at`. Ретраев нет.

### Где теряется событие
`TripCompletedEvent` публикуется **после** commit транзакции `FinishTrip`. Если publish падает (брокер недоступен, истёк `BROKER_WRITE_TIMEOUT`) — событие теряется: клиент получил `200`, поездка в БД, но сообщения в топике нет. Закрывается в работе 5 через transactional outbox.

### HTTP vs gRPC для push-гейтвея
По умолчанию `PUSH_TRANSPORT=grpc`. Переключение через переменную окружения — обе реализации удовлетворяют одному интерфейсу, usecase и воркер не меняются. HTTP-реализация оставлена для обратной совместимости с тестами лабы 3.

### Команды
```bash
make generate          # OpenAPI + protobuf + моки
grpcurl -plaintext localhost:9091 list
grpcurl -plaintext -d '{"trip_id":"'$TRIP_ID'"}' localhost:9091 tripgo.trip.v1.TripService/GetTrip
rpk topic consume trip.events.v1 --num 1 --brokers "$BROKER_BROKERS"
rpk topic consume trip.commands.v1.dlq --num 1 --brokers "$BROKER_BROKERS"