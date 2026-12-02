# Практична робота № 8

**Тема:** Асинхронна обробка черг та роздача потокового медіа HLS

## Мета та реалізований обсяг

Реалізовано рівні 1 і 2: RabbitMQ у Docker Compose, Producer зі стійкими повідомленнями, конкурентний пул Worker із ручним ACK, QoS Prefetch=3 та коректним завершенням, підготовку справжнього HLS і його роздачу через HTTP.

Обробка завдання воркером імітується затримкою в одну секунду. HLS-файли готуються окремо через FFmpeg. Producer передає метадані завдання, а не байти відеофайлу. Поле Resolution описує бажану роздільну здатність умовного завдання й не запускає справжній ресайз відео. Цей обсяг відповідає рівню 2.

## Інструменти

Go 1.22 або новіший, Docker Desktop із Linux-контейнерами та Docker Compose, PowerShell, curl. FFmpeg на комп’ютері не обов’язковий: використано одноразовий Docker-контейнер. Для візуальної перевірки відео можна використати VLC.

## Структура проєкту

| Шлях                           | Призначення                                                 |
| ------------------------------ | ----------------------------------------------------------- |
| docker-compose.yml             | RabbitMQ, панель керування, локальні порти й постійний том  |
| model/task.go                  | VideoTask та перевірка параметрів                           |
| internal/broker/broker.go      | AMQP-з’єднання, канал і декларація durable-черги            |
| cmd/producer/main.go           | Публікація JSON-завдань із Persistent та publisher confirms |
| internal/worker/pool.go        | Пул горутин, обробка й підтвердження повідомлень            |
| cmd/worker/main.go             | Підключення, QoS, Consume та сигнали завершення             |
| internal/media/handler.go      | HTTP-роздача HLS, MIME, кешування й CORS                    |
| cmd/server/main.go             | Запуск HTTP-сервера на :8080                                |
| internal/worker/pool_test.go   | Перевірки ACK/NACK і завершення активної роботи             |
| internal/media/handler_test.go | Перевірки GET/HEAD та HTTP-заголовків                       |
| test.mp4                       | Початкове відео                                             |
| hls/                           | Готовий плейлист і дев’ять справжніх TS-сегментів           |

## Підготовка

Відкрити папку проєкту у VS Code. Усі Go- та Docker Compose-команди нижче виконуються з цієї папки в PowerShell. Docker Desktop має працювати.

```powershell
go mod download
docker compose up -d --wait
docker compose ps
```

Якщо docker не розпізнається, перевірити його встановлення та PATH. Для Docker Desktop, установленого в профілі Windows, можна додати інструмент до поточного термінала без зміни системних налаштувань:

```powershell
$env:PATH = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;" + $env:PATH
```

Панель RabbitMQ: http://localhost:15672. Навчальні логін і пароль: guest / guest. Порт 5672 використовується для AMQP, 15672 — для панелі. Обидва опубліковано тільки на localhost. Том rabbitmq_data зберігає дані при звичайному перезапуску контейнера.

## Рівень 1. Базовий

### Створення завдань

Спочатку не запускати Worker, щоб побачити накопичення повідомлень у черзі.

```powershell
go run ./cmd/producer -count 9 -file test.mp4 -resolution 720p
```

Producer генерує окремий UUID для кожного VideoTask, записує filename, resolution та created_at, серіалізує дані в JSON і публікує в video_tasks через стандартний exchange. Черга durable, повідомлення Persistent. Publisher confirms дозволяють дочекатися підтвердження брокера перед повідомленням про успіх.

У панелі відкрити Queues and Streams → video_tasks. Для порожньої черги після публікації дев’яти завдань очікується Ready=9, Unacked=0. Якщо в черзі вже були повідомлення, числа можуть відрізнятися.

### Обробка та ручний ACK

В іншому терміналі з папки проєкту:

```powershell
go run ./cmd/worker
```

