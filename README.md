# Атлас Рунтерры

Учебный вики-справочник по вселенной League of Legends. Сервер на Go и PostgreSQL хранит статьи, связи, хронологию и вложения. Читатель может искать статьи, пользоваться картой и таймлайном. Редактор готовит материалы, а модератор проверяет и публикует их.

## Запуск с нуля через Docker Compose

Понадобятся Git и запущенный Docker с Compose. На Windows Compose входит в Docker Desktop. При первой сборке нужен доступ к реестру образов и модулям Go.

```sh
git clone https://github.com/Cryezidl/league-of-legends-wiki.git
cd league-of-legends-wiki
docker compose up --build -d
docker compose ps -a
```

При первом запуске Compose создаёт базу PostgreSQL, применяет миграции, загружает демонстрационные статьи и создаёт учётные записи редакции. В списке служб `db` должна быть в состоянии `healthy`, `profile-migration` завершится с кодом `0`, а `wiki` останется запущенной.

| Что открыть | Адрес |
| --- | --- |
| Справочник | [127.0.0.1:8080](http://127.0.0.1:8080/) |
| Кабинет редакции | [/editorial](http://127.0.0.1:8080/editorial) |
| Контракт OpenAPI | [/openapi.yaml](http://127.0.0.1:8080/openapi.yaml) |
| Проверка поиска | [/api/articles?q=lux&limit=1](http://127.0.0.1:8080/api/articles?q=lux&limit=1) |
| Готовая 3D-модель | [Карточка Люкс](http://127.0.0.1:8080/articles/lux), кнопка «3D-модель» |

Запрос поиска должен вернуть в `items` карточку со `slug: lux`. Каталог, карта и хронология доступны без входа.

При запуске с новыми томами доступны 12 регионов и 29 событий хронологии. Стартовый каталог хранится в `db/catalog_demo.sql`, а его иллюстрации и GLB-модель Люкс — в `db/demo-media`. Повторный запуск с теми же томами сохраняет публикации и редакционные правки.

Для локального запуска доступны две учебные учётные записи.

| Роль | Логин | Пароль |
| --- | --- | --- |
| Редактор | `editor` | `editor-demo-12345` |
| Модератор | `moderator` | `moderator-demo-12345` |

Если порт 8080 занят, добавьте `WIKI_PORT=8081` в файл `.env` рядом с `compose.yaml` и используйте порт 8081 в адресах. В этом же файле до первого запуска с новыми томами можно задать `POSTGRES_PASSWORD`, `WIKI_EDITOR_PASSWORD` и `WIKI_MODERATOR_PASSWORD`. Приложение сохраняет пароли уже созданных аккаунтов.

Для диагностики используйте `docker compose ps -a` и `docker compose logs db profile-migration wiki`. Команда `docker compose down` останавливает сервисы, сохраняя данные базы и файлы медиа в именованных томах.

## Демонстрация редакционного цикла

1. Откройте [«Редакцию»](http://127.0.0.1:8080/editorial) и войдите как `editor`. Создайте событие с уникальным адресом, добавьте Люкс как участника, Великий город Демасии как место и вложение. Сохраните черновик и отправьте его на модерацию.
2. В отдельном приватном окне войдите как `moderator`. Откройте событие, проверьте вложение и верните статью на доработку с замечанием.
3. В кабинете редактора внесите правку и отправьте событие повторно. Затем опубликуйте его из кабинета модератора.
4. Откройте опубликованную статью без входа. В хронологии она находится по участнику или региону.

Чтобы проверить 3D-просмотр, в разделе «Медиа» загрузите самодостаточный файл GLB 2.0 размером до 25 МиБ и прикрепите его к статье. После публикации кнопка «3D-модель» открывает просмотр с вращением и масштабированием. При первом открытии браузер загружает просмотрщик с jsDelivr.

Для автоматической проверки редакционного цикла с видео запустите скрипт из корня проекта.

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\demo-editorial.ps1
```

Скрипт запросит пароли редактора и модератора, если переменные `WIKI_EDITOR_PASSWORD` и `WIKI_MODERATOR_PASSWORD` не заданы. Для другого порта передайте `-BaseUrl http://127.0.0.1:8081`. Каждый прогон создаёт отдельную статью и выводит ссылку на неё после публикации.

## Тесты

```powershell
go test ./...
```

Для интеграционных тестов задайте `WIKI_TEST_DATABASE_URL` с адресом отдельной тестовой базы PostgreSQL 18. При заданном адресе тесты создают и удаляют собственные схемы внутри этой базы.

## Ручной запуск на Windows

Понадобятся Go 1.26 и запущенный PostgreSQL 18. Утилиты `createdb` и `psql` должны быть в `PATH`. Выполняйте команды PowerShell из корня проекта.

1. Задайте подключение к PostgreSQL. В примере используется локальный пользователь `postgres`. Если у вас другой пользователь, замените его в адресе и в командах ниже.

   ```powershell
   $dbSecret = Read-Host 'Пароль PostgreSQL для postgres' -AsSecureString
   $env:PGPASSWORD = [System.Net.NetworkCredential]::new('', $dbSecret).Password
   $env:DATABASE_URL = 'postgres://postgres@127.0.0.1:5432/runeterra_wiki?sslmode=disable'
   ```

2. Создайте пустую базу, выполните тот же SQL-скрипт, что при запуске через Compose, и скопируйте демонстрационные медиа.

   ```powershell
   createdb -h 127.0.0.1 -U postgres -E UTF8 -T template0 runeterra_wiki
   if ($LASTEXITCODE -ne 0) { throw 'Не удалось создать базу' }

   psql -h 127.0.0.1 -U postgres -d runeterra_wiki -f db/init.sql
   if ($LASTEXITCODE -ne 0) { throw 'Не удалось подготовить базу' }

   New-Item -ItemType Directory -Force data/media | Out-Null
   Copy-Item db/demo-media/* -Destination data/media
   ```

3. Задайте пароли для локальных аккаунтов `editor` и `moderator` и запустите сервер.

   ```powershell
   $editorSecret = Read-Host 'Новый пароль редактора' -AsSecureString
   $moderatorSecret = Read-Host 'Новый пароль модератора' -AsSecureString
   $env:WIKI_EDITOR_PASSWORD = [System.Net.NetworkCredential]::new('', $editorSecret).Password
   $env:WIKI_MODERATOR_PASSWORD = [System.Net.NetworkCredential]::new('', $moderatorSecret).Password
   go run ./cmd/wiki -init-users
   if ($LASTEXITCODE -ne 0) { throw 'Не удалось создать учётные записи' }
   go run ./cmd/wiki
   ```

Используйте пароли длиной не менее 12 байт. Сервер слушает `127.0.0.1:8080` и хранит медиа в `data/media`. При необходимости поменяйте адрес запуска командой `$env:HTTP_ADDR = '127.0.0.1:8081'`. Для повторного запуска достаточно выполнить `go run ./cmd/wiki` с заданными параметрами подключения.

Для обновления уже созданной вручную базы примените ещё не выполненные миграции из `db/migrations` по порядку, затем запустите сервер. Поддержку GLB добавляет `0007_model_media.sql`.
