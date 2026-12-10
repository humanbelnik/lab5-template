# ЛР5. Вариант 3 — аренда автомобилей

## 1. Что перенесено из ЛР4

Из `~/lab4-template` перенесены:

- `gateway`, `cars`, `rental`, `payment`: исходный код, unit-тесты и Dockerfile;
- `docker-compose.yml`: локальный запуск четырех сервисов и PostgreSQL;
- `deploy/postgres/init-db.sh`: создание трех баз данных;
- `charts/service` и `deploy/values`: Helm chart и параметры сервисов.

Временные файлы, пароли, kubeconfig и старые отчеты не переносились. Задание и Postman-коллекция взяты из текущего шаблона ЛР5.

## 2. Что изменено

1. Добавлен общий Go-модуль `auth`. Для работы с JWT используется `github.com/golang-jwt/jwt/v5`.
2. При запуске каждый сервис читает `AUTH0_ISSUER` и `AUTH0_AUDIENCE`, получает OIDC metadata и загружает открытые ключи JWKS в память. При ошибке настройки сервис завершает запуск.
3. На всех четырех сервисах middleware закрывает пути `/api/**`. Исключения по заданию: `/api/v1/authorize` и `/api/v1/callback`. В выбранном Password flow эти обработчики не нужны: токен получается напрямую у Auth0. Поэтому эти два адреса не реализованы и возвращают обычный 404.
4. Для каждого защищенного запроса проверяются Bearer-заголовок, алгоритм RS256, `kid`, подпись, `iss`, `aud`, обязательный `exp` и непустой `sub`. Если есть `nbf` или `iat`, проверяется и их время. Ошибка дает HTTP 401.
5. При проверке запроса обращения к Auth0 нет. После смены ключей Auth0 сервисы нужно перезапустить, чтобы заново загрузить JWKS.
6. Gateway сохраняет проверенные `sub` и исходный токен в контексте запроса. HTTP-клиент передает этот же JWT в Cars, Rental и Payment. Каждый получатель проверяет его самостоятельно.
7. Пользователь определяется по `sub`. Заголовок `X-User-Name` больше не используется приложением. Rental Service также берет владельца из JWT, игнорирует переданное клиентом имя и проверяет владельца при чтении и изменении аренды.
8. В фоновых повторах ЛР4 сохраняется контекст авторизации. Срок действия токена при этом не продлевается: после `exp` принимающий сервис вернет 401. Для длительных сбоев это ограничение прежнего механизма повторов.
9. В Dockerfile добавлены общий модуль и CA-сертификаты для HTTPS. В Compose настройки Auth0 передаются всем сервисам.
10. В GitHub Actions добавлены сборка Go, unit-тесты, сборка Docker, запуск Compose и API-тесты варианта `v3`. В `autograding.json` также выбран `v3`.

## 3. Настройка Auth0

Нужны учетная запись Auth0, Docker с Compose, `curl`, Python 3. Для запуска Go-тестов нужен Go 1.23 или новее. Для Postman-тестов нужен Postman либо Node.js с Newman.

1. В Auth0 создайте tenant. Скопируйте его Domain, например `dev-example.eu.auth0.com`.
2. В **Applications → APIs → Create API** создайте API `Car Rental`. Identifier задайте `https://car-rental-api`, алгоритм подписи — **RS256**. Identifier — это значение `audience`, реальный сайт по этому адресу не требуется.
3. В **Applications → Applications → Create Application** создайте **Regular Web Application**. Сохраните Domain, Client ID и Client Secret.
4. В настройках приложения укажите Allowed Callback URLs: `http://localhost:8080/api/v1/callback`. В этой работе переход на callback не выполняется.
5. В **Advanced Settings → Grant Types** включите **Password**. Для Token Endpoint Authentication Method выберите **Post**, чтобы передавать `client_secret` в теле запроса.
6. В **Authentication → Database** выберите соединение, например `Username-Password-Authentication`. На вкладке Applications разрешите созданному приложению использовать это соединение.
7. В настройках tenant найдите **Default Directory** и укажите имя этого соединения. Оно необходимо для обычного `grant_type=password`.
8. В **User Management → Users** создайте тестового пользователя в этом соединении. Для входа используйте его email и пароль.