Worker підключається до тієї ж черги, викликає Consume з autoAck=false та виводить START/DONE для кожного завдання. Після завершення роботи викликається Ack(false), тобто підтвердження тільки конкретного повідомлення.

Після обробки черга повертається до Ready=0, Unacked=0. При аварійному закритті з’єднання непідтверджені повідомлення брокер повертає в чергу. Повторна доставка можлива; це не гарантія exactly-once.

## Рівень 2. Середній

### Пул воркерів і QoS

У Worker працюють три горутини, які отримують завдання зі спільного каналу доставки. Один AMQP consumer налаштований із Qos(3,0,false): брокер дозволяє йому максимум три непідтверджені доставки одночасно. Це загальний ліміт consumer, а не три повідомлення на кожну горутину.

Після отримання завдання кожна горутина імітує обробку time.Sleep(time.Second), після чого надсилає ACK. В одному журналі видно різні WORKER-1/2/3 та перекриття інтервалів виконання.

Для повторної перевірки під час запущеного Worker:

```powershell
go run ./cmd/producer -count 12
```

### Коректне завершення

Натиснути Ctrl+C у терміналі Worker. Сигнал os.Interrupt або SIGTERM скасовує контекст. Горутини перестають брати нові завдання, завершують уже отримані й підтверджують їх. sync.WaitGroup очікує завершення пулу, після чого закриваються AMQP-канал і з’єднання. Доставки, які залишилися непідтвердженими, повертаються брокеру.

Для наочної перевірки опублікувати багато завдань, а потім зупинити Worker:

```powershell
go run ./cmd/producer -count 30
```

Після Ctrl+C залишок буде доступний при наступному запуску Worker. При втраті брокера сервіс повідомляє про закриття каналу; автоматичного reconnect немає — Worker потрібно перезапустити.

### Підготовка HLS

Готові hls/playlist.m3u8 та segment_000.ts–segment_008.ts уже включено. Відео має приблизно 25,7 секунди: вісім сегментів по 3 секунди та останній приблизно 1,67 секунди. Це VOD-плейлист із ENDLIST, а не жива трансляція чи багатоваріантна адаптивна драбина якостей.

Для повторного створення HLS з test.mp4:

```powershell
docker run --rm -v "${PWD}:/work" -w /work jrottenberg/ffmpeg:6.1-alpine -y -i test.mp4 -t 30 -c:v libx264 -preset veryfast -pix_fmt yuv420p -force_key_frames 'expr:gte(t,n_forced*3)' -c:a aac -hls_time 3 -hls_list_size 0 -hls_playlist_type vod -hls_segment_filename hls/segment_%03d.ts hls/playlist.m3u8
```

Повторне кодування в H.264/AAC і ключові кадри кожні 3 секунди забезпечують сумісність та рівномірне розбиття. Воно виконується один раз під час підготовки, а не воркерами.

### HTTP-сервер

В окремому терміналі з папки проєкту:

```powershell
go run ./cmd/server
```

Порт 8080 має бути вільним. Якщо залишився сервер попередньої практичної, його потрібно зупинити.

В іншому терміналі:

```powershell
curl.exe -I http://localhost:8080/hls/playlist.m3u8
curl.exe -I http://localhost:8080/hls/segment_000.ts
```

| Ресурс         | Content-Type                  | Cache-Control |
| -------------- | ----------------------------- | ------------- |
| playlist.m3u8  | application/vnd.apple.mpegurl | no-cache      |
| segment_000.ts | video/MP2T                    | max-age=3600  |

Для обох відповідей очікується 200 OK і Access-Control-Allow-Origin: \*. HEAD не повертає тіло. no-cache вимагає перевірки актуальності кешованої відповіді; це не тотожне no-store. Сервер також підтримує GET та відповідає на OPTIONS. Плейлист містить відносні URI, тому плеєр завантажує сегменти з тієї ж папки /hls/.

Для відтворення відкрити VLC → Media → Open Network Stream і вставити:

```text
http://localhost:8080/hls/playlist.m3u8
```

