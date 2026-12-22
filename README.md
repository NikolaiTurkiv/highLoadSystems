# Stream Service

Каркас сервиса обработки метрик на Go.

Доступны `GET /healthz`, `GET /metrics` и `POST /analyze`.

Пример запроса

```sh
curl -X POST http://localhost:8080/analyze \
  -H 'Content-Type: application/json' \
  -d '{"timestamp":"2026-12-22T12:00:00Z","cpu":45,"rps":800}'
```

CPU задаётся в процентах от 0 до 100. Ответ содержит событие и средние CPU и RPS по последним 50 принятым событиям. До заполнения окна используются все принятые события. Порядок определяется обработкой запросов.

Локальный запуск

```sh
go run -mod=mod .
```

Контейнерная сборка

```sh
docker build -t stream-service .
docker run --rm -p 8080:8080 stream-service
```

Запуск окружения через Compose

```sh
docker compose up --build
```

Prometheus доступен на http://localhost:9090, Redis на порту 6379.
Сервис пока не использует Redis. Z-score и Kubernetes ещё не реализованы.