Порядок настройки Password flow и параметры запроса описаны в [инструкции Auth0](https://auth0.com/docs/get-started/authentication-and-authorization-flow/resource-owner-password-flow/call-your-api-using-resource-owner-password-flow).

## 4. Запуск проекта

В корне проекта выполните:

```bash
cp .env.example .env
```

В `.env` замените пример на свои значения:

```dotenv
AUTH0_ISSUER=https://dev-example.eu.auth0.com/
AUTH0_AUDIENCE=https://car-rental-api
```

У issuer обязательно нужен завершающий `/`. Значение должно совпадать с полем `issuer` в metadata вашего tenant.

```bash
docker compose up -d --build
docker compose ps
docker compose logs gateway cars rental payment
curl -i http://localhost:8080/manage/health
```

Healthcheck должен вернуть 200. Если в начале он еще недоступен, дождитесь запуска сервисов. При первом запуске PostgreSQL создаст базы, затем сервисы выполнят миграции. Тестовый автомобиль добавляется миграцией Cars Service.

Проверка без токена:

```bash
curl -i 'http://localhost:8080/api/v1/cars?page=1&size=10'
curl -i -H 'Authorization: Bearer broken' http://localhost:8080/api/v1/rental
```

Оба запроса должны вернуть 401.

## 5. Получение токена и запрос к API

В одном терминале задайте параметры. Команды ниже предназначены для Bash: если у вас другая оболочка, сначала выполните `bash`. `read -s` скрывает ввод паролей:

```bash
export AUTH0_ISSUER='https://dev-example.eu.auth0.com/'
export AUTH0_AUDIENCE='https://car-rental-api'
read -r -p 'Client ID: ' AUTH0_CLIENT_ID
read -r -s -p 'Client Secret: ' AUTH0_CLIENT_SECRET; echo
read -r -p 'Email пользователя: ' AUTH0_USERNAME
read -r -s -p 'Пароль пользователя: ' AUTH0_PASSWORD; echo
```

```bash
TOKEN_RESPONSE=$(curl --silent --show-error --fail-with-body \
  --request POST "${AUTH0_ISSUER}oauth/token" \
  --data-urlencode 'grant_type=password' \
  --data-urlencode "client_id=$AUTH0_CLIENT_ID" \
  --data-urlencode "client_secret=$AUTH0_CLIENT_SECRET" \
  --data-urlencode "username=$AUTH0_USERNAME" \
  --data-urlencode "password=$AUTH0_PASSWORD" \
  --data-urlencode "audience=$AUTH0_AUDIENCE" \
  --data-urlencode 'scope=openid profile email')
TOKEN=$(printf '%s' "$TOKEN_RESPONSE" | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
curl -i -H "Authorization: Bearer $TOKEN" \
  'http://localhost:8080/api/v1/cars?page=1&size=10&showAll=false'
```

Ожидается 200 и список автомобилей. Для API используйте именно `access_token`.

Если Auth0 возвращает `invalid_grant`, проверьте email, пароль и выбранное соединение. Если Password grant не разрешен, проверьте Grant Types приложения. Если токен не подходит для API, проверьте `audience`, RS256 и issuer.

## 6. Проверка Postman и unit-тестов

Импортируйте `v3/postman/collection.json` и `v3/postman/environment.json` в Postman. Заполните переменные окружения:

| Переменная | Значение |
| --- | --- |
| `serviceUrl` | `http://localhost:8080` |
| `identityProviderUrl` | `https://ВАШ_DOMAIN` без завершающего `/` |
| `audience` | Identifier вашего API |
| `clientId`, `clientSecret` | Параметры приложения Auth0 |
| `username`, `password` | Email и пароль тестового пользователя |

Запустите всю коллекцию по порядку. Первый запрос получает токен, остальные проверяют запрет без токена и операции аренды. Секреты храните локально, не записывайте их в Git. Для Newman сохраните заполненное окружение как `v3/postman/environment.local.json`:

```bash
npm install --global newman@6.2.2
newman run -e v3/postman/environment.local.json v3/postman/collection.json
```

Сборка и unit-тесты:

```bash
for service in auth gateway cars rental payment; do
  (cd "$service" && go build ./... && go test ./...) || break
done
```

Тесты `auth` используют локальный OIDC/JWKS-сервер и собственные тестовые RSA-ключи. Они проверяют правильный токен, ошибки подписи и полей, передачу JWT во второй обработчик и работу после отключения тестового провайдера. Существующие unit-тесты проверяют логику ЛР4.

## 7. GitHub Actions

В репозитории откройте **Settings → Secrets and variables → Actions**.

Добавьте Variables: `AUTH0_ISSUER`, `AUTH0_AUDIENCE`.
Добавьте Secrets: `AUTH0_CLIENT_ID`, `AUTH0_CLIENT_SECRET`, `AUTH0_USERNAME`, `AUTH0_PASSWORD`.

После push в `master` workflow соберет код, выполнит unit-тесты, соберет образы, запустит сервисы на runner и выполнит коллекцию `v3`. Эти же настройки нужны для ручного запуска. В pull request из чужого fork секреты недоступны, поэтому полный прогон с Auth0 там не пройдет. Перед оценкой Classroom выполняется отдельный явный API-прогон, его ошибка останавливает job.

Helm-конфиги ЛР4 сохранены для существующего кластера. При их использовании каждому сервису дополнительно передайте:

```bash
helm upgrade --install cars ./charts/service \
  -f deploy/values/cars.yaml --namespace lab4 \
  --set-string image.repository=YOUR_REGISTRY/lab5-cars \
  --set-string image.tag=YOUR_TAG \
  --set-string env.AUTH0_ISSUER=https://YOUR_DOMAIN/ \
  --set-string env.AUTH0_AUDIENCE=https://car-rental-api
```

Аналогично для `rental`, `payment`, `gateway` со своими values и образом. Образы сначала нужно собрать и отправить в свой registry. PostgreSQL, его Secrets и Ingress должны уже существовать, как в ЛР4. Автоматический деплой в прежний кластер в этой работе не выполнялся.

## 8. Результаты проверки при подготовке

Проверены сборка Go и unit-тесты всех модулей, сборка четырех Docker-образов, синтаксис Compose и Helm chart. На изолированном Docker-стеке с временным тестовым OIDC/JWKS-сервером проверены ответы 401 на всех сервисах, передача JWT между контейнерами, получение автомобилей, создание, чтение, отмена и завершение аренды, запрет доступа к чужой аренде.

Проверка с настоящим Auth0 и запуск GitHub Actions еще требуют ваших параметров tenant, приложения и тестового пользователя. Эти параметры в репозитории отсутствуют. Настройки и порядок полного прогона приведены выше.

## 9. Порядок показа на защите

1. Показать API, приложение, Password grant и тестового пользователя в Auth0, не раскрывая секреты.
2. Показать запущенные контейнеры и ответ healthcheck.
3. Выполнить запрос без JWT и с испорченным JWT: получить 401.
4. Получить токен у Auth0 одним запросом с учетными данными пользователя и приложения.
5. Выполнить запрос с JWT: получить 200. Запустить всю Postman-коллекцию.
6. Показать модуль `auth`, подключение middleware в каждом `main.go`, передачу заголовка в HTTP-клиенте Gateway и получение `sub` в обработчиках аренды.
7. Показать тесты и результат GitHub Actions.

Остановка локального проекта: `docker compose down`. Данные PostgreSQL сохраняются в Docker volume.
