# Terminal-Bench 4: как сравнить пять агентов на одной модели

Сначала измерим OpenCode. Его результат станет точкой отсчёта — baseline. Затем четыре раза поменяем агента, сохраняя задачу, модель и лимит времени. После каждого запуска сравним результат с OpenCode.

Берём [sound-change-cascade из Terminal-Bench 4.0.0](https://github.com/harbor-framework/terminal-bench/tree/v4.0.0/tasks/sound-change-cascade). Все пять участников умеют работать с файлами в Linux, а решение можно проверить автоматически. По 780 парам слов нужно восстановить правила изменения звуков и порядок их применения. Если к слову `ma` применить сначала `a → b`, а потом `b → c`, получится `mc`. В обратном порядке получится `mb`.

Harbor выдаёт каждому участнику свежую копию задания и переносит `/app/rules.json` и `/app/ordering.txt` в отдельный контейнер. Если проходят все семь тестов, оценка `reward` равна `1`. Если проверка нашла ошибку, получаем `0`. Так мы сравним агентов **на одной задаче**. Для оценки по всему Terminal-Bench 4 потребуются другие задачи и адаптеры.

| Шаг | Что измеряем | Команда после подготовки |
| --- | --- | --- |
| 1 | OpenCode без внешнего цикла | `go run ./cmd/series opencode` |
| 2 | [Harness² от Google](https://github.com/google-research/harness2) с тем же OpenCode | `go run ./cmd/series google` |
| 3 | [FreeHand от Microsoft](https://github.com/microsoft/FreeHand) | `go run ./cmd/series microsoft` |
| 4 | [Наш Harness² из второго занятия](../02-how_to_build_a_recursive_agent/final/) | `go run ./cmd/series local-harness` |
| 5 | [Наш FreeHand из третьего занятия](final/) | `go run ./cmd/series local-freehand` |

## Подготовка к измерениям

Понадобятся Linux, Go 1.27.4 или новее, Git, Docker Engine с Compose и локальным мостом `bridge`, [uv](https://docs.astral.sh/uv/) и [OpenCode для Linux](https://github.com/anomalyco/opencode/releases). В примере использован OpenCode 2.4.5. Если команда `opencode` запускает скрипт, укажите в переменной окружения `OPENCODE_BINARY` полный путь к исполняемому файлу ELF. Он должен соответствовать архитектуре контейнера.

Агенты выполняют команды в контейнерах с доступом к сети. Выделите для опыта одноразовое окружение без личных файлов. Запускайте команды из **[03-how-to-use-bench/final](final/)**. Если открыли терминал в корне `the-game`, перейдите туда один раз.

```bash
cd 03-how-to-use-bench/final
```

[Программа на Go](final/cmd/series/) управляет сборкой, установкой зависимостей, проверкой стенда, запусками и отчётами. Harbor и реализации авторов работают на Python 3.12. Go вызывает их через отдельное окружение, которое создаёт `uv`.

### Окружение

Выберем [GPT-5.4 mini версии 2026-03-17](https://developers.openai.com/api/docs/models/gpt-5.4-mini). Модель поддерживает Chat Completions, вызовы инструментов и потоковые ответы. OpenCode получает ответ по частям, а обе реализации FreeHand читают его целиком. Дата в имени фиксирует версию модели на все повторы.

Задайте три переменные в окружении процесса Go. Если храните настройки в файле, используйте `03-how-to-use-bench/.env` и добавляйте `-env ../.env` перед именем шага. Сохраните имеющийся ключ. Не добавляйте его в Git или командную строку.

```dotenv
OPENAI_BASE_URL="https://api.openai.com/v1"
OPENAI_API_KEY="<ваш ключ проекта OpenAI>"
OPENAI_MODEL="gpt-5.4-mini-2026-03-17"
```

Переменные окружения имеют приоритет над файлом. Для другой серии можно выбрать другой файл флагом `-env`. Если в файле осталась строка `OPENAI_MODEL="<MODEL>"`, программа подставит указанную выше версию. Без флага `-env` программа берёт настройки из окружения. Проверьте доступ проекта к модели и заранее определите бюджет. Ограничение времени не ограничивает расходы в долларах.

### Как проверить сам бенчмарк

Сначала запустите подготовку. На этом шаге запросов к OpenAI нет. Выберите одну команду в зависимости от того, где лежат настройки.

| Настройки | Команда |
| --- | --- |
| Переменные окружения | `go run ./cmd/series prepare` |
| Файл в каталоге занятия | `go run ./cmd/series -env ../.env prepare` |

[Подготовка](final/cmd/series/prepare.go) выполняет четыре действия.

1. Проверяет Docker и OpenCode, запускает тесты обоих проектов на Go, собирает программы и копирует OpenCode и [адаптеры](../integrations/harbor/) в `jobs/openai/bin/`.
2. Устанавливает Harbor 0.28.0, [Harness²](https://github.com/google-research/harness2/tree/6868817518876de8fd170c6a8354daca273b6191) и [FreeHand](https://github.com/microsoft/FreeHand/tree/67a968330f376e5b3791e2778caf27cd908c5781) из зафиксированных ревизий. Сохраняет версии в `jobs/openai/versions.txt`.
3. Загружает условие, окружение и тесты из Terminal-Bench 4.0.0. Эталонное решение попадает только в отдельную рабочую копию для `oracle`.
4. Запускает пустого агента `nop` и эталон `oracle`. При правильных оценках сохраняет модель, лимит времени и контрольную сумму задания для агентов в `jobs/openai/series.json`.

Ищите в выводе три строки. Путь после `ready` зависит от каталога проекта.

```text
nop reward=0
oracle reward=1
ready: …/jobs/openai, gpt-5.4-mini-2026-03-17, 600s
```

Если оценки расходятся с ожидаемыми, откройте `job.log` и `sound-change-cascade__*/verifier/test-stdout.txt` в `jobs/openai/nop/` или `jobs/openai/oracle/`. Для новой серии укажите другое имя, например `-series second`, при подготовке и во всех последующих командах. Существующие серии программа сохраняет.

### Одна модель и один лимит времени

В условии задачи отведено 28 800 секунд. Для занятия дадим каждому агенту 600 секунд на всю попытку, включая внутренние пробы. Пять попыток займут до 50 минут работы агентов плюс запуск контейнеров и проверка. Другой лимит задаётся один раз при подготовке, например `go run ./cmd/series -series longer -seconds 1200 prepare`.

Все запросы проходят через [счётчик на Go](final/bench/meter.go). Он проверяет имя модели, ставит `reasoning_effort=medium`, ограничивает каждый ответ через `max_completion_tokens=8192` и запрашивает статистику для потоковых ответов. Ключ OpenAI остаётся у счётчика на хосте. Адаптеры получают временный ключ для обращения к нему.

## 1. Получаем baseline на OpenCode

**С этого шага запросы к OpenAI платные.** Запустите OpenCode один раз. В примерах далее переменные уже заданы в окружении. Для файла команда первого шага будет `go run ./cmd/series -env ../.env opencode`.

```bash
go run ./cmd/series opencode
```

Адаптер передаст условие в `opencode run --standalone`. Откройте `jobs/openai/run-1/baseline.csv`. В нём должны быть заголовок и ровно одна строка с `agent=opencode`. В следующих шагах эта строка останется в отдельном файле, а общая таблица `jobs/openai/run-1.csv` будет расти.

| Поле | Что проверить |
| --- | --- |
| `model`, `limit` | `openai/gpt-5.4-mini-2026-03-17` и `600` при настройках по умолчанию |
| `status`, `reward` | `verified` означает, что есть результат проверки. Правильность решения показывает `reward`. При `AgentTimeoutError` учитываем оценку, если проверка успела её выставить |
| `seconds` | Время от начала до конца работы агента, без сборки контейнера и проверки |
| `requests`, `usage_reports` | Сколько запросов отправили и для скольких получили статистику. В терминале `usage/req` показывает их в обратном порядке, например `3/4` |
| `known_input`, `known_output`, `usd` | Известный расход токенов и расчётная стоимость. При неполных данных о расходе или кэше стоимость остаётся пустой |

Если нет оценки, произошла ошибка запуска или счётчик не увидел ни одного HTTP-ответа со статусом `200`, программа остановит серию. Разберите причину перед следующей попыткой. Отсутствие результата нельзя засчитывать как ноль.

## 2. Измеряем Harness² от Google

```bash
go run ./cmd/series google
```

[Адаптер](../integrations/harbor/upstream.py) вызывает планировщик Google `run_task` с `k=1` в режиме `agg`. Внутри одной попытки запланированы базовый прогон, две пробы и композиция. Используем тот же исполняемый файл OpenCode, что и на первом шаге. Для этой задачи мы подключили собственный формат входных и выходных файлов. Библиотека опыта между задачами не пополняется.

В таблице теперь две строки. Столбец `Δreward` показывает разность между оценкой участника и OpenCode. Значение `+1` означает, что Harness² решил задачу, а OpenCode её не решил. Если оба получили `1`, сравните секунды и расход. Число запросов к модели само по себе не показывает, сколько внутренних проб завершилось.

## 3. Измеряем FreeHand от Microsoft

```bash
go run ./cmd/series microsoft
```

[Адаптер Microsoft](https://github.com/microsoft/FreeHand/blob/67a968330f376e5b3791e2778caf27cd908c5781/src/freehand/integrations/harbor.py) запускает FreeHand с провайдером `openai-chat`. Теперь в отчёте три участника. Сравните строку `microsoft` с `opencode`. При двух нулях откройте вывод тестов обоих участников. Один мог не создать файлы, другой мог ошибиться на скрытых примерах.

## 4. Измеряем нашу реализацию Harness²

```bash
go run ./cmd/series local-harness
```

При подготовке Go собрал `terminal-agent` из [02-how_to_build_a_recursive_agent/final](../02-how_to_build_a_recursive_agent/final/). Флаг `-overlay` на время сборки заменяет демонстрацию FizzBuzz на [точку входа для Terminal-Bench](final/_harness/terminal.go). Она вызывает `RunTaskStream` в режиме `parallel` с `k=1`. Исходники второго занятия остаются на месте.

У обеих версий Harness² данные пробы лежат в `input/`, результаты — в `output/`. Адаптеры переносят выбранные файлы в `/app`. В учебной версии после выбора единственной композиции работает Рефлектор, его вызовы тоже входят в расход. Сравните четвёртую строку с `opencode` и `google`.

## 5. Измеряем нашу реализацию FreeHand

```bash
go run ./cmd/series local-freehand
go run ./cmd/series report
```

Исполняемый файл `freehand-agent` собран из [03-how-to-use-bench/final/cmd/freehand](final/cmd/freehand/). У [агента](final/freehand/agent.go) один инструмент Bash, модель может редактировать историю в `history.json`. Сравните `local-freehand` с `opencode` и `microsoft`.

Команда `report` проверяет наличие всех пяти результатов и записывает `jobs/openai/summary.csv`. Для одного повтора ожидаем пять строк данных. Время параллельных проб считаем по часам. Если две пробы заняли по 20 секунд одновременно, они добавили к длительности попытки около 20 секунд.

### Порядок разбора неудачной попытки

1. Откройте каталог участника, например `jobs/openai/run-1/google/`. В `job.log` найдите ошибку запуска, в `sound-change-cascade__*/result.json` проверьте `exception_info` и `verifier_result`.
2. Внутри той же попытки сверьте `verifier/reward.txt` и `verifier/test-stdout.txt`. Если отсутствует `rules.json`, сначала выясните, успел ли агент записать ответ.
3. В `jobs/openai/run-1/metrics.jsonl` сопоставьте события по `Agent` и `ID`. Статус `0` в первой записи обозначает начало запроса. Для ответа проверьте `Status` и `Usage`. При `401` проверьте ключ, при `429` — квоту и лимиты проекта.
4. Если сохранилась история, найдите последнее действие в `agent/workshop.log` или, для Microsoft, в `agent/harness/log/journal.jsonl`. После тайм-аута журнал может оказаться неполным.

### Все пять шагов одной командой

Если используете `../.env` и уже выполнили подготовку, весь первый повтор и отчёт можно получить так.

```bash
go run ./cmd/series -env ../.env all
go run ./cmd/series report
```

Команда `all` начинает с OpenCode или продолжает с первого ещё не запущенного участника после успешно завершённых шагов. Если все пять результатов уже есть, достаточно команды `report`. Отчёт не обращается к API, ключ ему не нужен.

## Как повторить сравнение

Первый повтор уже готов. Для второго и третьего можно запустить всех по порядку одной командой на повтор. Это ещё десять платных попыток.

```bash
go run ./cmd/series -run 2 all
go run ./cmd/series -run 3 all
go run ./cmd/series -run 3 report
```

В каждом `run-N/` сохраняется свой `baseline.csv`. Если попытка прервалась и оставила неполные данные, сохраните их для разбора и возьмите новую серию.

В `summary.csv` теперь 15 строк данных. В терминале `pass@1` — доля успешных попыток каждого агента, `pass^3` равно `1`, только если успешны все три. Если у OpenCode оценки `1 0 1`, а у FreeHand `1 1 1`, разница равна `3/3 − 2/3 = 1/3`. В этом примере программа выведет `Δpass@1=+33.3 pp`, то есть на 33,3 процентного пункта выше baseline. Три повтора одной задачи показывают, насколько устойчив результат на ней.

Для выбранной версии модели программа использует [стандартные цены OpenAI за миллион токенов](https://developers.openai.com/api/docs/models/gpt-5.4-mini) — 0,75 доллара за обычный вход, 0,075 за кэшированный и 4,50 за выход. При другой модели автоматическая оценка в долларах отключена. Для стоимости успеха сложите расходы участника за все попытки, включая неудачные, и разделите на число успехов. При нуле успехов или неполной статистике эту величину оставляем пустой.

### Как увидеть пример без ключа и Docker

```bash
go run ./cmd/report testdata/pilot
```

Это [сохранённый минутный опыт с локальной моделью](#одно-задание-для-пяти-участников). Все пять агентов получили `AgentTimeoutError` и `reward=0`. Для GPT-5.4 mini результаты появятся после ваших запусков.

## Как устроены измерения

На этом практическое сравнение закончено. Дальше разберём устройство стенда. В отдельном каталоге `agent-bench` соберём упрощённые версии программ с нуля. Начнём с одной строки из FizzBuzz.

- [Проверим ответ](#как-проверить-ответ) и [соберём отчёт](#как-собрать-отчёт-без-модели) по сохранённым данным пяти участников
- [Запишем расход токенов](#как-записать-запросы-своего-агента) и [соберём агента](#как-запустить-агента-без-ввода-с-клавиатуры) без ключа API
- [Подключим Harbor](#как-запустить-одну-попытку) и подготовим программы для новых запусков

## Как проверить ответ

Число 15 делится и на 3, и на 5, попросим агента записать в `result.txt` строку `FizzBuzz` с переводом строки в конце

Для начала выполним задание сами, понадобятся Linux, Bash и Go 1.27.4 или новее

```bash
mkdir agent-bench
cd agent-bench
go mod init workshop
mkdir -p cmd/grade
printf 'Fizz\n' > result.txt
echo $?
```

Команда вернула `0`, запись удалась, а ответ неправильный

Напишем программу, которая читает файл и печатает `1` за точное совпадение и `0` за любой другой ответ, в том числе за отсутствие файла

Если читать файл запрещено, сообщим об ошибке, в этом случае мы даже не знаем, что в нём записано

Создайте `cmd/grade/main.go`

```go
package main

import (
	"fmt"
	"os"
)

func grade(data []byte) int {
	if string(data) == "FizzBuzz\n" {
		return 1
	}
	return 0
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: grade result.txt")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(grade(data))
}
```

Дальше выполняйте команды из `agent-bench` в одном терминале, блоки кода для каждого файла добавляйте по порядку

```bash
go run ./cmd/grade result.txt
printf 'FizzBuzz' > result.txt
go run ./cmd/grade result.txt
printf 'FizzBuzz\n' > result.txt
go run ./cmd/grade result.txt
```

Получили `0 0 1`, во второй раз не хватило перевода строки

Поменяйте в проверке условие на `strings.TrimSpace(string(data)) == "FizzBuzz"`, добавьте импорт `"strings"` и повторите опыт с самого начала, включая запись `Fizz`

Теперь получили `0 1 1`, хотя все три ответа остались прежними

Верните исходное условие и уберите импорт `"strings"`, для сравнения агентов нам нужна одна и та же проверка

## Сколько раз агент решил задачу

Пусть один агент получил `1 0 1`, а другой – `1 1 1`, если оставить лучший результат, оба получат по единице

Для одной задачи посчитаем два показателя

- `pass@1` – доля успешных попыток, у первого агента `2/3`, у второго `3/3`
- `pass^3` – прошли ли проверку все три попытки, у первого агента `0`, у второго `1`

Создайте каталог для функций, которые будем использовать в отчёте

```bash
mkdir bench
```

В `bench/score.go` запишите

```go
package bench

func Score(scores []float64) (mean float64, stable string) {
	var sum float64
	for _, score := range scores {
		sum += score
	}
	stable = "-"
	if len(scores) == 3 {
		stable = "0"
		if sum == 3 {
			stable = "1"
		}
	}
	if len(scores) > 0 {
		mean = sum / float64(len(scores))
	}
	return
}
```

Проверим расчёт на наших двух примерах, заодно проверим, что по единственной попытке программа не делает вывод об устойчивости результата

Создайте `bench/score_test.go`

```go
package bench

import "testing"

func TestScore(t *testing.T) {
	for _, test := range []struct {
		scores []float64
		mean   float64
		stable string
	}{
		{[]float64{1}, 1, "-"},
		{[]float64{1, 0, 1}, 2.0 / 3, "0"},
		{[]float64{1, 1, 1}, 1, "1"},
	} {
		mean, stable := Score(test.scores)
		t.Logf("%v pass@1=%.3f pass^3=%s", test.scores, mean, stable)
		if mean != test.mean || stable != test.stable {
			t.Fatal(test.scores)
		}
	}
}
```

```bash
go test -v ./bench -run '^TestScore$'
```

```text
[1]     pass@1=1.000 pass^3=-
[1 0 1] pass@1=0.667 pass^3=0
[1 1 1] pass@1=1.000 pass^3=1
```

Чтобы у задач был одинаковый вес, сначала усредняем оценки попыток каждой задачи, затем считаем среднее по задачам

Замените в первом примере теста `"-"` на `"1"` и убедитесь, что тест упал, затем верните `"-"`

## Сколько стоила попытка

Один вызов модели может вернуть несколько команд, а на одну задачу может уйти несколько вызовов модели

У Harness² с моделью общается ещё и *Редактор*, если вести счёт только внутри *Исполнителя*, часть расходов потеряется

Будем считать запросы между агентом и сервером модели, в файл `metrics.jsonl` запишем по одному событию в каждой строке

```text
агент → счётчик → модель
           ↓
      metrics.jsonl
```

### Два запроса и один ответ с расходом

Пусть агент отправил запрос, получил ответ и отправил следующий запрос, на котором закончился лимит времени

В журнале будет три записи, посчитайте, сколько входных и выходных токенов указано в ответах

```jsonl
{"Agent":"a","ID":1,"Status":0}
{"Agent":"a","ID":1,"Status":200,"Usage":{"prompt_tokens":12,"completion_tokens":4}}
{"Agent":"a","ID":2,"Status":0}
```

При отправке запроса записываем `Status=0`, при получении ответа дописываем строку с тем же `ID`

Для каждого агента оставим последнюю запись каждого запроса, так мы учтём и второй запрос, даже если на него не пришёл ответ

Создайте `bench/event.go`

```go
package bench

type Usage struct {
	Input   int `json:"prompt_tokens"`
	Output  int `json:"completion_tokens"`
	Details struct {
		Cached *int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}
type Event struct {
	ID                  int
	Agent, Trial, Model string
	Status              int
	ElapsedMS           int64
	Usage               *Usage
}
```

Поле `Cached` – указатель, если провайдер не прислал это поле, мы не знаем, сколько входных токенов прочитано из кэша

Возьмём условный тариф за миллион токенов – 2 доллара за обычный вход, 0,50 доллара за чтение из кэша и 8 долларов за выход

Провайдер сообщил о 1000 входных и 100 выходных токенах, в число входных уже включены 600 токенов из кэша

```text
обычный вход   (1000 − 600) × 2,00 = 800
чтение из кэша          600 × 0,50 = 300
выход                   100 × 8,00 = 800
за запрос             1900 / 1 000 000 = 0,0019 доллара
```

Создайте `bench/metrics.go`, при неполных данных метод `Cost` вернёт `false`, в отчёте оставим цену пустой

```go
package bench

import (
    "bufio"
    "encoding/json"
    "os"
)

type Stats struct {
	Calls, Known, Input, Output, Cached, CacheReports int
}

func (s Stats) Cost(input, cached, output float64) (float64, bool) {
	if s.Calls == 0 || s.Known != s.Calls || input < 0 || cached < 0 || output < 0 || (input != cached && s.CacheReports != s.Calls) {
		return 0, false
	}
	return (float64(s.Input-s.Cached)*input + float64(s.Cached)*cached + float64(s.Output)*output) / 1e6, true
}

func Metrics(file string) (map[string]Stats, error) {
	events := map[string]map[int]Event{}
	stats := map[string]Stats{}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var ev Event
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			return nil, err
		}
		if events[ev.Agent] == nil {
			events[ev.Agent] = map[int]Event{}
		}
		events[ev.Agent][ev.ID] = ev
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	for name, requests := range events {
		s := Stats{Calls: len(requests)}
		for _, e := range requests {
			if e.Status != 200 || e.Usage == nil {
				continue
			}
			s.Known++
			s.Input += e.Usage.Input
			s.Output += e.Usage.Output
			if n := e.Usage.Details.Cached; n != nil {
				s.CacheReports++
				s.Cached += *n
			}
		}
		stats[name] = s
	}
	return stats, nil
}
```

В `bench/metrics_test.go` добавим ещё одного агента с тем же номером запроса, его токены не должны попасть в расход первого

```go
package bench

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPrice(t *testing.T) {
	s := Stats{Calls: 1, Known: 1, Input: 1000, Output: 100, Cached: 600, CacheReports: 1}
	price, ok := s.Cost(2, .5, 8)
	if !ok || price != .0019 {
		t.Fatal(price)
	}
	t.Logf("cost=$%.4f", price)
	s.Calls++
	if _, ok := s.Cost(2, .5, 8); ok {
		t.Fatal("missing reply was counted as free")
	}
}
func TestMetrics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics.jsonl")
	data := `{"Agent":"a","ID":1}
{"Agent":"a","ID":1,"Status":200,"Usage":{"prompt_tokens":12,"completion_tokens":4}}
{"Agent":"a","ID":2}
{"Agent":"b","ID":1,"Status":200,"Usage":{"prompt_tokens":99}}
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := Metrics(path)
	if err != nil {
		t.Fatal(err)
	}
	a := rows["a"]
	if a.Calls != 2 || a.Known != 1 || a.Input != 12 || a.Output != 4 {
		t.Fatal(a)
	}
	t.Log(fmt.Sprintf("requests=%d usage=%d", a.Calls, a.Known))
}
```

Запустите оба теста

```bash
go test -v ./bench -run 'TestPrice|TestMetrics'
```

Ожидаем `cost=$0.0019` для примера с тарифом, а для агента `a` – `requests=2 usage=1`

В первом запросе агента `a` было 12 входных и 4 выходных токена, полная стоимость двух запросов пока неизвестна

Если провайдер отдельно берёт плату за запись в кэш, в формулу нужно добавить и эту часть тарифа

## Задача из Terminal-Bench

В задаче [sound-change-cascade](https://github.com/harbor-framework/terminal-bench/tree/v4.0.0/tasks/sound-change-cascade) нужно по 780 парам слов восстановить правила изменения произношения и порядок их применения

Порядок важен, если первое правило меняет звук, на который реагирует второе

Агенту доступны примеры в `/app/data/train.tsv` и программа для применения правил в `/app/engine/`

Harbor переносит результаты `/app/rules.json` и `/app/ordering.txt` в отдельное окружение, где семь тестов проверяют наличие и формат файлов, ссылки на правила, совпадение на известных и скрытых примерах и повторяемость результата

Если прошли все семь тестов, оценка – `1`, иначе – `0`

Для примера возьмём два вымышленных правила, `a → b` и `b → c`, применим их к слову `ma`

```text
a → b, затем b → c     ma → mb → mc
b → c, затем a → b     ma → ma → mb
```

Правила одни и те же, ответы разные, поэтому нам и нужны два файла

## Как собрать отчёт без модели

Начнём с одной попытки учебного FreeHand, в ней агент успел отправить два запроса к модели за минуту

Воспроизведём часть журнала и результат Harbor, оставим только поля, которые читает программа

```bash
mkdir -p cmd/report
dir=jobs/pilot/local-freehand/sound-change-cascade__example
mkdir -p "$dir"
cat > jobs/pilot/metrics.jsonl <<'EOF'
{"ID":1,"Agent":"local-freehand","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":1,"Agent":"local-freehand","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":200,"ElapsedMS":22758,"Usage":{"prompt_tokens":749,"completion_tokens":48,"prompt_tokens_details":{"cached_tokens":null}}}
{"ID":2,"Agent":"local-freehand","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":2,"Agent":"local-freehand","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":502,"ElapsedMS":37262,"Usage":null}
EOF
cat > "$dir/result.json" <<'EOF'
{
  "id": "f4c3ae3e-63df-4753-b0dc-d7ef96d7b0e7",
  "task_name": "terminal-bench/sound-change-cascade",
  "task_checksum": "a08c55241e888831ff0b64c91515bba79aa873f974782946f357825b223bb465",
  "agent_execution": {
    "started_at": "2026-12-12T04:06:26.077236Z",
    "finished_at": "2026-12-12T04:07:26.085489Z"
  },
  "verifier_result": {
    "rewards": {
      "reward": 0.0
    }
  },
  "exception_info": {
    "exception_type": "AgentTimeoutError"
  },
  "config": {
    "agent": {
      "model_name": "openai/qwen3.5:4b"
    },
    "agent_timeout_multiplier": 0.0020833333333333333
  }
}
EOF
```

В `result.json` есть время начала и завершения работы агента, оценка и причина остановки, время подготовки контейнера в длительность работы агента не включаем

Создайте `bench/report.go`, добавьте в него оба блока по порядку

```go
package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Trial struct {
	ID     string
	Task   string `json:"task_checksum"`
	Config struct {
		Agent struct {
			Model string `json:"model_name"`
		}
		Multiplier float64 `json:"agent_timeout_multiplier"`
	}
	Execution struct {
		Start time.Time `json:"started_at"`
		End   time.Time `json:"finished_at"`
	} `json:"agent_execution"`
	Verifier struct{ Rewards struct{ Reward *float64 } } `json:"verifier_result"`
	Error    struct {
		Kind string `json:"exception_type"`
	} `json:"exception_info"`
}
```

У Harbor два файла с именем `result.json`, нам нужен файл внутри каталога попытки `sound-change-cascade__*`, в каталоге уровнем выше лежит сводка

По имени каталога участника найдём его запросы в журнале

```go
type Row struct {
	Name  string
	Trial Trial
	Stats Stats
}

func Read(dir string) ([]Row, error) {
	metrics, err := Metrics(filepath.Join(dir, "metrics.jsonl"))
	if err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*", "sound-change-cascade__*", "result.json"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no completed trials in %s", dir)
	}
	var rows []Row
	seen := map[string]bool{}
	for _, p := range paths {
		name := filepath.Base(filepath.Dir(filepath.Dir(p)))
		if seen[name] {
			return nil, fmt.Errorf("multiple trials for %s in %s", name, dir)
		}
		seen[name] = true
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var t Trial
		if err = json.Unmarshal(data, &t); err != nil {
			return nil, err
		}
		if t.ID == "" || t.Task == "" || !strings.HasPrefix(t.Config.Agent.Model, "openai/") {
			return nil, fmt.Errorf("invalid trial %s", p)
		}
		rows = append(rows, Row{name, t, metrics[name]})
	}
	return rows, nil
}
```

В `cmd/report/main.go` соберём строки CSV, сводку по попыткам отправим в стандартный поток ошибок, тогда её можно будет читать в терминале, пока таблица записывается в файл

```go
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"workshop/bench"
)

func main() {
	input := flag.Float64("input", -1, "USD per million regular input tokens")
	cached := flag.Float64("cached", -1, "USD per million cached input tokens")
	output := flag.Float64("output", -1, "USD per million output tokens")
	flag.Parse()
	if flag.NArg() == 0 {
		log.Fatal("supply one or three job directories")
	}
	w := csv.NewWriter(os.Stdout)
	w.Write([]string{"trial", "agent", "model", "limit", "seconds", "status", "reward", "requests", "usage_reports", "known_input", "known_output", "cache_hit", "usd", "task_checksum"})
	scores := map[string][]float64{}
	ids := map[string]bool{}
	var agents []string
	var reference string
```

Сверим контрольную сумму задания, модель и лимит времени, от повторного подсчёта той же попытки защитит её идентификатор

```go
	for _, dir := range flag.Args() {
		rows, err := bench.Read(dir)
		if err != nil {
			log.Fatal(err)
		}
		for _, row := range rows {
			t, s, name := row.Trial, row.Stats, row.Name
			if ids[t.ID] {
				log.Fatal("duplicate trial ", t.ID)
			}
			ids[t.ID] = true
			limit := fmt.Sprintf("%.0f", 28800*t.Config.Multiplier)
			key := t.Task + "/" + t.Config.Agent.Model + "/" + limit
			if reference != "" && reference != key {
				log.Fatal("different task, model or limit")
			}
			reference = key
			if !slices.Contains(agents, name) {
				agents = append(agents, name)
			}
```

Оценку `0` при тайм-ауте учитываем, если её выставила проверка, при отсутствии оценки оставляем поле пустым

```go
			status := t.Error.Kind
			if status == "" {
				status = "verified"
			}
			reward, cost, hit, seconds := "", "", "", ""
			if r := t.Verifier.Rewards.Reward; r != nil {
				reward = fmt.Sprint(*r)
				if status == "verified" || status == "AgentTimeoutError" {
					scores[name] = append(scores[name], *r)
				}
			} else if status == "verified" {
				status = "missing"
			}
			if !t.Execution.Start.IsZero() && !t.Execution.End.IsZero() {
				seconds = fmt.Sprintf("%.2f", t.Execution.End.Sub(t.Execution.Start).Seconds())
			}
			if price, ok := s.Cost(*input, *cached, *output); ok {
				cost = fmt.Sprintf("%.6f", price)
			}
			if s.Input > 0 && s.CacheReports == s.Calls {
				hit = fmt.Sprintf("%.4f", float64(s.Cached)/float64(s.Input))
			}
			w.Write([]string{t.ID, name, t.Config.Agent.Model, limit, seconds, status, reward, strconv.Itoa(s.Calls), strconv.Itoa(s.Known), strconv.Itoa(s.Input), strconv.Itoa(s.Output), hit, cost, t.Task})
		}
	}
```

Завершим запись и посчитаем долю успехов, если для участника не хватает оценок, увидим `incomplete`

```go
	w.Flush()
	if err := w.Error(); err != nil {
		log.Fatal(err)
	}
	for _, name := range agents {
		if len(scores[name]) != flag.NArg() {
			fmt.Fprintln(os.Stderr, name, "incomplete")
			continue
		}
		mean, stable := bench.Score(scores[name])
		fmt.Fprintf(os.Stderr, "%s n=%d pass@1=%.3f pass^3=%s\n", name, len(scores[name]), mean, stable)
	}
}
```

Проверьте отчёт на одной попытке

```bash
go run ./cmd/report jobs/pilot > jobs/pilot.csv
cut -d, -f2,5-11 jobs/pilot.csv
```

```text
agent,seconds,status,reward,requests,usage_reports,known_input,known_output
local-freehand,60.01,AgentTimeoutError,0,2,1,749,48
```

В первых двух строках журнала видны начало первого запроса и его результат, ещё две строки относятся ко второму запросу, он завершился со статусом `502`

Посмотрите, что произойдёт при повторном указании одного и того же каталога

```bash
go run ./cmd/report jobs/pilot jobs/pilot
```

Ожидаем ошибку `duplicate trial`, копирование каталога не создаёт независимую попытку

## Одно задание для пяти участников

В пробном запуске использовали одну и ту же модель `qwen3.5:4b` через Ollama, каждому участнику дали 60 секунд

| Участник | Как решает задачу |
| --- | --- |
| OpenCode | Получает условие через `opencode run` |
| [FreeHand Microsoft](https://github.com/microsoft/FreeHand/tree/67a968330f376e5b3791e2778caf27cd908c5781) | Использует интеграцию авторов с Harbor |
| [Harness² Google](https://github.com/google-research/harness2/tree/6868817518876de8fd170c6a8354daca273b6191) | Планировщик `run_task` запускает OpenCode с разными инструкциями |
| Учебный Harness² | Запускает агента из второго занятия с разными вариантами инструкций |
| Учебный FreeHand | Выполняет команды Bash и позволяет модели редактировать историю диалога |

Добавьте остальные четыре попытки, блок ниже выполните один раз, он дописывает события в общий журнал

<details>
<summary>Данные ещё четырёх участников и команды для их записи</summary>

```bash
cat >> jobs/pilot/metrics.jsonl <<'EOF'
{"ID":1,"Agent":"microsoft","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":1,"Agent":"microsoft","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":200,"ElapsedMS":69411,"Usage":{"prompt_tokens":1311,"completion_tokens":34,"prompt_tokens_details":{"cached_tokens":null}}}
{"ID":2,"Agent":"microsoft","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":2,"Agent":"microsoft","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":502,"ElapsedMS":1116,"Usage":null}
{"ID":1,"Agent":"opencode","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":2,"Agent":"opencode","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":1,"Agent":"opencode","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":200,"ElapsedMS":7912,"Usage":{"prompt_tokens":882,"completion_tokens":8,"prompt_tokens_details":{"cached_tokens":null}}}
{"ID":2,"Agent":"opencode","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":502,"ElapsedMS":70326,"Usage":null}
{"ID":1,"Agent":"local-harness","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":1,"Agent":"local-harness","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":200,"ElapsedMS":31107,"Usage":{"prompt_tokens":1350,"completion_tokens":119,"prompt_tokens_details":{"cached_tokens":null}}}
{"ID":2,"Agent":"local-harness","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":2,"Agent":"local-harness","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":502,"ElapsedMS":40711,"Usage":null}
{"ID":1,"Agent":"google","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":2,"Agent":"google","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":0,"ElapsedMS":0,"Usage":null}
{"ID":1,"Agent":"google","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":200,"ElapsedMS":22169,"Usage":{"prompt_tokens":882,"completion_tokens":6,"prompt_tokens_details":{"cached_tokens":null}}}
{"ID":2,"Agent":"google","Trial":"ws-go-pilot","Model":"qwen3.5:4b","Status":200,"ElapsedMS":67934,"Usage":null}
EOF
dir=jobs/pilot/google/sound-change-cascade__example
mkdir -p "$dir"
cat > "$dir/result.json" <<'EOF'
{"id":"d9047bc0-9d14-42d0-a35b-d25f1d9c56af","task_name":"terminal-bench/sound-change-cascade","task_checksum":"a08c55241e888831ff0b64c91515bba79aa873f974782946f357825b223bb465","agent_execution":{"started_at":"2026-12-12T04:13:55.789504Z","finished_at":"2026-12-12T04:14:55.802639Z"},"verifier_result":{"rewards":{"reward":0.0}},"exception_info":{"exception_type":"AgentTimeoutError"},"config":{"agent":{"model_name":"openai/qwen3.5:4b"},"agent_timeout_multiplier":0.0020833333333333333}}
EOF
dir=jobs/pilot/local-harness/sound-change-cascade__example
mkdir -p "$dir"
cat > "$dir/result.json" <<'EOF'
{"id":"c7f82a37-425a-4a37-a73a-d44ce5d305e7","task_name":"terminal-bench/sound-change-cascade","task_checksum":"a08c55241e888831ff0b64c91515bba79aa873f974782946f357825b223bb465","agent_execution":{"started_at":"2026-12-12T04:11:49.768160Z","finished_at":"2026-12-12T04:12:49.779679Z"},"verifier_result":{"rewards":{"reward":0.0}},"exception_info":{"exception_type":"AgentTimeoutError"},"config":{"agent":{"model_name":"openai/qwen3.5:4b"},"agent_timeout_multiplier":0.0020833333333333333}}
EOF
dir=jobs/pilot/microsoft/sound-change-cascade__example
mkdir -p "$dir"
cat > "$dir/result.json" <<'EOF'
{"id":"0ebda03d-6138-4ad6-8640-80832684746b","task_name":"terminal-bench/sound-change-cascade","task_checksum":"a08c55241e888831ff0b64c91515bba79aa873f974782946f357825b223bb465","agent_execution":{"started_at":"2026-12-12T04:08:15.198798Z","finished_at":"2026-12-12T04:09:15.589991Z"},"verifier_result":{"rewards":{"reward":0.0}},"exception_info":{"exception_type":"AgentTimeoutError"},"config":{"agent":{"model_name":"openai/qwen3.5:4b"},"agent_timeout_multiplier":0.0020833333333333333}}
EOF
dir=jobs/pilot/opencode/sound-change-cascade__example
mkdir -p "$dir"
cat > "$dir/result.json" <<'EOF'
{"id":"d5835de5-6c38-496f-bd28-dfe3ee7dfcdb","task_name":"terminal-bench/sound-change-cascade","task_checksum":"a08c55241e888831ff0b64c91515bba79aa873f974782946f357825b223bb465","agent_execution":{"started_at":"2026-12-12T04:10:06.410286Z","finished_at":"2026-12-12T04:11:06.418908Z"},"verifier_result":{"rewards":{"reward":0.0}},"exception_info":{"exception_type":"AgentTimeoutError"},"config":{"agent":{"model_name":"openai/qwen3.5:4b"},"agent_timeout_multiplier":0.0020833333333333333}}
EOF
```

</details>

Соберите таблицу ещё раз

```bash
go run ./cmd/report jobs/pilot > jobs/pilot.csv
cut -d, -f2,5-11 jobs/pilot.csv
```

В колонке «Ответы с расходом» считаем только ответы с `usage`, при потоковой передаче статус `200` может прийти до последней части ответа со статистикой

| Агент | Оценка | Секунды | Запросы | Ответы с расходом | Известный вход | Известный выход |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| OpenCode | 0 | 60,01 | 2 | 1 | 882 | 8 |
| FreeHand Microsoft | 0 | 60,39 | 2 | 1 | 1311 | 34 |
| Harness² Google | 0 | 60,01 | 2 | 1 | 882 | 6 |
| Учебный Harness² | 0 | 60,01 | 2 | 1 | 1350 | 119 |
| Учебный FreeHand | 0 | 60,01 | 2 | 1 | 749 | 48 |

### Почему все получили ноль

Harbor остановил все пять попыток по тайм-ауту, ни один участник не сдал `rules.json` и `ordering.txt`

Успешных решений нет, поэтому стоимость одного успеха вычислить нельзя

По первому запросу у учебного FreeHand получается 749 + 48 = 797 токенов, у OpenCode – 882 + 8 = 890

Посмотрите на второй запрос каждого агента, у OpenCode он завершился со статусом `502`, у Harness² Google – со статусом `200`, но в обоих случаях поле `Usage` пустое

Сравнить полные расходы по этим данным не получится

У двух версий Harness² особенно важно понять, успела ли начаться композиция

Два HTTP-запроса могут относиться к одной пробе или к служебным операциям клиента

Нельзя по ним восстанавливать число законченных прогонов

При остановке контейнера трасса может остаться неполной

## Как записать запросы своего агента

Теперь соберём счётчик, который создал такой журнал

Для обычного ответа прочитаем `usage` из JSON, для потокового запросим `stream_options.include_usage` и будем передавать клиенту строки по мере поступления, сохраним последний непустой `usage`

Создайте `bench/meter.go`, структуры `Usage` и `Event` у нас уже есть в `bench/event.go`

У каждого участника будет свой счётчик, при параллельных вызовах защитим выдачу номера и запись события с помощью `sync.Mutex`

```go
package bench

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type Meter struct {
	Model, Key, Upstream, Token, Agent, Trial, File string
	Ollama, Standard                                bool
	mu                                              sync.Mutex
	count                                           int
}

func (m *Meter) record(event *Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if event.ID == 0 {
		m.count++
		event.ID = m.count
	}
	f, err := os.OpenFile(m.File, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		err = json.NewEncoder(f).Encode(event)
		f.Close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "metrics:", err)
	}
}
```

Добавьте обработку двух форматов ответа

```go
func readUsage(data []byte) *Usage {
	var chunk struct{ Usage *Usage }
	if json.Unmarshal(data, &chunk) != nil {
		return nil
	}
	return chunk.Usage
}

func forward(w http.ResponseWriter, res *http.Response, event *Event) {
	contentType := res.Header.Get("Content-Type")
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(res.StatusCode)
	if !strings.Contains(contentType, "text/event-stream") {
		data, err := io.ReadAll(res.Body)
		if err == nil {
			event.Usage = readUsage(data)
			w.Write(data)
		}
		return
	}
	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(nil, 8<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			if u := readUsage([]byte(data)); u != nil {
				event.Usage = u
			}
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
}
```

Осталось принять запрос и переслать его модели, запишем первое событие перед отправкой, второе – при выходе из функции

В контейнер передадим временный ключ счётчика, ключ провайдера оставим у процесса, который пересылает запросы

В серии с GPT-5.4 mini установим одинаковые параметры для всех участников в самом счётчике. Это важно для FreeHand, поскольку Harbor 0.28.0 отклоняет `reasoning_effort` как аргумент этого адаптера. Для воспроизведения старого опыта с Ollama оставим отдельный режим с лимитом в 512 токенов.

```go
func (m *Meter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+m.Token {
		http.Error(w, "invalid request", 403)
		return
	}
	var body map[string]any
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	decoder.UseNumber()
	if decoder.Decode(&body) != nil || body["model"] != m.Model {
		http.Error(w, "invalid model or body", 400)
		return
	}
	if m.Ollama {
		for _, key := range []string{"max_completion_tokens", "temperature", "top_p", "reasoning"} {
			delete(body, key)
		}
		body["max_tokens"] = 512
		body["reasoning_effort"] = "none"
	}
	if m.Standard {
		// Normalize the OpenAI clients before forwarding both streaming and plain requests.
		for _, key := range []string{"max_tokens", "temperature", "top_p", "reasoning", "frequency_penalty", "presence_penalty"} {
			delete(body, key)
		}
		body["max_completion_tokens"] = 8192
		body["reasoning_effort"] = "medium"
	}
	if body["stream"] == true {
		body["stream_options"] = map[string]bool{"include_usage": true}
	}
	data, err := json.Marshal(body)
	if err != nil {
		http.Error(w, "invalid JSON", 400)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "POST", strings.TrimRight(m.Upstream, "/")+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		http.Error(w, "bad endpoint", 500)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.Key)
	event := Event{Agent: m.Agent, Trial: m.Trial, Model: m.Model}
	m.record(&event)
	start := time.Now()
	defer func() { event.ElapsedMS = time.Since(start).Milliseconds(); m.record(&event) }()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		event.Status = 502
		http.Error(w, "provider unavailable", 502)
		return
	}
	defer res.Body.Close()
	event.Status = res.StatusCode
	forward(w, res, &event)
}
```

Проверим на одном ответе, который придёт сначала целиком, затем по частям, в обоих случаях клиент должен получить весь исходный ответ

Создайте `bench/meter_test.go`

```go
package bench

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMeter(t *testing.T) {
	const answer = `{"usage":{"prompt_tokens":12,"completion_tokens":4}}`
	for _, example := range []struct{ kind, body string }{
		{"application/json", answer},
		{"text/event-stream", "data: {\"usage\":null}\n\ndata: " + answer + "\n\ndata: [DONE]\n\n"},
	} {
		res := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {example.kind}}, Body: io.NopCloser(strings.NewReader(example.body))}
		client := httptest.NewRecorder()
		var event Event
		forward(client, res, &event)
		if client.Body.String() != example.body || event.Usage == nil || event.Usage.Input != 12 || event.Usage.Output != 4 {
			t.Fatal(example.kind)
		}
		t.Log(example.kind, event.Usage.Input, event.Usage.Output)
	}
}
```

Запустите тест

```bash
go test -v ./bench -run '^TestMeter$'
```

В обоих случаях ожидаем 12 входных и 4 выходных токена, количество частей ответа на расход не повлияло

## Как запустить агента без ввода с клавиатуры

У [первого агента](../01-how-to-build-an-agent/00-how-to-build-an-agent.md) каждый диалог начинался с приглашения `You:`, внутри контейнера некому ввести задачу, поэтому прочитаем её из файла

Соберём учебный FreeHand с одним инструментом, у Bash два аргумента – команда и время ожидания в секундах

```bash
mkdir -p freehand cmd/freehand
```

Создайте `freehand/agent.go`, для начала добавьте типы и функцию запуска команды

При отмене контекста остановим группу процессов, из длинного вывода оставим первые и последние 8192 байта, при этом `CombinedOutput` сначала собирает весь вывод в памяти

```go
package freehand

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Call struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}
type Reply struct {
	Text          string
	Calls         []Call
	Input, Output int
}
type Model func(context.Context, []Message) (Reply, error)

// Bash is for a disposable Linux workspace. It does not isolate a shell.
func Bash(ctx context.Context, dir string, call Call) string {
	if call.Timeout < 1 || call.Timeout > 86400 {
		return "invalid timeout"
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(call.Timeout)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", call.Command)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	data, err := cmd.CombinedOutput()
	status := "exit 0"
	if ctx.Err() != nil {
		status = "timeout"
	} else if err != nil {
		status = err.Error()
	}
	const half = 8192
	if len(data) > 2*half {
		data = append(append(data[:half:half], "\n...\n"...), data[len(data)-half:]...)
	}
	return status + "\n" + string(data)
}
```

Проверим запись файла, поиск одной строки и остановку команды `sleep 10`, когда до конца попытки осталось 100 миллисекунд

Создайте `freehand/agent_test.go`

```go
package freehand

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBash(t *testing.T) {
	d := t.TempDir()
	result := Bash(t.Context(), d, Call{"printf 'FizzBuzz\\n' > result.txt", 2})
	if result != "exit 0\n" {
		t.Fatal(result)
	}
	result = Bash(t.Context(), d, Call{"cat result.txt", 2})
	if result != "exit 0\nFizzBuzz\n" {
		t.Fatal(result)
	}
	t.Log(result)
}
func TestSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(path, []byte("13\n14\nFizzBuzz\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := Bash(t.Context(), dir, Call{"grep -n '^FizzBuzz$' sample.txt", 2})
	if got != "exit 0\n3:FizzBuzz\n" {
		t.Fatal(got)
	}
	t.Log(got)
}
func TestLimits(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if got := Bash(ctx, t.TempDir(), Call{"sleep 10", 30}); got != "timeout\n" {
		t.Fatal(got)
	}
	if got := Bash(t.Context(), t.TempDir(), Call{"printf '%020000d' 1", 2}); !strings.Contains(got, "\n...\n") || len(got) > 16400 {
		t.Fatal(len(got))
	}
}
```

Запустите тесты

```bash
go test -v ./freehand
```

В первом тесте получили `exit 0` и `FizzBuzz`, во втором – `3:FizzBuzz`, агент может найти нужную строку без передачи модели всего файла

В третьем тесте время на команду ограничили 30 секундами, но первым истёк общий лимит попытки

### Как передать модели результат команды

Добавьте в `import` файла `freehand/agent.go` четыре пакета

```go
"encoding/json"
"fmt"
"path/filepath"
"strings"
```

В конец файла добавьте функции чтения и записи истории, разрешим модели менять сообщения пользователя и свои ответы, системную инструкцию будем добавлять отдельно

```go
func Load(path string) ([]Message, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var history []Message
	if err = json.Unmarshal(data, &history); err != nil {
		return nil, err
	}
	if history == nil {
		return nil, fmt.Errorf("expected a JSON array")
	}
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			return nil, fmt.Errorf("unexpected role %q", m.Role)
		}
	}
	return history, nil
}

func save(path string, messages []Message) error {
	data, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
```

После каждой команды перечитаем историю с диска, если модель испортила формат, сохраним предыдущую историю и добавим сообщение об ошибке

На одну попытку дадим до 50 обращений к модели, в одном ответе может быть несколько команд

```go
func Run(ctx context.Context, dir, task string, model Model) (string, error) {
	path := filepath.Join(dir, "history.json")
	history := []Message{{"user", task}}
	if err := save(path, history); err != nil {
		return "", err
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return "", fmt.Errorf("set a task deadline")
	}
	in, out := 0, 0
	for turn := 1; turn <= 50; turn++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		prompt := fmt.Sprintf("Use bash. Choose timeout in seconds. You may edit history.json (array of user or assistant messages with string content). Reply without tools to finish. %.1fs left, total input %d, output %d.", time.Until(deadline).Seconds(), in, out)
		messages := append([]Message{{"system", prompt}}, history...)
		reply, err := model(ctx, messages)
		if err != nil {
			return "", err
		}
		in += reply.Input
		out += reply.Output
		if len(reply.Calls) == 0 {
			return reply.Text, nil
		}
		for _, call := range reply.Calls {
			result := Bash(ctx, dir, call)
			edited, err := Load(path)
			if err == nil {
				history = edited
			} else {
				result += "\nRejected edit: " + err.Error()
			}
			args, _ := json.Marshal(call)
			history = append(history, Message{"assistant", strings.TrimSpace(reply.Text + "\nbash " + string(args))}, Message{"user", result})
			if err := save(path, history); err != nil {
				return "", err
			}
		}
	}
	return "", fmt.Errorf("reached 50 turns")
}
```

Проверим цикл без API, вместо модели передадим функцию, которая сначала запишет некорректную историю, затем исправит её и в третьем вызове проверит, что получила

Добавьте в конец `freehand/agent_test.go`

```go
func TestHistory(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	count := 0
	_, err := Run(ctx, dir, "task", func(_ context.Context, m []Message) (Reply, error) {
		count++
		switch count {
		case 1:
			return Reply{Calls: []Call{{"echo '{}' > history.json", 1}}}, nil
		case 2:
			if m[1].Content != "task" || !strings.Contains(m[3].Content, "Rejected edit") {
				t.Fatal(m)
			}
			return Reply{Calls: []Call{{`echo '[{"role":"user","content":"short"}]' > history.json`, 1}}}, nil
		default:
			if len(m) != 4 || m[1].Content != "short" {
				t.Fatal(m)
			}
			return Reply{Text: "done"}, nil
		}
	})
	if err != nil || count != 3 {
		t.Fatal(count, err)
	}
}
```

Запустите проверку

```bash
go test -v ./freehand -run '^TestHistory$'
```

Если убрать из `Run` строку `history = edited`, третьему вызову достанется старая переписка, попробуйте и верните строку на место

### Подключение модели

Создайте `freehand/chat.go`, в запрос передадим историю и описание Bash, из ответа извлечём текст, команды и расход токенов

```go
package freehand

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
)

const tools = `[{"type":"function","function":{"name":"bash","description":"Execute Bash in the task directory.","parameters":{"type":"object","properties":{"command":{"type":"string"},"timeout":{"type":"integer","minimum":1,"maximum":86400}},"required":["command","timeout"]}}}]`

func Chat(ctx context.Context, messages []Message) (Reply, error) {
	var r Reply
	base := strings.TrimRight(os.Getenv("OPENAI_BASE_URL"), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	body, err := json.Marshal(map[string]any{"model": os.Getenv("OPENAI_MODEL"), "messages": messages, "tools": json.RawMessage(tools)})
	if err != nil {
		return r, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return r, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("OPENAI_API_KEY"))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return r, fmt.Errorf("chat: %s", res.Status)
	}
```

Обработаем ответ, если модель не запрашивала команды, проверим, что она завершила ответ сама, например при `finish_reason=length` текст мог оборваться

```go
	var answer struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string
				Calls   []struct {
					Function struct{ Name, Arguments string }
				} `json:"tool_calls"`
			}
		}
		Usage struct {
			Input  int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
		}
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return r, err
	}
	if len(answer.Choices) == 0 {
		return r, fmt.Errorf("no choices")
	}
	choice := answer.Choices[0]
	r.Text, r.Input, r.Output = choice.Message.Content, answer.Usage.Input, answer.Usage.Output
	for _, c := range choice.Message.Calls {
		var call Call
		if c.Function.Name != "bash" {
			return r, fmt.Errorf("unexpected tool")
		}
		if err := json.Unmarshal([]byte(c.Function.Arguments), &call); err != nil {
			return r, err
		}
		r.Calls = append(r.Calls, call)
	}
	if len(r.Calls) == 0 && choice.Finish != "stop" {
		return r, fmt.Errorf("stopped: %s", choice.Finish)
	}
	return r, nil
}
```

Теперь прочитаем задание из файла и установим общий лимит времени

Создайте `cmd/freehand/main.go`

```go
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"
	"workshop/freehand"
)

