# Быстрый старт

## Запуск проекта

1. **Запустите все сервисы:**
   ```bash
   docker-compose up -d
   ```

2. **Подождите 30-60 секунд** пока Camunda Platform запустится

3. **Откройте Camunda Cockpit:**
   - URL: http://localhost:8080/camunda/app/cockpit/default/
   - Логин: `demo`
   - Пароль: `demo`

4. **Проверьте логи Worker:**
   ```bash
   docker-compose logs -f go-worker
   ```

## Что происходит автоматически

После запуска Go Worker автоматически:
- ✅ Развернет BPMN процесс в Camunda
- ✅ Создаст экземпляр процесса
- ✅ Начнет обрабатывать внешние задачи

## Просмотр процесса

1. В Cockpit перейдите в раздел **"Processes"**
2. Найдите процесс **"approval-process"**
3. Кликните на процесс для просмотра активных инстансов
4. Кликните на инстанс для детального просмотра

## Остановка

```bash
docker-compose down
```

Для полной очистки (включая данные):
```bash
docker-compose down -v
```
