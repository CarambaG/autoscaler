# Autoscaler

`Autoscaler` — это предиктивный autoscaler для Kubernetes, написанный на Go. Проект предназначен для автоматического изменения количества реплик `Deployment` на основе текущей нагрузки CPU, краткосрочного прогноза и сезонных коэффициентов.

В отличие от простого реактивного масштабирования, autoscaler не только смотрит на текущее потребление CPU, но и пытается заранее оценить будущую нагрузку. Это позволяет быстрее реагировать на рост нагрузки и снижать риск перегрузки приложения.

## Возможности

* получение текущих CPU-метрик Pod через Kubernetes Metrics API;
* автоматическое определение Pod по selector указанного `Deployment`;
* прогнозирование CPU на заданный горизонт времени;
* сглаживание метрик с помощью EWMA;
* расчет тренда на основе взвешенной линейной регрессии;
* учет сезонности по дням недели и часам;
* поддержка праздничных и предпраздничных дней;
* ограничение минимального и максимального количества реплик;
* cooldown для scale up и scale down;
* stabilization window для безопасного уменьшения количества реплик;
* ограничение максимального шага масштабирования;
* запуск внутри Kubernetes-кластера или локально через `KUBECONFIG`;
* сборка Docker-образа.

## Как работает autoscaler

Общий цикл работы:

1. Autoscaler подключается к Kubernetes API.
2. Получает selector указанного `Deployment`.
3. Через Metrics API собирает текущую CPU-нагрузку всех Pod, относящихся к этому Deployment.
4. Сохраняет историю последних измерений.
5. После накопления минимального числа samples строит прогноз CPU.
6. Корректирует прогноз с учетом сезонного коэффициента.
7. Рассчитывает требуемое количество реплик.
8. Применяет политики масштабирования:

   * tolerance;
   * cooldown;
   * stabilization window;
   * max scale up/down step;
   * min/max replicas.
9. Обновляет количество реплик через Kubernetes Scale API.

## Архитектура проекта

```text
.
├── cmd/
│   └── autoscaler/
│       └── main.go
├── internal/
│   ├── calendar/
│   │   └── calendar.go
│   ├── config/
│   │   └── config.go
│   ├── controller/
│   │   └── controller.go
│   ├── history/
│   │   └── history.go
│   ├── kube/
│   │   └── kube.go
│   ├── predictor/
│   │   └── predictor.go
│   └── seasonality/
│       ├── default.go
│       └── seasonality.go
├── Dockerfile
├── go.mod
└── README.md
```

### Основные модули

| Модуль                 | Назначение                                                |
| ---------------------- | --------------------------------------------------------- |
| `cmd/autoscaler`       | Точка входа в приложение                                  |
| `internal/config`      | Загрузка и валидация конфигурации из переменных окружения |
| `internal/kube`        | Работа с Kubernetes API и Metrics API                     |
| `internal/controller`  | Основная логика reconcile-цикла и масштабирования         |
| `internal/history`     | Хранение истории CPU и рекомендаций по репликам           |
| `internal/predictor`   | Прогнозирование CPU на основе EWMA и линейной регрессии   |
| `internal/seasonality` | Учет сезонных коэффициентов нагрузки                      |
| `internal/calendar`    | Проверка праздничных и предпраздничных дней               |

## Требования

Для запуска проекта нужны:

* Go 1.25+;
* Kubernetes-кластер;
* установленный `metrics-server`;
* доступ к Kubernetes API;
* права на чтение `Deployment`, `PodMetrics` и изменение `scale` у Deployment.

## Запуск локально

Склонировать репозиторий:

```bash
git clone https://github.com/CarambaG/autoscaler.git
cd autoscaler
```

Указать kubeconfig, если он не находится по стандартному пути:

```bash
export KUBECONFIG=$HOME/.kube/config
```

Задать основные параметры:

```bash
export NAMESPACE=default
export DEPLOYMENT_NAME=my-web-app
export TARGET_CPU_MILLI_PER_POD=80
export MIN_REPLICAS=1
export MAX_REPLICAS=10
export POLL_INTERVAL=30s
export PREDICTION_HORIZON=2m
```

Запустить autoscaler:

```bash
go run ./cmd/autoscaler
```

