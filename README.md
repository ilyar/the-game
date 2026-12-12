# The Game: как собрать и проверить агента на Go

Начнём с чата в терминале, научим агента работать с файлами и проверим, как изменятся результат и расход токенов при смене инструкций и инструментов

1. [Агент на Go](01-how-to-build-an-agent/00-how-to-build-an-agent.md) – по очереди добавим `read_file`, `list_files` и `edit_file`
2. [Harness²](02-how_to_build_a_recursive_agent/01-how_to_build_a_recursive_agent.md) – найдём ошибку на числе 15 в FizzBuzz и проверим, поможет ли новое правило на числе 30
3. [Terminal-Bench 4](03-how-to-use-bench/how-to-use-bench.md) – сравним пять агентов на одной задаче и посчитаем запросы к модели
4. [FreeHand](04-how-to-build-free-hand/04-how-to-build-free-hand.md) – проверим, сколько запросов добавляет повторное чтение файла и как правка истории меняет следующий запрос

## Проверка без ключа

Для локальной проверки нужны Linux, Go 1.27.4 и Bash, при первой сборке Go может загрузить зависимости

[check_workshops.go](check_workshops.go) собирает программы из первых двух занятий во временном каталоге и подставляет заранее заданные ответы модели по протоколу Chat Completions

Так можно проверить вызовы инструментов и вывод FizzBuzz без ключа API

В третьем занятии [отчёт](03-how-to-use-bench/final/cmd/report/main.go) можно собрать из [сохранённых результатов](03-how-to-use-bench/final/testdata/pilot), в четвёртом – [воспроизвести диалог](04-how-to-build-free-hand/main.go) с заданной последовательностью команд

```bash
go run check_workshops.go
(cd 02-how_to_build_a_recursive_agent/final && go test -v .)
(cd 03-how-to-use-bench/final && go test ./...)
(cd 03-how-to-use-bench/final && go run ./cmd/report testdata/pilot)
(cd 04-how-to-build-free-hand && go run .)
```

## Сравнение пяти агентов через OpenAI API

Для [пошагового запуска Terminal-Bench 4](03-how-to-use-bench/how-to-use-bench.md) понадобятся Docker с Compose, Git, uv и OpenCode для Linux. Настройте `OPENAI_BASE_URL`, `OPENAI_API_KEY` и `OPENAI_MODEL` по инструкции. В примере используем `gpt-5.4-mini-2026-03-17`.

```bash
cd 03-how-to-use-bench/final
go run ./cmd/series prepare
```

Команда подготовит окружение и проверит оценки пустого ответа и эталонного решения без обращения к модели. После `nop reward=0` и `oracle reward=1` можно запустить [платные измерения, начиная с OpenCode](03-how-to-use-bench/how-to-use-bench.md#1-получаем-baseline-на-opencode).
