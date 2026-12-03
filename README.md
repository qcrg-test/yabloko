# Город говорит спасибо

Демонстрационный прототип городских заданий. Три тестовых аккаунта доступны на одном экране. Текущий сквозной сценарий использует ручную модерацию, текстовый отчёт, встроенный опрос и обмен баллов.

## Запуск

Вариант с локальной Qwen3 0.6B в Compose. Скачайте веса перед автономным показом.

```sh
docker compose --profile models up -d ollama
docker compose --profile models exec ollama ollama pull qwen3:0.6b
docker compose --profile models up --build -d app
```

Откройте http://localhost:8080 на машине со стендом или порт 8080 по её IP-адресу при прямом сетевом доступе. SQLite и веса хранятся в отдельных томах. Ollama в Compose доступен по внутренней сети контейнеров.

Для уже запущенного локального Ollama задайте `LLM_BASE_URL` с адресом его `/v1`, доступным из контейнера. `LLM_MODEL` по умолчанию имеет значение `qwen3:0.6b`. Включить ручной режим можно командой `LLM_ENABLED=false docker compose up -d app`. Сбой модели также переводит заявку на ручную проверку.

Локальный запуск без Compose:

```sh
npm --prefix web ci
npm --prefix web run build
DEMO_MODE=true LLM_ENABLED=true LLM_BASE_URL=http://127.0.0.1:11434/v1 go run ./cmd/server
```

`DATABASE_PATH` задаёт файл SQLite, по умолчанию это `yabloko.db`. `HTTP_ADDR` задаёт адрес Go-сервера, по умолчанию `127.0.0.1:8080`.

## Проверки

```sh
go test ./...
npm --prefix web run check
```

Живой тест EmbeddingGemma и SQLite использует `OLLAMA_BASE_URL`, `EMBEDDING_MODEL` и `EMBEDDING_MODEL_DIGEST`. Живой тест параллельных вызовов инструментов Eino использует `LLM_BASE_URL`, `LLM_MODEL` и при необходимости `LLM_API_KEY`; путь базового URL должен соответствовать OpenAI-compatible API провайдера.

Состояние интеграции и проверок описано в [docs/STATUS.md](docs/STATUS.md).