## Запуск через Docker

Собрать образ:

```bash
docker build -t predictive-autoscaler:latest .
```

Запустить локально с kubeconfig:

```bash
docker run --rm \
  -e KUBECONFIG=/root/.kube/config \
  -e NAMESPACE=default \
  -e DEPLOYMENT_NAME=my-web-app \
  -e TARGET_CPU_MILLI_PER_POD=80 \
  -v "$HOME/.kube:/root/.kube:ro" \
  predictive-autoscaler:latest
```

## Конфигурация

Autoscaler настраивается через переменные окружения.

| Переменная                 | Значение по умолчанию | Описание                                                          |
| -------------------------- | --------------------: | ----------------------------------------------------------------- |
| `NAMESPACE`                |             `default` | Namespace, в котором находится Deployment                         |
| `DEPLOYMENT_NAME`          |          `my-web-app` | Имя масштабируемого Deployment                                    |
| `TARGET_CPU_MILLI_PER_POD` |                `80.0` | Целевое потребление CPU на одну реплику в millicores              |
| `POLL_INTERVAL`            |                 `30s` | Интервал между итерациями autoscaler                              |
| `PREDICTION_HORIZON`       |                  `2m` | Горизонт прогнозирования нагрузки                                 |
| `QUERY_TIMEOUT`            |                 `10s` | Timeout для запросов к Kubernetes API                             |
| `HISTORY_SIZE`             |                  `24` | Размер истории измерений                                          |
| `MIN_SAMPLES`              |                   `6` | Минимальное количество samples перед началом прогнозирования      |
| `EWMA_ALPHA`               |                `0.35` | Коэффициент сглаживания EWMA                                      |
| `REPLICA_TOLERANCE`        |                `0.10` | Допустимое отклонение, при котором масштабирование не выполняется |
| `SCALE_UP_COOLDOWN`        |                  `1m` | Минимальная пауза между увеличениями реплик                       |
| `SCALE_DOWN_COOLDOWN`      |                  `5m` | Минимальная пауза между уменьшениями реплик                       |
| `SCALE_DOWN_STABILIZATION` |                  `5m` | Окно стабилизации перед scale down                                |
| `MAX_SCALE_UP_STEP`        |                   `2` | Максимальное увеличение реплик за одну итерацию                   |
| `MAX_SCALE_DOWN_STEP`      |                   `1` | Максимальное уменьшение реплик за одну итерацию                   |
| `MIN_REPLICAS`             |                   `1` | Минимальное количество реплик                                     |
| `MAX_REPLICAS`             |                  `10` | Максимальное количество реплик                                    |
| `TIMEZONE`                 |                 `UTC` | Часовой пояс для расчета сезонности                               |
| `SEASONALITY_WEIGHT`       |                `0.40` | Вес сезонного коэффициента в итоговом прогнозе                    |
| `HOLIDAY_FACTOR`           |                `1.15` | Множитель нагрузки для праздничных дней                           |
| `PRE_HOLIDAY_FACTOR`       |                `1.10` | Множитель нагрузки для предпраздничных дней                       |
| `HOLIDAYS`                 |                 пусто | Список праздничных дней в формате `YYYY-MM-DD`, через запятую     |
| `SEASONALITY_FACTORS_JSON` |                 пусто | JSON-матрица сезонных коэффициентов размером `7x24`               |

## Пример настройки

```bash
export NAMESPACE=default
export DEPLOYMENT_NAME=taskmanager-deployment
export TARGET_CPU_MILLI_PER_POD=100
export MIN_REPLICAS=1
export MAX_REPLICAS=8
export POLL_INTERVAL=30s
export PREDICTION_HORIZON=2m
export TIMEZONE=Europe/Moscow
export HOLIDAYS=2026-01-01,2026-01-02,2026-01-07

go run ./cmd/autoscaler
```

## Сезонность

Сезонность позволяет учитывать типовые изменения нагрузки в зависимости от дня недели и часа. Например, в рабочие часы коэффициент может быть выше, а ночью ниже.

Если переменная `SEASONALITY_FACTORS_JSON` не задана, используется встроенная матрица коэффициентов.

Формат пользовательской матрицы:

