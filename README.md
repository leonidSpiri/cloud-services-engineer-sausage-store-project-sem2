# Sausage Store

![image](https://user-images.githubusercontent.com/9394918/121517767-69db8a80-c9f8-11eb-835a-e98ca07fd995.png)


## Technologies used

* Frontend – TypeScript, Angular.
* Backend  – Java 16, Spring Boot, Spring Data.
* Database – H2.

## Installation guide
### Backend

Install Java 16 and maven and run:

```bash
cd backend
mvn package
cd target
java -jar sausage-store-0.0.1-SNAPSHOT.jar
```

### Frontend

Install NodeJS and npm on your computer and run:

```bash
cd frontend
npm install
npm run build
npm install -g http-server
sudo http-server ./dist/frontend/ -p 80 --proxy http://localhost:8080
```

Then open your browser and go to [http://localhost](http://localhost)


## Что было сделано

В проект добавлены Dockerfile для всех сервисов, CI/CD через GitHub Actions, Flyway-миграции, Helm-чарт для Kubernetes и манифесты инфраструктуры.

Основные изменения:

- собраны Docker-образы `backend`, `frontend`, `backend-report`;
- frontend собирается multi-stage Dockerfile: сначала Angular build, потом статика копируется в nginx;
- исправлена сборка `backend-report`;
- добавлены Flyway-миграции для PostgreSQL;
- описан общий Helm-чарт `sausage-store`;
- добавлены Kubernetes-манифесты для PostgreSQL и MongoDB с PVC;
- добавлен `backend-report` chart;
- доработан frontend chart: nginx config, Service, Ingress, TLS;
- добавлены стратегии деплоя: `RollingUpdate` для backend и `Recreate` для backend-report;
- добавлена Job для создания пользователя и базы в MongoDB;
- настроен GitHub Actions pipeline.

## Docker

Backend собирается в multi-stage Dockerfile. Далее образ публикуется в Docker Hub.

Frontend тоже собирается в два этапа:

1. `node:10.24.1-buster-slim` устанавливает зависимости и собирает Angular.
2. `nginx:1.25-alpine` отдаёт собранную статику.

Nginx использует шаблон:

```text
frontend/nginx.conf.template
```

В Kubernetes nginx-конфиг дополнительно создаётся через Helm `ConfigMap`. Он проксирует `/api` в backend service.

Go Backend-report сервис собирается в `golang:1.20-alpine`, затем бинарник копируется в маленький `alpine:3.19`.

## Миграции PostgreSQL

Миграции лежат в:

```text
backend/src/main/resources/db/migration
```

Добавлены четыре файла:

```text
V001__create_tables.sql
V002__change_schema.sql
V003__insert_data.sql
V004__create_index.sql
```

Flyway включён в `backend/src/main/resources/application.properties`:

```properties
spring.flyway.enabled=true
spring.flyway.baseline-on-migrate=true
spring.flyway.locations=classpath:db/migration
```

При старте backend подключается к PostgreSQL и применяет миграции автоматически.

## CI/CD

Workflow лежит в `.github/workflows/deploy.yaml`

Pipeline запускается при push в `main`.

### Secrets GitHub Actions

Для работы pipeline нужны секреты:

```text
DOCKER_USER
DOCKER_PASSWORD
NEXUS_HELM_REPO
NEXUS_HELM_REPO_USER
NEXUS_HELM_REPO_PASSWORD
SAUSAGE_STORE_NAMESPACE
KUBE_CONFIG
```

### Job `build_and_push_to_docker_hub`

Эта job собирает и публикует три Docker-образа:

```text
lspiridonov/sausage-backend
lspiridonov/sausage-frontend
lspiridonov/sausage-backend-report
```

Каждый образ получает два тега `latest` и `<github.sha>`

Тег `<github.sha>` используется в деплое. Так проще понять, какой commit сейчас работает в кластере.

### Job `add_helm_chart_to_nexus`

Эта job проверяет и упаковывает Helm chart:

```bash
helm lint ./sausage-store-chart
helm template sausage-store ./sausage-store-chart --debug
helm package ./sausage-store-chart
```

Версия чарта формируется из номера запуска GitHub Actions:

```text
0.1.<github.run_number>-<github.run_attempt>
```

### Job `deploy_helm_chart_to_kubernetes`

Эта job:

- устанавливает Helm;
- устанавливает kubectl;
- добавляет Nexus как Helm repository;
- настраивает kubeconfig;
- рендерит chart перед деплоем;
- выполняет `helm upgrade --install`.

Образы прокидываются в chart через `--set`:

```bash
--set backend.image="${BACKEND_IMAGE}:${GITHUB_SHA}"
--set frontend.image="${FRONTEND_IMAGE}:${GITHUB_SHA}"
--set backend-report.image="${BACKEND_REPORT_IMAGE}:${GITHUB_SHA}"
```

## Helm chart

Основной chart находится в папке:

```text
sausage-store-chart
```

Структура:

```text
sausage-store-chart
├── Chart.yaml
├── values.yaml
└── charts
    ├── backend
    ├── backend-report
    ├── frontend
    └── infra
```

Корневой `Chart.yaml` описывает общий chart приложения:

```yaml
apiVersion: v2
type: application
name: sausage-store
version: 0.1.0
appVersion: "latest"
```

Сабчарты подключены через `dependencies`:

```yaml
dependencies:
  - name: backend
    version: 0.1.0
  - name: backend-report
    version: 0.1.0
  - name: frontend
    version: 0.1.0
  - name: infra
    version: 0.1.0
```

## `values.yaml`

`values.yaml` - главный файл настроек. Пользователь чарта меняет параметры здесь, а шаблоны берут значения через `.Values`.

### Стратегия backend:

```yaml
strategy:
  type: RollingUpdate
  rollingUpdate:
    maxUnavailable: 0
    maxSurge: 1
```

При обновлении Kubernetes сначала создаёт новый pod, а старый убирает после готовности нового.

### Liveness probe:

```yaml
livenessProbe:
  httpGet:
    path: /actuator/health
    port: 8080
```

Kubernetes ходит на `/actuator/health`. Если приложение перестаёт отвечать, pod будет перезапущен.

## Сабчарт `frontend`

Путь:

```text
sausage-store-chart/charts/frontend
```


### `templates/deployment.yaml`

Создаёт Deployment frontend.

Что делает:

- запускает контейнер nginx с образом frontend;
- монтирует nginx-конфиг из ConfigMap;
- задаёт resources;
- добавляет labels Helm/Kubernetes.

### `templates/service.yaml`

Создаёт ClusterIP Service для frontend.

Ingress не ходит напрямую в pod. Он обращается в Service, а Service выбирает pod по label:

```yaml
selector:
  app: "{{ .Release.Name }}-{{ .Chart.Name }}"
```

### `templates/ingress.yaml`

Создаёт внешний вход в приложение.

Host:

```text
front-lspiridonov.2sem.students-projects.ru
```

## Сабчарт `backend`

Путь:

```text
sausage-store-chart/charts/backend
```


### `templates/secret.yaml`

Создаёт Secret:

```yaml
postgres_password
mongo_uri
```

Эти значения попадают в контейнер как env-переменные:

```text
SPRING_DATASOURCE_PASSWORD
SPRING_DATA_MONGODB_URI
```

### `templates/deployment.yaml`

Создаёт Deployment backend.

Важные части:

- `RollingUpdate` обновляет pod без полного простоя;
- `SPRING_DATASOURCE_URL`, `SPRING_DATASOURCE_USERNAME`, `SPRING_DATASOURCE_PASSWORD` настраивают PostgreSQL;
- `SPRING_DATA_MONGODB_URI` настраивает MongoDB;
- `SPRING_CLOUD_VAULT_ENABLED=false` отключает Vault;
- `MANAGEMENT_HEALTH_VAULT_ENABLED=false` отключает Vault health indicator;
- `livenessProbe` проверяет `/actuator/health`;
- `resources` ограничивают CPU и memory под quota namespace.

В этом же файле описан `VerticalPodAutoscaler`:

```yaml
apiVersion: autoscaling.k8s.io/v1
kind: VerticalPodAutoscaler
```

Он привязан к backend Deployment:

```yaml
targetRef:
  apiVersion: apps/v1
  kind: Deployment
  name: "{{ .Release.Name }}-{{ .Chart.Name }}"
```

### `templates/service.yaml`

Создаёт ClusterIP Service backend на порту `8080`.

Frontend nginx обращается к нему по имени `sausage-store-backend-service`

## Сабчарт `backend-report`

Путь:

```text
sausage-store-chart/charts/backend-report
```

### `templates/configmap.yaml`

Создаёт ConfigMap:

```yaml
PORT: "8080"
```

Сервис читает переменную `PORT` и слушает этот порт.

### `templates/secret.yaml`

Создаёт Secret:

```yaml
DB: mongodb://reports:reportspassword@mongodb:27017/sausage-store?authSource=sausage-store
```

### `templates/deployment.yaml`

Создаёт Deployment backend-report.

В контейнер передаются:

```text
PORT
DB
```

### `templates/service.yaml`

Создаёт ClusterIP Service на порту `8080`.

### `templates/hpa.yaml`

Создаёт HorizontalPodAutoscaler.

Он масштабирует backend-report:

```yaml
minReplicas: 1
maxReplicas: 3
averageUtilization: 75
```

## Сабчарт `infra`

Путь:

```text
sausage-store-chart/charts/infra
```

Здесь лежат PostgreSQL, MongoDB и Job для подготовки пользователя MongoDB.

### `templates/postgresql.yaml`

Файл создаёт три ресурса:

- `Secret`;
- `StatefulSet`;
- `Service`.

Secret хранит:

```text
POSTGRES_DB
POSTGRES_USER
POSTGRES_PASSWORD
```

StatefulSet запускает PostgreSQL. Для базы выбран StatefulSet, а не Deployment, потому что PostgreSQL хранит состояние.

Данные сохраняются в PVC:

```yaml
volumeClaimTemplates:
  - metadata:
      name: "postgresql-data"
```

### `templates/mongodb.yaml`

Файл создаёт:

- `Secret`;
- `StatefulSet`;
- `Service`.

Secret хранит root-доступ MongoDB:

```text
MONGO_INITDB_ROOT_USERNAME
MONGO_INITDB_ROOT_PASSWORD
MONGO_INITDB_DATABASE
```

MongoDB тоже запускается через StatefulSet и получает PVC:

```text
mongodb-data
```

### `templates/mongodb-init-job.yaml`

Этот файл нужен, чтобы автоматически создать пользователя MongoDB для отчётов.

Файл создаёт:

- Secret `mongodb-reports-secret`;
- Job `{{ .Release.Name }}-mongodb-init`.

Job запускается как Helm hook:

```yaml
helm.sh/hook: "post-install,post-upgrade"
helm.sh/hook-weight: "5"
helm.sh/hook-delete-policy: "before-hook-creation"
```

## Resources и quota

В namespace есть ограничения по ресурсам. Из-за этого requests и limits заданы во всех workload:

- frontend;
- backend;
- backend-report;
- PostgreSQL;
- MongoDB;
- MongoDB init Job.

Текущие значения подобраны так, чтобы базовый набор pod помещался в quota и оставался запас на HPA и hook Job.
