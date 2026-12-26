# Stream Service

Сервис на Go принимает поток событий с CPU и RPS, вычисляет скользящее среднее, прогноз и аномалии, сохраняет состояние в Redis и публикует метрики для Prometheus.

## HTTP API

| Метод и путь | Назначение |
| --- | --- |
| `GET /healthz` | Проверка доступности сервиса |
| `POST /analyze` | Обработка события и возврат результата анализа |
| `GET /analyze/latest` | Последний сохранённый результат |
| `GET /metrics` | Метрики Prometheus |

Пример запроса:

```sh
curl -X POST http://localhost:8080/analyze \
  -H 'Content-Type: application/json' \
  -d '{"timestamp":"2026-12-26T12:00:00Z","cpu":45,"rps":800}'
```

Поля `timestamp`, `cpu` и `rps` обязательны. CPU задаётся от 0 до 100, RPS — неотрицательное число. Ответ содержит исходное событие, среднее, результат обнаружения аномалии и прогноз.

## Обработка событий

События поступают в очередь и обрабатываются последовательно. Redis хранит скользящее окно до 50 событий; чтение предыдущего окна и добавление нового выполняются одной Lua-операцией. После накопления 50 предыдущих событий сервис рассчитывает среднее и прогноз RPS. Аномалия определяется, если абсолютный z-score CPU или RPS больше 2. До готовности окна `anomaly.ready` равен `false`.

Последний результат хранится в Redis пять минут. Если результата ещё нет, `GET /analyze/latest` возвращает `404`. Ошибка обработки или недоступность Redis может привести к ответу `503` на `POST /analyze`.

## Переменные окружения

| Переменная | Значение по умолчанию | Назначение |
| --- | --- | --- |
| `PORT` | `8080` | HTTP-порт сервиса |
| `REDIS_ADDR` | `localhost:6379` | Адрес Redis |
| `REDIS_PASSWORD` | пусто | Пароль Redis |
| `ENABLE_PPROF` | выключено | Включает pprof на `127.0.0.1:6060` |

## Проверка и локальный запуск

Запуск тестов:

```sh
go test ./...
```

Для запуска приложения вместе с Redis и Prometheus:

```sh
docker compose up --build
```

После запуска приложение доступно на `http://localhost:8080`, Prometheus — на `http://localhost:9090`. В Compose Redis работает без пароля и сохраняет данные в Docker volume.

## Развёртывание в Minikube

Команды выполняются из корня проекта. Требуются установленные Docker, Minikube, `kubectl` и Helm.

```sh
minikube start
minikube addons enable metrics-server
docker build -t stream-service:local .
minikube image load stream-service:local
kubectl --context minikube apply -f deploy/k8s/00-namespace.yaml
```

Развёртывание Redis, Ingress и приложения выполняется следующими командами:

```sh
helm upgrade --install redis oci://registry-1.docker.io/bitnamicharts/redis \
  --version 23.1.1 --namespace stream --kube-context minikube \
  -f deploy/helm/redis-values.yaml --wait --timeout 5m

helm upgrade --install nginx-ingress oci://ghcr.io/nginx/charts/nginx-ingress \
  --version 2.9.2 --namespace nginx-ingress --create-namespace \
  --kube-context minikube -f deploy/helm/nginx-values.yaml \
  --wait --timeout 5m

kubectl --context minikube apply -f deploy/k8s/
kubectl --context minikube -n stream rollout status deployment/stream-service \
  --timeout=180s
```

Для локального доступа к приложению используется port-forward. Процесс необходимо оставить запущенным в отдельном терминале на время последующих запросов:

```sh
kubectl --context minikube -n stream \
  port-forward svc/stream-service 8081:8080
```

Доступность сервиса проверяется командой:

```sh
curl -fsS http://127.0.0.1:8081/healthz
```

## Нагрузочные сценарии Locust

Сценарий находится в `loadtest/locustfile.py`. Команды используют исполняемый файл Locust из `/tmp/stream-locust`. При другом расположении файла путь в командах необходимо изменить. Параметр `--users` задаёт число виртуальных пользователей; фактический RPS зависит от скорости ответа сервиса и указывается в результатах Locust.

Для сохранения CSV-файлов используется отдельная папка:

```sh
mkdir -p "$HOME/Desktop/mifi files"

/tmp/stream-locust/bin/locust -f loadtest/locustfile.py --headless \
  --host http://127.0.0.1:8081 --users 500 --spawn-rate 50 --run-time 5m \
  --csv "$HOME/Desktop/mifi files/stream-500-users"

/tmp/stream-locust/bin/locust -f loadtest/locustfile.py --headless \
  --host http://127.0.0.1:8081 --users 1000 --spawn-rate 50 --run-time 5m \
  --csv "$HOME/Desktop/mifi files/stream-1000-users"

LOCUST_ANOMALY_EVERY=10 /tmp/stream-locust/bin/locust \
  -f loadtest/locustfile.py --headless \
  --host http://127.0.0.1:8081 --users 10 --spawn-rate 10 --run-time 2m \
  --csv "$HOME/Desktop/mifi files/stream-anomalies"
```

Для каждого прогона Locust создаёт файлы `_stats.csv`, `_stats_history.csv`, `_failures.csv` и `_exceptions.csv`. Итоговые показатели содержатся в `_stats.csv`, временные ряды — в `_stats_history.csv`, сведения об ошибках и исключениях — в `_failures.csv` и `_exceptions.csv`.

## Мониторинг и профилирование

Стек Prometheus, Grafana и Alertmanager устанавливается через Helm. При отсутствии Helm-репозитория `prometheus-community` он регистрируется один раз:

```sh
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
```

После регистрации репозитория стек устанавливается, а настройки проекта применяются командами:

```sh
helm upgrade --install monitoring prometheus-community/kube-prometheus-stack \
  --namespace monitoring --create-namespace --kube-context minikube \
  -f deploy/helm/monitoring-values.yaml --wait --timeout 10m
kubectl --context minikube apply -f deploy/monitoring/
```

Локальный доступ к Prometheus, Grafana и Alertmanager обеспечивается отдельным port-forward для каждого компонента. Каждый процесс должен оставаться запущенным:

```sh
kubectl --context minikube -n monitoring \
  port-forward svc/monitoring-kube-prometheus-prometheus 9090:9090
kubectl --context minikube -n monitoring \
  port-forward svc/monitoring-grafana 3000:80
kubectl --context minikube -n monitoring \
  port-forward svc/monitoring-kube-prometheus-alertmanager 9093:9093
```

Grafana содержит дашборды «Stream Service — обзор», «Stream Service — Redis и обработка» и «Stream Service — Kubernetes». Правило `HighAnomalyRate` срабатывает, когда за минуту зарегистрировано больше пяти аномалий.

При `ENABLE_PPROF=true` pprof принимает подключения только на loopback-интерфейсе контейнера, порт 6060. Для получения профиля используется `kubectl port-forward` к Pod приложения и утилита `go tool pprof`.

## Проверка вытеснения ключей Redis

Redis в Kubernetes настроен на лимит 64 МБ и политику `volatile-lru`. Скрипт создаёт временные ключи с TTL, проверяет рост `evicted_keys` и сохранность общего окна анализа, затем удаляет свои тестовые ключи:

```sh
KUBECTL_CONTEXT=minikube sh loadtest/check-redis-eviction.sh
```

Скрипт читает пароль из Kubernetes Secret `redis` и не выводит его.
