# Highload Analytics Service

Сервис на Go для приёма потоковых IoT-метрик, асинхронной статистической аналитики, кэширования в Redis и экспорта метрик Prometheus. Проект включает конфигурацию Minikube, HPA, Ingress NGINX, Grafana, Alertmanager и нагрузочные сценарии Locust.

## Возможности

- `POST /api/v1/metrics` принимает JSON с полями `timestamp`, `cpu`, `rps`.
- Буферизованный channel и goroutine отделяют приём HTTP-запросов от вычислений.
- Rolling average и стандартное отклонение вычисляются по окну из 50 событий без сторонних ML-библиотек.
- Аномалия определяется по предыдущему полному окну при `|z| > 2`.
- Redis хранит последнюю метрику и аналитический снимок с TTL.
- Prometheus получает счётчики событий, latency, anomaly rate и глубину очереди.
- Kubernetes запускает две реплики; HPA изменяет их число от 2 до 5 при загрузке CPU выше 70 %.
- Graceful shutdown, health/readiness probes, pprof, structured logs и ограничения безопасности контейнера.

## Архитектура

![Схема архитектуры сервиса](docs/images/architecture.png)

Service обеспечивает обнаружение endpoints подов; HTTP-маршрутизацию и балансировку выполняет Ingress NGINX. Для читаемости на схеме опущены служебные связи: ServiceMonitor настраивает сбор `/metrics` Prometheus, Deployment управляет подами, а запись в Redis выполняет отдельный периодический cache writer.

Каждая реплика ведёт независимое rolling-окно для поступивших именно ей событий. Prometheus агрегирует счётчики всех реплик. Redis-кэш содержит последний записанный снимок одной из реплик; для строго глобальной аналитики в промышленной версии потребуется отдельный stateful-обработчик или потоковое хранилище.

## Структура

```text
cmd/server/             HTTP-сервис и graceful shutdown
cmd/qualitycheck/       Синтетическая оценка аналитики
internal/analytics/     Rolling average, z-score, валидация
internal/api/           HTTP API и middleware
internal/cache/         Redis-адаптер
internal/config/        Конфигурация через переменные окружения
internal/observability/ Prometheus-метрики
internal/processor/     Очередь, goroutines и запись кэша
deploy/kubernetes/      Deployment, Service, HPA, Ingress, ServiceMonitor
deploy/helm/            Values для Redis и kube-prometheus-stack
deploy/monitoring/      PrometheusRule и три Grafana-дашборда
load/                   Locust-сценарий
scripts/                Проверка, развёртывание и нагрузочные запуски
artifacts/              Фактические результаты и доказательства
docs/images/            Схема архитектуры сервиса
```

## Требования

Для разработки: Go 1.22+, Python 3 с PyYAML. Для локального стека: Docker, kubectl, Helm 3, Minikube. Нагрузочный тест использует Python и Locust.

## Проверка кода

```bash
go fmt ./...
go vet ./...
go test ./...
go test -race ./...  # в Linux с установленным GCC
mkdir -p artifacts/quality
go run ./cmd/qualitycheck -output artifacts/quality/synthetic.json
python3 scripts/render_dashboard_configmaps.py
python3 scripts/validate_project.py
```

Контрольный прогон на 5000 событий с seed 42 сохраняется в `artifacts/quality/synthetic.json`. Программа возвращает ненулевой код, если `detection accuracy` или `forecast accuracy` не превышает 70 % либо `false positive rate` достигает 10 %.

## Локальный запуск без Redis

```bash
REDIS_ENABLED=false go run ./cmd/server
curl http://localhost:8080/healthz
curl -X POST http://localhost:8080/api/v1/metrics \
  -H 'Content-Type: application/json' \
  -d '{"timestamp":"2026-01-01T12:00:00Z","cpu":55.5,"rps":1000}'
curl http://localhost:8080/analyze
curl http://localhost:8080/metrics
```

В Windows PowerShell переменную можно задать командой `$env:REDIS_ENABLED="false"`.

## Docker Compose

```bash
docker compose up --build -d
docker compose ps
docker compose logs --tail=100 app
curl http://localhost:8080/readyz
docker compose down
```

Контейнер использует многоэтапную сборку, запускается от UID 10001 и не требует записи в root filesystem. Фактический размер образа проверяется командой:

```bash
docker image inspect highload-service:local --format='{{.Size}}'
```