func main() {
	task := flag.String("task", "instruction.md", "task file")
	seconds := flag.Int("seconds", 120, "wall time")
	flag.Parse()
	prompt, err := os.ReadFile(*task)
	if err != nil {
		log.Fatal(err)
	}
	for _, key := range []string{"OPENAI_MODEL", "OPENAI_API_KEY"} {
		if os.Getenv(key) == "" {
			log.Fatal("set " + key)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*seconds)*time.Second)
	defer cancel()
	answer, err := freehand.Run(ctx, ".", string(prompt), freehand.Chat)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(answer)
}
```

Соберите исполняемый файл и проверьте параметры запуска

```bash
CGO_ENABLED=0 GOOS=linux go build -o freehand-agent ./cmd/freehand
./freehand-agent -help
```

У программы два параметра, `-task` задаёт путь к условию, `-seconds` ограничивает время работы

Bash выполняет команды с правами процесса, запускайте агента с моделью только в одноразовой изолированной среде без личных файлов и ключей, обычная сеть Docker допускает выход в интернет

## Как запустить одну попытку

Пусть Harbor поднимает окружение и проверяет файлы, а наша программа перед каждым запуском открывает отдельный порт для счётчика

```text
агент в Docker → адрес на мосту Docker → счётчик → модель
                                            ↓
                                       metrics.jsonl