Звичайний браузер може завантажити плейлист замість відтворення — це не помилка HTTP-сервера.

## Перевірки та фактичні результати

```powershell
go test -race -v -count=1 -timeout 60s ./...
go vet ./...
go build ./...
```

Тести перевіряють MIME, кешування, CORS, GET/HEAD, невідомий файл, неправильний HTTP-метод, ACK успішних завдань, NACK некоректного повідомлення й завершення активного завдання при скасуванні. Перевірки черги в модульних тестах використовують тестовий acknowledger; окремо виконано наскрізну перевірку зі справжнім RabbitMQ.

Під час перевірки опубліковано 9 завдань: до Worker лічильники були Ready=9, Unacked=0, Consumers=0; після обробки — Ready=0, Unacked=0, Consumers=1. Consumer один, хоча в пулі три горутини. HTTP-заголовки обох типів файлів перевірено; увесь HLS-потік успішно завантажено й декодовано FFmpeg через HTTP. Тести з race detector та go vet завершилися без зауважень у перевірених сценаріях.

## Скріни та результати виконання

### Підготовлені HLS-файли

![HLS-файли та плейлист](screens/1.png)

**Скрін 1.** У папці hls створено playlist.m3u8 і дев’ять TS-сегментів. Плейлист визначає послідовність відтворення. Вісім сегментів мають тривалість 3 секунди, останній — 1,666667 секунди. PLAYLIST-TYPE:VOD та ENDLIST означають завершений запис тривалістю приблизно 25,67 секунди.

### Рівень 1. Базовий — запуск RabbitMQ

![RabbitMQ у Docker Compose](screens/2.png)

**Скрін 2.** Виконано docker compose up -d --wait та docker compose ps. Контейнер rabbitmq-service на основі rabbitmq:3-management має стан healthy. На localhost опубліковано порти 5672 для AMQP та 15672 для панелі керування.

### Черга до запуску Worker

![Дев’ять завдань у черзі video_tasks](screens/3.png)

**Скрін 3.** Після публікації завдань Ready=9, Unacked=0, Consumers=0: дев’ять повідомлень очікують, Worker ще не запущено. durable:true підтверджує стійку чергу, Persistent=9 — стійкий режим усіх повідомлень. Producer передає VideoTask у форматі JSON із DeliveryMode=Persistent.

### Рівень 2. Середній — пул воркерів

![Конкурентна обробка та ручний ACK](screens/4.png)

**Скрін 4.** Запуск Worker показує Pool=3, Prefetch=3, Manual ACK. О 21:58:04 три горутини WORKER-1/2/3 одночасно починають обробку. Приблизно через секунду з’являються DONE та ACK. Дев’ять завдань оброблено трьома групами до 21:58:07. Порядок записів горутин може відрізнятися через конкурентне виконання.

### Черга після обробки

![Підтверджені повідомлення та порожня черга](screens/5.png)

**Скрін 5.** Графік показує зменшення кількості повідомлень із дев’яти до нуля та сплеск Consumer ack. Ready=0 і Unacked=0: усі завдання оброблено й підтверджено. Consumers=1 означає одного AMQP consumer, зі спільного каналу якого отримують завдання три горутини.

### Завершення Worker

![Завершення Worker після Ctrl+C](screens/6.png)

**Скрін 6.** Показано запуск Producer з count=30, останні DONE/ACK о 22:00:46 та повідомлення Active tasks finished; closing channel; unacknowledged messages return to queue після Ctrl+C о 22:01:34. Цей скрін демонструє завершення Worker після обробки черги: на момент сигналу завдання вже закінчилися. Довиконання активного завдання при скасуванні окремо перевіряє TestGracefulShutdownFinishesActiveTask.

### HTTP-сервер

![Запуск HTTP-сервера HLS](screens/7.png)

**Скрін 7.** Команда go run ./cmd/server запускає сервер із адресою http://localhost:8080/hls/playlist.m3u8. Він роздає готові файли з каталогу hls.

