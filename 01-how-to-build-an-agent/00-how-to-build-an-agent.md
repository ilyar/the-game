# Агент на Go: как найти, прочитать и изменить файл

Попросим агента изменить программу так, чтобы она печатала 15 строк вместо 100, имя файла ему не скажем

Для начала напишем чат в терминале, затем научим агента читать файлы, искать их и вносить изменения

За основу взял статью Торстена Болла [How to Build an Agent](https://ampcode.com/notes/how-to-build-an-agent), для работы с разными провайдерами будем использовать [Bifrost](https://docs.getbifrost.ai/quickstart/go-sdk/setting-up)

## Подготовка проекта

Понадобятся [Go](https://go.dev/dl/) версии 1.27.4 или новее и ключ одного провайдера, для проверки результата в конце занятия будем использовать [Node.js](https://nodejs.org/)

Создайте проект в пустом каталоге

```bash
mkdir agent-workshop
cd agent-workshop
go mod init agent
go mod edit -go=1.27.4
go mod edit -replace=github.com/mark3labs/mcp-go=github.com/maximhq/mcp-go@v0.0.0-20261102181017-b7da3bc145a1
go mod edit -require=github.com/maximhq/bifrost/core@v1.16.0
go mod edit -require=github.com/joho/godotenv@v1.5.1
touch main.go
```

В Bifrost используется своя версия `mcp-go`, поэтому указываем её в нашем `go.mod` через `-replace`

Выберите модель с поддержкой вызова инструментов и задайте две переменные в том же терминале, например для OpenAI замените значения в кавычках на свои

```bash
export OPENAI_API_KEY="<KEY>"
export OPENAI_MODEL="<MODEL>"
```

| Провайдер | Ключ | Модель | Необязательный адрес |
| --- | --- | --- | --- |
| OpenAI | `OPENAI_API_KEY` | `OPENAI_MODEL` | `OPENAI_BASE_URL` |
| Anthropic | `ANTHROPIC_API_KEY` | `ANTHROPIC_MODEL` | `ANTHROPIC_BASE_URL` |
| Gemini | `GOOGLE_API_KEY` | `GOOGLE_MODEL` | `GOOGLE_GEMINI_BASE_URL` |

Если удобнее использовать `.env`, запишите в него эти же две строки без `export`, переменные из окружения имеют приоритет

Оставьте ключ только одного провайдера, адрес API понадобится, если хотите заменить стандартный

Работайте в изолированном окружении без личных файлов

Агент сможет читать и менять файлы с правами вашего пользователя даже за пределами проекта, содержимое прочитанных файлов попадёт в запрос к модели, учитывайте это при работе с `.env`

## Чат в терминале

Начнём с одной задачи – попросим модель придумать слово, а следующим сообщением попросим его повторить

Откройте `main.go`, первые четыре блока кода добавляйте друг за другом

Сначала определим, к какой модели будем отправлять запросы, по ключу выберем провайдера, по префиксу найдём имя модели

```go
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

type providerAccount struct {
	provider            schemas.ModelProvider
	model, key, baseURL string
}

func configuredAccount() (*providerAccount, error) {
	type providerEnv struct {
		provider       schemas.ModelProvider
		prefix, urlVar string
	}
	var selected *providerEnv
	var key string
	for _, cfg := range []providerEnv{
		{schemas.OpenAI, "OPENAI", "OPENAI_BASE_URL"},
		{schemas.Anthropic, "ANTHROPIC", "ANTHROPIC_BASE_URL"},
		{schemas.Gemini, "GOOGLE", "GOOGLE_GEMINI_BASE_URL"},
	} {
		value := strings.TrimSpace(os.Getenv(cfg.prefix + "_API_KEY"))
		if value == "" {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("both %s_API_KEY and %s_API_KEY are set; configure one provider", selected.prefix, cfg.prefix)
		}
		selected = &cfg
		key = value
	}
	if selected == nil {
		return nil, fmt.Errorf("set one provider key: OPENAI_API_KEY, ANTHROPIC_API_KEY or GOOGLE_API_KEY")
	}
	cfg := selected
	model := strings.TrimSpace(os.Getenv(cfg.prefix + "_MODEL"))
	if model == "" {
		return nil, fmt.Errorf("%s_API_KEY is set; set %s_MODEL", cfg.prefix, cfg.prefix)
	}
	url := strings.TrimRight(strings.TrimSpace(os.Getenv(cfg.urlVar)), "/")
	// Bifrost appends /v1/chat/completions for OpenAI and /models/... for Gemini.
	switch cfg.provider {
	case schemas.OpenAI:
		url = strings.TrimSuffix(url, "/v1")
	case schemas.Gemini:
		if url != "" && !strings.HasSuffix(url, "/v1beta") && !strings.HasSuffix(url, "/v1") {
			url += "/v1beta"
		}
	}
	return &providerAccount{cfg.provider, model, key, url}, nil
}
```

Через эти три метода Bifrost узнает, какой провайдер настроен, какой ключ использовать и куда отправлять запросы

```go
func (a *providerAccount) GetConfiguredProviders() ([]schemas.ModelProvider, error) {
	return []schemas.ModelProvider{a.provider}, nil
}
func (a *providerAccount) GetKeysForProvider(_ context.Context, provider schemas.ModelProvider) ([]schemas.Key, error) {
	if provider != a.provider {
		return nil, fmt.Errorf("unconfigured provider %s", provider)
	}
	return []schemas.Key{{ID: string(provider), Value: *schemas.NewSecretVar(a.key), Weight: 1, Models: schemas.WhiteList{a.model}}}, nil
}
func (a *providerAccount) GetConfigForProvider(provider schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	if provider != a.provider {
		return nil, fmt.Errorf("unconfigured provider %s", provider)
	}
	return &schemas.ProviderConfig{NetworkConfig: schemas.NetworkConfig{BaseURL: a.baseURL}}, nil
}
```

Теперь сам агент, передадим ему клиент Bifrost, настройки и функцию, которая читает реплику пользователя

В `Run` заведём список сообщений `conversation`, на каждой итерации добавим в него реплику пользователя, отправим всю переписку модели и сохраним её ответ

```go
func NewAgent(
	client *bifrost.Bifrost,
	account *providerAccount,
	getUserMessage func() (string, bool),
) *Agent {
	return &Agent{
		client: client, account: account,
		getUserMessage: getUserMessage,
	}
}

type Agent struct {
	client         *bifrost.Bifrost
	account        *providerAccount
	getUserMessage func() (string, bool)
}

func (a *Agent) Run(ctx context.Context) error {
	var conversation []schemas.ChatMessage
	requestCtx, cancel := schemas.NewBifrostContextWithCancel(ctx)
	defer cancel()
	fmt.Printf("Chat with %s (%s)\n", a.account.model, a.account.provider)
	for {
		fmt.Print("You: ")
		input, ok := a.getUserMessage()
		if !ok {
			return nil
		}
		conversation = append(conversation, schemas.ChatMessage{Role: "user", Content: &schemas.ChatMessageContent{ContentStr: &input}})
		response, err := a.client.ChatCompletionRequest(requestCtx, &schemas.BifrostChatRequest{
			Provider: a.account.provider, Model: a.account.model, Input: conversation,
			Params: &schemas.ChatParameters{MaxCompletionTokens: bifrost.Ptr(1024)},
		})
		if err != nil {
			return fmt.Errorf("%s: %s", a.account.provider, err.GetErrorString())
		}
		if len(response.Choices) == 0 || response.Choices[0].Message == nil {
			return fmt.Errorf("provider returned no assistant message")
		}
		msg := response.Choices[0].Message
		conversation = append(conversation, *msg)
		if msg.Content != nil {
			if msg.Content.ContentStr != nil {
				fmt.Println(*msg.Content.ContentStr)
			}
			for _, block := range msg.Content.ContentBlocks {
				if block.Text != nil {
					fmt.Println(*block.Text)
				}
			}
		}
	}
}
```

Осталось связать агента с терминалом, `scanner.Scan()` ждёт очередную строку, когда ввод закончится, `Run` вернёт управление в `main`

```go
func main() {
	// The environment can be configured entirely without a .env file
	_ = godotenv.Load()
	account, err := configuredAccount()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	client, err := bifrost.Init(context.Background(), schemas.BifrostConfig{Account: account})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer client.Shutdown()

	scanner := bufio.NewScanner(os.Stdin)
	getUserMessage := func() (string, bool) {
		if !scanner.Scan() {
			return "", false
		}
		return scanner.Text(), true
	}

	agent := NewAgent(client, account, getUserMessage)
	err = agent.Run(context.Background())
	if err != nil {
		fmt.Printf("Error: %s\n", err.Error())
	}
}
```

Загрузите зависимости и запустите чат

```bash
go mod tidy
go run .
```

Попробуйте такой диалог, слово у вас может быть другим

```text
You: Придумай одно слово
Маяк
You: Какое слово ты придумал?
Маяк
```

Закройте чат через `Ctrl+D`, закомментируйте в `Run` строку `conversation = append(conversation, *msg)` и повторите опыт

Теперь во втором запросе модель получит обе ваши реплики, а слова, которое она придумала, там не будет

Верните строку на место, дальше нам понадобится хранить в истории ещё и результаты вызова инструментов

## Как прочитать файл

Запишем в файл случайное число и снова запустим чат

```bash
echo "$RANDOM" > number.txt
go run .
```

Спросите «Какое число записано в number.txt?»

В запросе к модели есть имя файла, откуда ей взять число?

Договоримся с моделью, что она может попросить нашу программу вызвать `read_file` и передать ей имя файла, программа прочитает файл и отправит содержимое модели

Завершите чат и добавьте зависимость для описания аргументов инструмента

```bash
go mod edit -require=github.com/invopop/jsonschema@v0.14.0
```

В `import` добавьте `"encoding/json"` после `"context"`, а `"github.com/invopop/jsonschema"` перед `"github.com/joho/godotenv"`

```go
"encoding/json"
"github.com/invopop/jsonschema"
```

Перед `func NewAgent` добавьте описание инструмента, модели будем передавать имя, описание и схему аргументов, сама функция останется у нас

```go
type ToolDefinition struct {
	Name        string                          `json:"name"`
	Description string                          `json:"description"`
	InputSchema *schemas.ToolFunctionParameters `json:"input_schema"`
	Function    func(input json.RawMessage) (string, error)
}
```

Чтобы не описывать аргументы дважды, получим схему из структуры Go, а когда модель пришлёт аргументы в JSON, преобразуем их обратно в структуру с помощью `decodeTool`

```go
func GenerateSchema[T any]() *schemas.ToolFunctionParameters {
	reflector := jsonschema.Reflector{
		AllowAdditionalProperties: false,
		DoNotReference:            true,
	}
	var v T

	schema := reflector.Reflect(v)

	schema.Required = nil
	data, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	var params schemas.ToolFunctionParameters
	if err := json.Unmarshal(data, &params); err != nil {
		panic(err)
	}
	return &params
}

func decodeTool[T any](fn func(T) (string, error)) func(json.RawMessage) (string, error) {
	return func(raw json.RawMessage) (string, error) {
		var args T
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", err
		}
		return fn(args)
	}
}
```

У `read_file` один аргумент – путь к файлу, всё чтение занимает две строки в конце этого блока

```go
var ReadFileDefinition = ToolDefinition{
	Name:        "read_file",
	Description: "Read the contents of a given relative file path. Use this when you want to see what's inside a file. Do not use this with directory names.",
	InputSchema: GenerateSchema[ReadFileInput](),
	Function:    ReadFile,
}

type ReadFileInput struct {
	Path string `json:"path" jsonschema_description:"The relative path of a file in the working directory."`
}

var ReadFile = decodeTool(func(args ReadFileInput) (string, error) {

	content, err := os.ReadFile(args.Path)
	return string(content), err
})
```

### Как вернуть модели результат

Замените в `main.go` всё от `func NewAgent` до начала `func main` следующими тремя блоками, саму `main` пока оставьте

Передадим агенту список доступных инструментов

```go
func NewAgent(
	client *bifrost.Bifrost,
	account *providerAccount,
	getUserMessage func() (string, bool),
	tools []ToolDefinition,
) *Agent {
	return &Agent{
		client: client, account: account,
		getUserMessage: getUserMessage,
		tools:          tools,
	}
}

type Agent struct {
	client         *bifrost.Bifrost
	account        *providerAccount
	getUserMessage func() (string, bool)
	tools          []ToolDefinition
}
```

Раньше после ответа модели мы сразу ждали следующую реплику пользователя, теперь у нас появится ещё один цикл

Если модель попросила прочитать файл, выполним её запрос и добавим сообщение с ролью `tool`, по `ToolCallID` модель поймёт, к какому вызову относится результат

Отправим дополненную историю модели ещё раз, к пользователю вернёмся, когда в ответе не останется вызовов инструментов

```go
func (a *Agent) Run(ctx context.Context) error {
	var conversation []schemas.ChatMessage
	var tools []schemas.ChatTool
	for _, tool := range a.tools {
		tools = append(tools, schemas.ChatTool{
			Type: "function",
			Function: &schemas.ChatToolFunction{
				Name: tool.Name, Description: &tool.Description, Parameters: tool.InputSchema,
			},
		})
	}
	requestCtx, cancel := schemas.NewBifrostContextWithCancel(ctx)
	defer cancel()
	fmt.Printf("Chat with %s (%s)\n", a.account.model, a.account.provider)
	for {
		fmt.Print("You: ")
		input, ok := a.getUserMessage()
		if !ok {
			return nil
		}
		conversation = append(conversation, schemas.ChatMessage{Role: "user", Content: &schemas.ChatMessageContent{ContentStr: &input}})
		for {
			response, err := a.client.ChatCompletionRequest(requestCtx, &schemas.BifrostChatRequest{
				Provider: a.account.provider, Model: a.account.model, Input: conversation,
				Params: &schemas.ChatParameters{Tools: tools, MaxCompletionTokens: bifrost.Ptr(1024)},
			})
			if err != nil {
				return fmt.Errorf("%s: %s", a.account.provider, err.GetErrorString())
			}
			if len(response.Choices) == 0 || response.Choices[0].Message == nil {
				return fmt.Errorf("provider returned no assistant message")
			}
			msg := response.Choices[0].Message
			conversation = append(conversation, *msg)
			if msg.Content != nil {
				if msg.Content.ContentStr != nil {
					fmt.Println(*msg.Content.ContentStr)
				}
				for _, block := range msg.Content.ContentBlocks {
					if block.Text != nil {
						fmt.Println(*block.Text)
					}
				}
			}
			if msg.ChatAssistantMessage == nil || len(msg.ToolCalls) == 0 {
				break
			}
			for _, call := range msg.ToolCalls {
				if call.Function.Name == nil {
					return fmt.Errorf("tool call missing function name")
				}
				result, toolErr := a.executeTool(*call.Function.Name, json.RawMessage(call.Function.Arguments))
				if toolErr != nil {
					result = toolErr.Error()
				}
				conversation = append(conversation, schemas.ChatMessage{
					Role:            "tool",
					Content:         &schemas.ChatMessageContent{ContentStr: &result},
					ChatToolMessage: &schemas.ChatToolMessage{ToolCallID: call.ID, IsError: bifrost.Ptr(toolErr != nil)},
				})
			}
		}
	}
}
```

В `executeTool` найдём функцию по имени и напечатаем в терминале, что именно попросила модель

```go
func (a *Agent) executeTool(name string, input json.RawMessage) (string, error) {
	for _, tool := range a.tools {
		if tool.Name == name {
			fmt.Printf("tool: %s(%s)\n", name, input)
			return tool.Function(input)
		}
	}
	return "", fmt.Errorf("unknown tool %q", name)
}
```

В `main` замените строку `agent := NewAgent(client, account, getUserMessage)` этим блоком

```go
	tools := []ToolDefinition{
		ReadFileDefinition,
	}
	agent := NewAgent(client, account, getUserMessage, tools)
```

Запустите программу и повторите вопрос про число

```bash
go mod tidy
go run .
```

Теперь в терминале увидите вызов инструмента

```text
You: Какое число записано в number.txt?
tool: read_file({"path":"number.txt"})
```

Сверьте ответ с выводом `cat number.txt` во втором терминале из того же каталога

А теперь попросите прочитать `missing.txt`, в этот раз в историю попадёт текст ошибки из `os.ReadFile`, посмотрите, как на неё отреагирует модель

## Как найти файл

Закройте чат и переименуйте файл

```bash
mv number.txt "number-$RANDOM.txt"
```

Попробуйте снова запустить `go run .` и спросить «Какое число записано в файле с расширением txt?»

У нас есть инструмент для чтения, но для его вызова нужно знать путь, добавим `list_files`

Закройте чат, в `import` добавьте `"path/filepath"`, а перед `func NewAgent` вставьте следующий блок

Если модель не укажет каталог, начнём с текущего, `filepath.Walk` обойдёт и вложенные каталоги, к их именам добавим `/`

```go
var ListFilesDefinition = ToolDefinition{
	Name:        "list_files",
	Description: "List files and directories at a given path. If no path is provided, lists files in the current directory.",
	InputSchema: GenerateSchema[ListFilesInput](),
	Function:    ListFiles,
}

type ListFilesInput struct {
	Path string `json:"path,omitempty" jsonschema_description:"Optional relative path to list files from. Defaults to current directory if not provided."`
}

var ListFiles = decodeTool(func(args ListFilesInput) (string, error) {

	dir := "."
	if args.Path != "" {
		dir = args.Path
	}

	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		if relPath != "." {
			if info.IsDir() {
				files = append(files, relPath+"/")
			} else {
				files = append(files, relPath)
			}
		}
		return nil
	})

	if err != nil {
		return "", err
	}

	result, err := json.Marshal(files)
	return string(result), err
})
```

В `main` замените объявление `tools` и строку создания агента

```go
	tools := []ToolDefinition{
		ReadFileDefinition,
		ListFilesDefinition,
	}
	agent := NewAgent(client, account, getUserMessage, tools)
```

Запустите `go run .` и повторите вопрос, теперь агент может выяснить имя файла и сразу прочитать его

```text
You: Какое число записано в файле с расширением txt?
tool: list_files({})
tool: read_file({"path":"number-7319.txt"})
```

Число в имени файла и число внутри него мы получили двумя разными вызовами `$RANDOM`, проверьте ответ командой `cat number-*.txt`

## Как изменить файл

Завершите чат, осталось добавить `edit_file`, у него три аргумента – путь к файлу, фрагмент, который нужно найти, и текст, которым его нужно заменить

Если файла ещё нет, передадим пустую строку в `old_str`, а в `new_str` – содержимое нового файла

Перед `func NewAgent` добавьте описание инструмента и функцию создания файла

```go
var EditFileDefinition = ToolDefinition{
	Name: "edit_file",
	Description: `Make edits to a text file.
Replaces 'old_str' with 'new_str' in the given file. 'old_str' and 'new_str' MUST be different from each other.
If the file specified with path doesn't exist, it will be created.
`,
	InputSchema: GenerateSchema[EditFileInput](),
	Function:    EditFile,
}

type EditFileInput struct {
	Path   string `json:"path" jsonschema_description:"The path to the file"`
	OldStr string `json:"old_str" jsonschema_description:"Text to search for - must match exactly and all matches are replaced"`
	NewStr string `json:"new_str" jsonschema_description:"Text to replace old_str with"`
}

func createNewFile(filePath, content string) (string, error) {
	dir := filepath.Dir(filePath)
	if dir != "." {
		err := os.MkdirAll(dir, 0755)
		if err != nil {
			return "", fmt.Errorf("failed to create directory: %w", err)
		}
	}

	err := os.WriteFile(filePath, []byte(content), 0644)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %w", err)
	}

	return fmt.Sprintf("Successfully created file %s", filePath), nil
}
```

Для существующего файла потребуем точное совпадение, обратите внимание, что `strings.ReplaceAll` заменит все вхождения, поэтому лучше передать условие цикла целиком, особенно если число `100` встречается в программе несколько раз

```go
var EditFile = decodeTool(func(args EditFileInput) (string, error) {

	if args.Path == "" || args.OldStr == args.NewStr {
		return "", fmt.Errorf("invalid input parameters")
	}

	content, err := os.ReadFile(args.Path)
	if err != nil {
		if os.IsNotExist(err) && args.OldStr == "" {
			return createNewFile(args.Path, args.NewStr)
		}
		return "", err
	}

	oldContent := string(content)
	if args.OldStr == "" {
		return "", fmt.Errorf("file already exists; specify old_str")
	}
	if !strings.Contains(oldContent, args.OldStr) {
		return "", fmt.Errorf("old_str not found in file")
	}

	newContent := strings.ReplaceAll(oldContent, args.OldStr, args.NewStr)
	err = os.WriteFile(args.Path, []byte(newContent), 0644)
	if err != nil {
		return "", err
	}

	return "OK", nil
})
```

В `main` ещё раз замените объявление `tools` и строку создания агента

```go
	tools := []ToolDefinition{
		ReadFileDefinition,
		ListFilesDefinition,
		EditFileDefinition,
	}
	agent := NewAgent(client, account, getUserMessage, tools)
```

## Проверка на FizzBuzz

```bash
go run .
```

Попросите «Создай fizzbuzz.js для Node.js, печатай числа от 1 до 100 по одному в строке, вместо кратных трём выводи Fizz, кратных пяти – Buzz, кратных обоим – FizzBuzz»

Во втором терминале посмотрите, что агент записал в файл, перед запуском проверьте код

```bash
cat fizzbuzz.js
node fizzbuzz.js | wc -l
```

Если получили 100 строк, закройте чат через `Ctrl+D` и запустите `go run .` заново, чтобы в истории не осталось ни имени файла, ни его содержимого

Попросите «Найди программу на JavaScript и измени её так, чтобы она печатала числа от 1 до 15 включительно по тем же правилам»

Посмотрите, какие инструменты вызвала модель, вот пример для программы с условием `i <= 100`

```text
tool: list_files({"path":"."})
tool: read_file({"path":"fizzbuzz.js"})
tool: edit_file({"path":"fizzbuzz.js","old_str":"i <= 100","new_str":"i <= 15"})
```

Проверьте изменённый код, количество строк и последние три строки

```bash
cat fizzbuzz.js
node fizzbuzz.js | wc -l
node fizzbuzz.js | tail -3
```

Ожидаем такой результат от двух последних команд

```text
15
13
14
FizzBuzz
```

Мы один раз написали цикл, который возвращает модели результаты вызовов, для поиска и правки файлов хватило добавить две функции и зарегистрировать их в `main`

В [следующем занятии](../02-how_to_build_a_recursive_agent/01-how_to_build_a_recursive_agent.md) проверим, как агент меняет собственные инструкции, если вместо `FizzBuzz` на строке 15 получилось `Fizz`