## API

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/api/v1/metrics` | Добавить событие в очередь; успешный ответ `202` |
| `GET` | `/api/v1/metrics/latest` | Последнее событие из кэша или локального состояния |
| `GET` | `/api/v1/analysis` | Текущий аналитический снимок |
| `GET` | `/analyze` | Псевдоним аналитического endpoint |
| `GET` | `/metrics` | Метрики Prometheus |
| `GET` | `/healthz` | Liveness |
| `GET` | `/readyz` | Readiness с проверкой Redis |
| `GET` | `/debug/pprof/` | Профилирование, если включено |

При переполнении очереди сервис возвращает `503`, увеличивает `highload_queue_dropped_total` и не теряет событие незаметно. Некорректный JSON и значения вне допустимых диапазонов возвращают `400`.

## Конфигурация

| Переменная | По умолчанию | Описание |
|---|---:|---|
| `HTTP_ADDR` | `:8080` | Адрес HTTP-сервера |
| `REDIS_ENABLED` | `true` | Использовать Redis |
| `REDIS_ADDR` | `localhost:6379` | Адрес Redis |
| `REDIS_DB` | `0` | Номер базы Redis |
| `CACHE_TTL` | `1s` | TTL кэшированных объектов |
| `CACHE_WRITE_INTERVAL` | `250ms` | Период записи последнего снимка |
| `EVENT_QUEUE_SIZE` | `4096` | Ёмкость очереди событий |
| `ANALYTICS_WINDOW` | `50` | Размер rolling-окна |
| `ANOMALY_THRESHOLD` | `2` | Порог абсолютного z-score |
| `SHUTDOWN_TIMEOUT` | `10s` | Таймаут graceful shutdown |
| `PPROF_ENABLED` | `true` | Включить pprof |

## Развёртывание в Minikube внутри Ubuntu

Скрипт рассчитан на Docker driver внутри виртуальной машины Ubuntu. Он не требует вложенного VirtualBox driver.

```bash
chmod +x scripts/*.sh
./scripts/deploy-minikube.sh
```

По умолчанию создаются 4 CPU и 6 ГБ RAM для Minikube. Можно изменить ресурсы:

```bash
MINIKUBE_CPUS=2 MINIKUBE_MEMORY=4g ./scripts/deploy-minikube.sh
```

Скрипт включает Ingress и metrics-server, собирает и загружает образ, разворачивает приложение и `kube-prometheus-stack`. Redis устанавливается из OCI-чарта `oci://registry-1.docker.io/bitnamicharts/redis`; в `deploy/helm/redis-values.yaml` явно выбран образ `bitnamilegacy/redis`, лимит `maxmemory 256mb` и политика `allkeys-lru`.

Для доступа через Ingress узнайте IP Minikube и NodePort контроллера:

```bash
minikube ip
kubectl -n ingress-nginx get service ingress-nginx-controller
```

Добавьте полученный IP в `/etc/hosts`:

```text
<MINIKUBE_IP> highload.local
```

В проверенной виртуальной машине использовались адрес `192.168.49.2` и NodePort `32615`, поэтому endpoint приёма метрик был доступен как `http://highload.local:32615/api/v1/metrics`. На новой установке NodePort может отличаться: подставьте порт `80/TCP` из вывода Service контроллера. Ingress публикует `/api/v1/`, `/analyze`, `/metrics` и корневой путь `/`.

Альтернатива для smoke-тестов и доступа к интерфейсам без изменения `/etc/hosts`:

```bash
./scripts/port-forward.sh
```

Будут доступны приложение на `localhost:8080`, Grafana на `localhost:3000`, Prometheus на `localhost:9090`, Alertmanager на `localhost:9093`. Пароль Grafana для локальной лаборатории: `admin / admin`; для других сред его необходимо заменить. Для нагрузочных испытаний предпочтителен Ingress: `kubectl port-forward` может остаться привязанным к одной реплике и не обеспечить корректную балансировку между подами.

## Нагрузочные тесты

```bash
python3 -m venv .venv
source .venv/bin/activate
pip install -r load/requirements.txt

# 500 RPS, 5 минут, smoke-тест через port-forward
TARGET_HOST=http://localhost:8080 LOAD_LABEL=500rps ./scripts/run-load-test.sh 500 300

# Основной тест: 1000 RPS, 5 минут, через Ingress
TARGET_HOST=http://highload.local:32615 LOAD_LABEL=1000rps-ingress ./scripts/run-load-test.sh 1000 300

# Дополнительный тест: 1500 RPS, 5 минут, через Ingress
TARGET_HOST=http://highload.local:32615 LOAD_LABEL=1500rps-ingress ./scripts/run-load-test.sh 1500 300
```

Каждый Locust-пользователь отправляет один запрос в секунду, а load shape задаёт число пользователей равным целевому RPS. Фактический RPS и latency определяются только по итоговой статистике, а не по заданному числу пользователей. CSV, HTML, журнал Locust, параметры запуска и доступная история HPA сохраняются в `artifacts/load/`.

## Методика аналитики

Для предыдущего полного окна из `N=50` значений вычисляются среднее `μ` и population standard deviation `σ`. Для нового значения `x`: `z = |x-μ|/σ`; событие аномально при `z > 2`. Текущее событие добавляется в окно только после классификации. При нулевой дисперсии любое отличие от константного базового окна считается аномалией, а z-score ограничивается конечным числом для корректного JSON.

Прогнозом является среднее предыдущего окна. Forecast accuracy в синтетическом тесте рассчитывается как среднее `100 * max(0, 1 - |prediction-actual|/actual)` для неаномальных событий после прогрева. Detection accuracy равна `(TP+TN)/all`, а false positive rate — `FP/(FP+TN)`. Precision, recall и confusion matrix также сохраняются, чтобы не смешивать разные определения «точности».