### MIME, кешування та CORS

![HTTP-заголовки плейлиста та сегмента](screens/8.png)

**Скрін 8.** Обидва HEAD-запити через curl.exe -I повернули 200 OK. Плейлист має Content-Type: application/vnd.apple.mpegurl, Cache-Control: no-cache та Content-Length: 410. Сегмент має Content-Type: video/MP2T, Cache-Control: max-age=3600 та Content-Length: 305124. В обох відповідях є Access-Control-Allow-Origin: \*. HEAD повертає заголовки без тіла, Accept-Ranges: bytes вказує підтримку діапазонів байтів.

### Відтворення HLS

![Відео у VLC](screens/9.png)

**Скрін 9.** У VLC відтворюється підготоване відео із плейлиста playlist.m3u8, позиція — приблизно 24 секунди з 25. Під час ручної перевірки в Media → Open Network Stream введено адресу локального HTTP-сервера. Відтворення підтверджує придатність HLS-контенту для плеєра; HTTP-доступність і заголовки показані на попередньому скріні.

### Автоматичні перевірки

![Тести з race detector та go vet](screens/10.png)

**Скрін 10.** Виконано go test -race -v -count=1 -timeout 60s ./... без кешу. TestMediaHeaders перевіряє HTTP-обробник, TestPoolAcknowledgments — ACK успішних повідомлень і NACK некоректного JSON, TestCanceledPool — завершення скасованого пулу, TestGracefulShutdownFinishesActiveTask — довиконання активного завдання з ACK перед виходом. Усі тести мають PASS, пакети — ok; повідомлень race detector немає. Invalid message є очікуваним результатом негативного тесту. Повторення ID у TestPoolAcknowledgments пояснюється навмисним використанням одного тестового payload для трьох доставок. [no test files] означає відсутність окремих тестових файлів у відповідних пакетах. Після go vet ./... термінал повернувся до запрошення без зауважень.

## Відповідність першим двом рівням

| Вимога                                            | Реалізація та підтвердження                                |
| ------------------------------------------------- | ---------------------------------------------------------- |
| Модуль media-pipeline                             | go.mod                                                     |
| RabbitMQ із панеллю в Docker Compose              | docker-compose.yml; скрін 2                                |
| VideoTask: UUID, Filename, Resolution, CreatedAt  | model/task.go                                              |
| Producer, durable-черга, JSON, Persistent         | internal/broker/broker.go, cmd/producer/main.go; скрін 3   |
| Consume з autoAck=false, ручний Ack(false)        | cmd/worker/main.go, internal/worker/pool.go; скріни 4–5    |
| QoS Prefetch=3 і три горутини зі спільним каналом | Worker; скрін 4                                            |
| Імітація обробки по одній секунді                 | time.Sleep(time.Second); скрін 4                           |
| os.Interrupt, SIGTERM та sync.WaitGroup           | cmd/worker/main.go, internal/worker/pool.go; скріни 6 і 10 |
| Відео, маніфест і сегменти                        | test.mp4, hls/; скріни 1 і 9                               |
| HTTP-сервер :8080, MIME, кешування та CORS        | internal/media/handler.go, cmd/server/main.go; скріни 7–8  |
| Перевірка маніфесту через curl -I                 | Скрін 8                                                    |

## Висновок

Перші два рівні реалізовано та перевірено. Producer публікує завдання, RabbitMQ зберігає їх до обробки, а пул із трьох горутин виконує роботу з ручними підтвердженнями. Підготовлено справжній HLS-запис, перевірено HTTP-заголовки та відтворення у VLC. Завершення Worker показано вручну, довиконання активної роботи при скасуванні підтверджено тестом. Обробка завдань імітується; HLS готується окремо.

## Завершення

Worker і HTTP-сервер зупиняються Ctrl+C у відповідних терміналах. Для завершення RabbitMQ:

```powershell
docker compose down
```

Ця команда зберігає іменований том. Не використовувати down -v, якщо потрібно зберегти чергу.
