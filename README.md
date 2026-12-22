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

Приём событий, Redis, статистическая аналитика и Kubernetes пока не реализованы.
