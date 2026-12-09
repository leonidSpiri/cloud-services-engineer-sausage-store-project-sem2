> [!IMPORTANT]
> Вся работа за третий семестр велась в GitLab.
> **[Рабочий репозиторий проекта в GitLab](https://cloud-services-engineer.gitlab.students-projects.ru/s1889739/sausage-store)**

# Sausage Store

## Проект № 1. Инфраструктура в Яндекс Облаке

В [infra/](infra/) описал сеть, подсеть, группы безопасности и две ВМ в каталоге `default`: `vm-dev` и `vm-prod`. Настроил правила для SSH и Vault. Для Terraform настроил HTTP backend и сохранил состояние в [GitLab Terraform State](https://cloud-services-engineer.gitlab.students-projects.ru/s1889739/sausage-store/-/terraform).

В [GitLab CI](.gitlab-ci.yml) настроил `plan`, `apply` и `destroy`. Перед развёртыванием запустил Checkov и включил `soft-fail`, чтобы замечания проверки не блокировали пайплайн. В [конфигурацию Checkov](infra/.checkov.yml) добавил свою проверку меток ВМ. После `apply` запустил [Terratest](infra/test/). Тестами проверил доступность ВМ и правила группы безопасности `vm-prod`. Ошибка Terratest приводила к падению задания.

Перед повторным развёртыванием удалил инфраструктуру через GitLab CI. Затем запустил [пайплайн #24582](https://cloud-services-engineer.gitlab.students-projects.ru/s1889739/sausage-store/-/pipelines/24582) с `OPERATION=terraform` и `TF_ACTION=apply`. План показал шесть добавлений, и `apply` создал все шесть ресурсов.

## Проект № 2. Установка Vault через Ansible

В [ansible/](ansible/) добавил инвентарь для `vm-dev` и разделил работу на две роли. В роли `docker` установил Docker, а в роли `vault` запустил Vault 2.1.2 в контейнере в dev-режиме.

В GitLab настроил переменные для Ansible:

- В `VAULT_HOST` указал публичный IP `vm-dev` из вывода Terraform. После пересоздания ВМ обновил адрес и проверенный ключ хоста в `VAULT_SSH_KNOWN_HOSTS`.
- В `VAULT_SSH_PRIVATE_KEY` сохранил SSH-ключ пользователя `ubuntu` как переменную типа File.
- В `VAULT_DEV_ROOT_TOKEN_ID` сохранил root-токен как **Masked and hidden**. Через `VAULT_PG_USER`, `VAULT_PG_PASSWORD` и `VAULT_MONGO_URI` передал параметры баз в плейбук.

В GitLab запустил пайплайн на `main` с `OPERATION=vault`. Проверил, что Vault запустился и разблокировался автоматически в dev-режиме. Через Ansible записал в `kv/sausage-store` три ключа:

- `spring.datasource.username`
- `spring.datasource.password`
- `spring.data.mongodb.uri`

Подключился к Vault через SSH-туннель и вошёл методом **Token**. Для проверки указал [адрес Vault UI](http://89.169.153.214:8200/ui/). Проверил, что [страница состояния](http://89.169.153.214:8200/v1/sys/health) ответила `HTTP 200` без авторизации. На скриншоте секрета оставил видимыми только имена ключей.

![Обзор Vault после входа](docs/screenshots/vault-dashboard.jpg)

![Ключи в kv/sausage-store со скрытыми значениями](docs/screenshots/vault-sausage-store.jpg)

## Проект № 3. Деплой через Argo CD

### Сборка образов в GitLab

Сначала попробовал обычную сборку через Docker на общем shell-runner. Для backend использовал такую команду. Для frontend и backend-report запускал сборку из их каталогов.

```bash
printf '%s' "$DOCKER_PASSWORD" | docker login --username "$DOCKER_USER" --password-stdin
docker build --build-arg "VERSION=$CI_COMMIT_SHA" --push \
  -t "$DOCKERHUB_NAMESPACE/sausage-backend:latest" \
  -t "$DOCKERHUB_NAMESPACE/sausage-backend:$CI_COMMIT_SHA" ./backend/
```

В [задании #41928](https://cloud-services-engineer.gitlab.students-projects.ru/s1889739/sausage-store/-/jobs/41928) вошёл в Docker Hub, но при сборке получил `permission denied` на `/var/run/docker.sock`. Изменить права на общем раннере я не мог, поэтому перевёл сборку на Kaniko. Он собирал образы по тем же Dockerfile внутри задания без доступа к Docker-демону.

![Ошибка доступа к Docker API на shell-runner](docs/screenshots/docker-build-error.png)

В [пайплайне #24583](https://cloud-services-engineer.gitlab.students-projects.ru/s1889739/sausage-store/-/pipelines/24583) запустил три параллельные сборки на раннере с тегом `docker` и опубликовал образы в Docker Hub с тегом `CI_COMMIT_SHA`. Пароль Docker Hub передал через CI/CD Variables. После сборки запустил [package-helm-chart](https://cloud-services-engineer.gitlab.students-projects.ru/s1889739/sausage-store/-/jobs/41949). В задании подставил теги образов в значения Helm, проверил чарт и опубликовал версию `0.1.41949` в Nexus.

### Helm-чарт

В [sausage-store-chart/](sausage-store-chart/) собрал четыре сабчарта и вынес параметры в [values.yaml](sausage-store-chart/values.yaml):

- **frontend.** Настроил Nginx для выдачи Angular-статики и проксирования `/api` на backend. Добавил Service и Ingress с TLS для учебного домена.
- **backend.** Добавил Service и настроил подключение Spring Boot к PostgreSQL и MongoDB. Подключил [миграции Flyway](backend/src/main/resources/db/migration), настроил `RollingUpdate` и проверки запуска, готовности и доступности. В Kubernetes передал параметры баз через ConfigMap и Secret при выключенной интеграции Spring с Vault.
- **backend-report.** Передал настройки через ConfigMap и Secret, добавил проверку готовности на `/api/v1/health` и настроил HPA от одной до трёх реплик.
- **infra.** Развернул PostgreSQL и MongoDB как StatefulSet с PVC. Добавил Job для создания пользователя MongoDB.

В Dockerfile frontend и backend-report исправил права на статику и исполняемый файл, чтобы поды запускались без root. В Argo CD настроил порядок синхронизации: сначала базы, затем инициализация MongoDB, после неё приложения и автомасштабирование.

### Развёртывание и проверка

Вошёл в Argo CD через GitLab. В проекте `s1889739` подключил [Helm-репозиторий Nexus](https://nexus.infra.students-projects.ru/repository/s1889739-helm/) и проверил статус подключения `Successful`.

Создал приложение `sausage-store-s1889739`, указал чарт `sausage-store` с диапазоном версий `0.1.x` и включил автосинхронизацию. Для развёртывания выбрал кластер `https://kubernetes.default.svc` и namespace `ep-namespace-74c2a69f0b3b46c3a7b9e2a0-g1`.

После развёртывания проверил статусы `Healthy`, `Synced` и `Sync OK` у версии `0.1.41949`. Приложение и витрину оставил доступными для проверки. [Argo CD](https://argocd.infra.students-projects.ru/applications/argocd/sausage-store-s1889739) · [Витрина](https://s1889739.2sem.students-projects.ru/)

![Статусы приложения после синхронизации](docs/screenshots/argocd-sync.jpg)

### Проверка ресурсов в Kubernetes

Проверил Deployments — у каждого из трёх компонентов был готов один под из одного.

![Kubernetes deployments](docs/screenshots/kubernetes-deployments.png)

Проверил поды — пять были в `Running`, задание инициализации MongoDB завершилось с `Succeeded`.

![Kubernetes pods](docs/screenshots/kubernetes-pods.png)

Проверил StatefulSets — у MongoDB и PostgreSQL было по одной готовой реплике.

![Kubernetes statefulsets](docs/screenshots/kubernetes-statefulsets.png)

Сверил ReplicaSets — для всех трёх фактическое число готовых реплик совпало с заданным.

![Kubernetes replicasets](docs/screenshots/kubernetes-replicasets.png)

Проверил наличие Kubernetes Secrets для приложений, баз данных и TLS.

![Kubernetes secrets](docs/screenshots/kubernetes-secrets.png)

Проверил Services — все пять были в статусе `Active`.

![Kubernetes services](docs/screenshots/kubernetes-services.png)
