# tv-poll-service

Бэкенд для ТВ-опросов: минутный ролик, QR и короткий код на экране, анонимный голос, админка с живыми агрегатами.

Исходное ТЗ: [docs/ASSIGNMENT.md](docs/ASSIGNMENT.md).  
Зачем так устроено: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).  
Как работали с ИИ: [docs/AI_WORKFLOW.md](docs/AI_WORKFLOW.md).

## Что умеет

- Админ создаёт опрос (`choice` или `A/B`) — сервис выдаёт **код** (`K7M2PX`) и **QR** (PNG со ссылкой `/p/K7M2PX`).
- Зритель сканирует QR или вводит код, голосует без регистрации.
- Повторный клик с того же браузера отсекается (cookie + хеш IP/UA).
- Результаты только обезличенные: сколько голосов у варианта, без списка людей.

## Запуск локально

Нужны Docker Desktop (демон запущен) и порты 8080, 5432, 6379.

```bash
docker compose up --build -d
docker compose ps
curl http://localhost:8080/healthz
```

- Зритель: http://localhost:8080
- Админка: http://localhost:8080/admin  
  токен: `changeme` (переменная `ADMIN_TOKEN`)

Остановка: `docker compose down`. Данные Postgres остаются в volume `tv-poll-service_pgdata`.

Без Docker (свои Postgres и Redis):

```bash
go test ./...
go run ./cmd/server
```

## Как протестировать

Ниже — ручной сценарий сдачи. Токен и URL можно подставить в PowerShell или bash.

### 1. Создать опрос

```bash
curl -s -X POST http://localhost:8080/api/admin/polls \
  -H "Authorization: Bearer changeme" \
  -H "Content-Type: application/json" \
  -d "{\"title\":\"Эфир 1\",\"question\":\"Кто победит?\",\"kind\":\"ab\",\"options\":[\"Команда А\",\"Команда Б\"]}"
```

В ответе будут `code`, `vote_url`, `qr_url`. Запомните `code` и `options[0].id`.

### 2. Проверить код и QR

```bash
curl -s http://localhost:8080/api/polls/CODE
curl -s -o qr.png -w "%{http_code} %{content_type}\n" http://localhost:8080/api/polls/CODE/qr
```

QR — `image/png`. Ссылка внутри ведёт на `/p/CODE`.

### 3. Включить эфир и проголосовать

```bash
curl -s -X PATCH http://localhost:8080/api/admin/polls/CODE \
  -H "Authorization: Bearer changeme" \
  -H "Content-Type: application/json" \
  -d "{\"status\":\"active\"}"

curl -s -c cookies.txt -X POST http://localhost:8080/api/polls/CODE/vote \
  -H "Content-Type: application/json" \
  -d "{\"option_id\":\"OPTION_UUID\"}"

# повтор с той же cookie должен дать 409 already voted
curl -s -o - -w "\nHTTP %{http_code}\n" -b cookies.txt -X POST http://localhost:8080/api/polls/CODE/vote \
  -H "Content-Type: application/json" \
  -d "{\"option_id\":\"OPTION_UUID\"}"
```

### 4. Результаты в админке

Откройте http://localhost:8080/admin, войдите с `changeme`: на карточке опроса крупный код, QR и бары. Либо:

```bash
curl -s http://localhost:8080/api/polls/CODE/results
```

UI зрителя: http://localhost:8080/p/CODE или ввод кода на главной.

## API

Публичные пути принимают и **код**, и внутренний UUID.

| Метод | Путь | Кто |
| --- | --- | --- |
| `GET` | `/api/polls/{code}` | зритель |
| `GET` | `/api/polls/{code}/qr` | PNG, QR на `vote_url` |
| `POST` | `/api/polls/{code}/vote` | тело `{"option_id"}` |
| `GET` | `/api/polls/{code}/results` | агрегаты |
| `GET` | `/api/polls/{code}/stream` | SSE для админки |
| `GET` `POST` | `/api/admin/polls` | `Authorization: Bearer …` |
| `PATCH` | `/api/admin/polls/{code}` | `{"status":"active\|closed\|draft"}` |

Создание:

```json
{
  "title": "Выпуск 12",
  "question": "Кто победит в финале?",
  "kind": "ab",
  "options": ["Команда А", "Команда Б"]
}
```

`kind`: `ab` — ровно 2 варианта, `choice` — от 2 до 8.

## Конфигурация

| Переменная | По умолчанию |
| --- | --- |
| `HTTP_ADDR` | `:8080` |
| `PUBLIC_BASE_URL` | `http://localhost:8080` (то, что попадает в QR) |
| `DATABASE_URL` | `postgres://poll:poll@localhost:5432/tvpoll?sslmode=disable` |
| `REDIS_ADDR` | `localhost:6379` |
| `ADMIN_TOKEN` | `changeme` |
| `SYNC_INTERVAL_SEC` | `5` |
| `MIGRATIONS_PATH` | `migrations` |