проверка в отдельном контейнере → result.json
```

Создайте каталог для команды запуска

```bash
mkdir -p cmd/bench
```

Создайте `cmd/bench/main.go`, начнём со списка участников и параметров запуска, через `-agent` можно выбрать одного участника, без этого флага запустим всех по очереди

```go
package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"workshop/bench"
)

var agents = []struct{ name, adapter string }{
	{"opencode", "workshop_agents:PlainOpenCode"},
	{"google", "workshop_agents:GoogleHarness"},
	{"microsoft", "freehand.integrations.harbor:FreehandAgent"},
	{"local-harness", "workshop_agents:LocalHarness"},
	{"local-freehand", "workshop_agents:LocalFreeHand"},
}

func main() {
	task := flag.String("task", "", "path to sound-change-cascade")
	jobs := flag.String("jobs", "jobs/run-1", "new directory for one repetition")
	seconds := flag.Int("seconds", 600, "agent execution limit")
	only := flag.String("agent", "", "run only this agent")
	ollama := flag.Bool("ollama", false, "use qwen3.5:4b on local Ollama")
	flag.Parse()
	if filepath.Base(*task) != "sound-change-cascade" || *seconds < 1 || *seconds > 28800 {
		log.Fatal("expected -task path/to/sound-change-cascade and 1..28800 seconds")
	}
	if _, err := os.Stat(filepath.Join(*task, "task.toml")); err != nil {
		log.Fatal(err)
	}
	model, key, base := os.Getenv("OPENAI_MODEL"), os.Getenv("OPENAI_API_KEY"), os.Getenv("OPENAI_BASE_URL")
	if err := os.Unsetenv("OPENAI_API_KEY"); err != nil {
		log.Fatal(err)
	}
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	if *ollama {
		model, key, base = "qwen3.5:4b", "ollama", "http://127.0.0.1:11434/v1"
	}
	if key == "" || model == "" {
		log.Fatal("set OPENAI_API_KEY and OPENAI_MODEL or use -ollama")
	}
```

Проверим наличие программ только у выбранных участников, узнаем адрес моста Docker и создадим счётчик для каждой попытки

Старые результаты оставим на месте, для следующей попытки понадобится новый каталог

```go
	for name, path := range map[string]string{
		"opencode": os.Getenv("OPENCODE_BINARY"), "google": os.Getenv("OPENCODE_BINARY"),
		"local-harness": "terminal-agent", "local-freehand": "freehand-agent",
	} {
		if *only != "" && *only != name {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			log.Fatalf("%s: check OPENCODE_BINARY and build both agents before starting", name)
		}
	}
	bridge, err := exec.Command("docker", "network", "inspect", "bridge", "--format", "{{(index .IPAM.Config 0).Gateway}}").Output()
	if err != nil {
		log.Fatal(err)
	}
	host := strings.TrimSpace(string(bridge))
	if !net.ParseIP(host).IsPrivate() {
		log.Fatal("expected a private Docker bridge address")
	}
	plugin, err := filepath.Abs("harbor-adapters")
	if err != nil {
		log.Fatal(err)
	}
	ran := false
	for _, a := range agents {
		if *only != "" && *only != a.name {
			continue
		}
		ran = true
		if _, err := os.Stat(filepath.Join(*jobs, a.name)); !os.IsNotExist(err) {
			log.Fatal("choose a fresh directory for ", a.name)
		}
		if err := os.MkdirAll(*jobs, 0700); err != nil {
			log.Fatal(err)
		}
		meter := &bench.Meter{Model: model, Key: key, Upstream: base, Token: rand.Text(), Agent: a.name, Trial: filepath.Base(*jobs), File: filepath.Join(*jobs, "metrics.jsonl"), Ollama: *ollama, Standard: !*ollama && base == "https://api.openai.com/v1"}
		if err := run(meter, host, plugin, *jobs, *task, a.adapter, *seconds); err != nil {
			log.Fatal(err)
		}
	}
	if !ran {
		log.Fatal("unknown agent")
	}
}
```

В `task.toml` на выполнение задачи отведено 28 800 секунд, Harbor принимает множитель, поэтому для минутной попытки передадим `60 / 28800`

Запишем адрес счётчика и временный ключ в окружение дочернего процесса

```go
func run(m *bench.Meter, host, plugin, jobs, task, adapter string, seconds int) error {
	listener, err := net.Listen("tcp", host+":0")
	if err != nil {
		return err
	}
	server := http.Server{Handler: m}
	go server.Serve(listener)
	defer server.Close()
	base := "http://" + listener.Addr().String() + "/v1"
	args := []string{"run", "-p", task, "-a", adapter, "-m", "openai/" + m.Model, "--jobs-dir", jobs, "--job-name", m.Agent, "--agent-timeout-multiplier", strconv.FormatFloat(float64(seconds)/28800, 'g', -1, 64)}
	if m.Agent == "microsoft" {
		args = append(args, "--ak", "provider=openai-chat", "--ak", "api_base="+base, "--ae", "OPENAI_API_KEY=${OPENAI_API_KEY}")
	}
	cmd := exec.Command("harbor", args...)
	cmd.Env = append(os.Environ(), "LITELLM_LOCAL_MODEL_COST_MAP=True", "PYTHONPATH="+plugin, "OPENAI_API_KEY="+m.Token, "OPENAI_BASE_URL="+base, "OPENAI_MODEL="+m.Model, fmt.Sprintf("WORKSHOP_SECONDS=%d", seconds))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
```

Проверьте сборку и запустите все тесты

```bash
gofmt -w bench freehand cmd
go test ./...
go build ./cmd/...
```

### Как подключить адаптеры

Для этой части нужны ещё две зависимости – [адаптеры Harbor](../integrations/harbor/) для нашего задания и исходный проект агента из [второго занятия](../02-how_to_build_a_recursive_agent/01-how_to_build_a_recursive_agent.md)

В `ADAPTERS` укажите полный путь к каталогу с `workshop_agents.py` и `upstream.py`, в `HARNESS_SRC` – к своему проекту Harness² с `go.mod` и файлами агента

```bash
read -r -p 'Каталог адаптеров Harbor: ' ADAPTERS
read -r -p 'Каталог проекта Harness²: ' HARNESS_SRC
mkdir -p harbor-adapters
cp "$ADAPTERS"/{workshop_agents,upstream}.py harbor-adapters/
sed -i 's/^HERE = .*/HERE = Path(__file__).resolve().parent.parent/' harbor-adapters/workshop_agents.py
```

В копии адаптера изменили путь к исполняемым файлам, обе программы будут лежать в корне `agent-bench`

### Как передать задачу в Harness²

Вместо демонстрационных задач передадим в `RunTaskStream` одно условие из `instruction.md`, точку входа соберём отдельно, чтобы можно было продолжать работать с прежним агентом

```bash
mkdir -p harness
cp "$HARNESS_SRC"/{agent,executor,harness,loop,meta}.go "$HARNESS_SRC"/{go.mod,go.sum} harness/
```

Создайте `harness/terminal.go`, разрешим Bifrost подключаться к локальному счётчику на частном адресе моста Docker

```go
package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"

	"github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

// The meter listens on the Docker bridge address.
type benchmarkAccount struct{ *providerAccount }

func (a benchmarkAccount) GetConfigForProvider(provider schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	cfg, err := a.providerAccount.GetConfigForProvider(provider)
	if err != nil {
		return nil, err
	}
	endpoint, err := url.Parse(a.baseURL)
	if err != nil {
		return nil, err
	}
	cfg.NetworkConfig.AllowPrivateNetwork = net.ParseIP(endpoint.Hostname()).IsPrivate()
	return cfg, nil
}
```

В параллельном режиме при `k = 1` агент выполняет базовый прогон, по одной пробе для двух вариантов инструкций и одну композицию, в `/app` перенесём только файлы этой композиции

```go
func run() error {
	account, err := configuredAccount()
	if err != nil {
		return err
	}
	ctx := context.Background()
	sdk, err := bifrost.Init(ctx, schemas.BifrostConfig{Account: benchmarkAccount{account}})
	if err != nil {
		return err
	}
	defer sdk.Shutdown()
	base, err := InitStockHarness("base")
	if err != nil {
		return err
	}
	prompt, err := os.ReadFile("instruction.md")
	if err != nil {
		return err
	}
	cfg := Harness2Config{ExecutorModel: account.model, EditorModel: account.model, BudgetK: 1, Mode: "parallel", BaseHarness: base, LibraryDir: "library", RunsDir: "runs"}
	task := Task{ID: "sound-change-cascade", SourceDir: "source", Prompt: string(prompt)}
	client := NewAgent(sdk, account, nil, nil)
	if err := RunTaskStream(ctx, client, cfg, []Task{task}); err != nil {
		return err
	}
	// At k=1 the Go implementation adopts the only composition.
	output := filepath.Join(cfg.RunsDir, task.ID, "run_composed_1", "output")
	for _, name := range []string{"rules.json", "ordering.txt"} {
		data, err := os.ReadFile(filepath.Join(output, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join("/app", name), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

Для ручной проверки учебного проекта из `agent-bench` можно собрать обе программы отдельно

```bash
(cd harness && CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -o ../terminal-agent .)
CGO_ENABLED=0 GOOS=linux go build -o freehand-agent ./cmd/freehand
ls -lh terminal-agent freehand-agent
```

Для [пяти измерений](#подготовка-к-измерениям) вернитесь в `03-how-to-use-bench/final`. В готовом проекте [команда series](final/cmd/series/) собирает обе программы из исходников занятий и управляет повторами. В учебном `agent-bench` мы собрали отдельные компоненты этого процесса.

### Как проверить следующую правку

Сначала найдите повторяющуюся проблему в журнале

Затем измените одну вещь и запустите тот же набор проверок

| Наблюдение | Что меняем | Что сравниваем |
| --- | --- | --- |
| `old_str` нашлась в нескольких местах, агент изменил их все | В `EditFile` требуем одно совпадение при замене | Сколько попыток повредили соседний фрагмент |
| Агент читает большой файл ради одной строки | Даём `read_file` диапазон строк или предлагаем поиск через Bash | Входные токены и число запросов при том же результате |
| Модель заканчивает сразу после записи | Просим один раз применить правила к известным примерам | Доля решений, прошедших проверку на обучающих парах |
| В каждом запросе снова отправляется весь вывод команды | Сокращаем старые сообщения в истории | Размер следующих запросов и пропавшие из контекста сведения |

Повторное чтение может помочь найти ошибку, но добавляет запрос, если модель вызывает его отдельным ходом

## Сравнение с опубликованными результатами

В [исследовании Microsoft](https://arxiv.org/html/2612.02442v2#S4) на Terminal-Bench 4 для GPT-6-astra использовали 63 задачи и пять повторов

В таблице приведены средняя оценка, стоимость и время на задачу

| Участник | Оценка | Доллары США | Минуты |
| --- | ---: | ---: | ---: |
| OpenCode | 54.3% | 5.33 | 21.2 |
| FreeHand Microsoft | 57.1% | 3.34 | 18.7 |

Разница составила 2.8 процентного пункта, 1.99 доллара и 2.5 минуты на задачу в пользу FreeHand

В [экспериментах Harness²](https://arxiv.org/html/2610.14224v1#S3) авторы использовали WorkBuddy-Bench, JobBench и LAB

Чтобы сопоставить результаты с данными Microsoft, потребуется запустить Harness² на тех же задачах Terminal-Bench с той же моделью и числом повторов

В [методике Artificial Analysis](https://artificialanalysis.ai/methodology/coding-agents-benchmarking/) итоговая оценка объединяет несколько бенчмарков, из неё нельзя узнать, сколько стоило решение одной нашей задачи

В [следующем занятии](../04-how-to-build-free-hand/04-how-to-build-free-hand.md) возьмём файл из одной строки и проверим, сколько запросов добавляет повторное чтение и что изменится, если сократить историю диалога
