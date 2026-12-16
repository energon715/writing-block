# Интеграция Unblo с n8n

Готовый шаблон воркфлоу [`unblo-publish-pipeline.json`](./unblo-publish-pipeline.json) связывает Unblo с внешними сервисами без доработки Go-кода:

- **Сценарий A (Дистрибуция):** принимает готовые статьи от `WebhookPublisher` (`POST /webhook/unblo-article` с `Idempotency-Key`), парсит `qc_report` и `brief`, проверяет `QC >= 7.5` → публикует черновик в CMS (WordPress/Ghost/Strapi) и отправляет анонс в Telegram-канал, либо отправляет алерт редактору при низком балле.
- **Сценарий B (Автозапуск):** каждый понедельник в 09:00 создаёт задание через `POST /api/v1/jobs` с идемпотентным ключом `n8n-weekly-YYYY-MM-DD`.

## Быстрый запуск локально
1. Запустите n8n:
   ```bash
   docker run -it --rm --name n8n -p 5678:5678 \
     --add-host=host.docker.internal:host-gateway \
     n8nio/n8n
   ```
2. Откройте `http://localhost:5678`, нажмите **Workflows → Import from File** и выберите `integrations/n8n/unblo-publish-pipeline.json`.
3. Активируйте воркфлоу и укажите в серверном `.env` Unblo:
   ```env
   PUBLISHER_WEBHOOK_URL=http://localhost:5678/webhook/unblo-article
   ```
4. Включите нужные ноды (`Publish Draft to CMS`, `Notify Telegram`, `Alert Editor`) и подставьте свои токены/URL — по умолчанию внешние ноды выключены (`disabled: true`), чтобы воркфлоу сразу отвечал `200 OK` даже на локальном демо без токенов Telegram/CMS.