```json
[
  [0.60, 0.60, 0.60, 0.60, 0.60, 0.65, 0.70, 0.75, 0.80, 0.85, 0.90, 0.95, 1.00, 1.00, 1.00, 1.00, 1.05, 1.10, 1.15, 1.10, 1.00, 0.90, 0.80, 0.70],
  [0.70, 0.70, 0.70, 0.70, 0.75, 0.80, 0.90, 1.00, 1.10, 1.15, 1.20, 1.15, 1.10, 1.05, 1.05, 1.10, 1.20, 1.30, 1.35, 1.30, 1.15, 1.00, 0.85, 0.75],
  [0.70, 0.70, 0.70, 0.70, 0.75, 0.80, 0.90, 1.00, 1.10, 1.15, 1.20, 1.15, 1.10, 1.05, 1.05, 1.10, 1.20, 1.30, 1.35, 1.30, 1.15, 1.00, 0.85, 0.75],
  [0.70, 0.70, 0.70, 0.70, 0.75, 0.80, 0.90, 1.00, 1.10, 1.15, 1.20, 1.15, 1.10, 1.05, 1.05, 1.10, 1.20, 1.30, 1.35, 1.30, 1.15, 1.00, 0.85, 0.75],
  [0.70, 0.70, 0.70, 0.70, 0.75, 0.80, 0.90, 1.00, 1.10, 1.15, 1.20, 1.15, 1.10, 1.05, 1.05, 1.10, 1.20, 1.30, 1.35, 1.30, 1.15, 1.00, 0.85, 0.75],
  [0.70, 0.70, 0.70, 0.70, 0.75, 0.80, 0.90, 1.00, 1.10, 1.15, 1.20, 1.15, 1.10, 1.05, 1.10, 1.20, 1.30, 1.40, 1.45, 1.35, 1.20, 1.00, 0.85, 0.75],
  [0.65, 0.65, 0.65, 0.65, 0.65, 0.70, 0.75, 0.80, 0.90, 1.00, 1.05, 1.05, 1.05, 1.00, 1.00, 1.00, 1.05, 1.10, 1.15, 1.10, 1.00, 0.90, 0.80, 0.70]
]
```

Порядок строк:

1. Sunday;
2. Monday;
3. Tuesday;
4. Wednesday;
5. Thursday;
6. Friday;
7. Saturday.

## Пример логов

Во время работы autoscaler выводит информацию о текущей нагрузке, прогнозе и принятом решении:

```text
currentCPU=240.0m trendPrediction=310.0m seasonalFactor=1.20 finalPrediction=334.8m currentReplicas=3 rawDesired=4 desired=4
scaled up: 3 -> 4
```

Если накоплено недостаточно данных для прогноза, будет выведено сообщение:

```text
warming up: samples=3/6
```

## Kubernetes RBAC

При запуске внутри кластера ServiceAccount должен иметь права на чтение Deployment, чтение PodMetrics и изменение scale у Deployment.

Пример минимального RBAC:

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: predictive-autoscaler
  namespace: default
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: predictive-autoscaler
  namespace: default
rules:
  - apiGroups: ["apps"]
    resources: ["deployments"]
    verbs: ["get", "list", "watch"]
  - apiGroups: ["apps"]
    resources: ["deployments/scale"]
    verbs: ["get", "update"]
  - apiGroups: ["metrics.k8s.io"]
    resources: ["pods"]
    verbs: ["get", "list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: predictive-autoscaler
  namespace: default
subjects:
  - kind: ServiceAccount
    name: predictive-autoscaler
    namespace: default
roleRef:
  kind: Role
  name: predictive-autoscaler
  apiGroup: rbac.authorization.k8s.io
```

## Сборка

```bash
go mod tidy
go build -o autoscaler ./cmd/autoscaler
```

## Docker image

Dockerfile использует multi-stage сборку:

1. На первом этапе собирается Go-бинарник.
2. На втором этапе бинарник копируется в минимальный distroless-образ.

```bash
docker build -t predictive-autoscaler:latest .
```

## Назначение проекта

Проект может использоваться как учебная или экспериментальная реализация предиктивного масштабирования в Kubernetes. Он показывает, как можно объединить текущие метрики, историю нагрузки, прогнозирование и политики безопасного масштабирования в одном контроллере.
