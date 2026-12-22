# Stream Service

Каркас сервиса обработки метрик на Go.

Доступны `GET /healthz` и `GET /metrics`.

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
Сервис пока не использует Redis. Приём событий, статистическая аналитика и Kubernetes ещё не реализованы.
