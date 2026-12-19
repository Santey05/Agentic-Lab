# Урок 2: инструмент через MCP

Jira: [KAN-13](https://santey05.atlassian.net/browse/KAN-13).

## Что изменилось после первого урока

В первом уроке Go-исполнитель сам читал разрешённый файл. Теперь чтение выполняет
отдельный процесс MCP-сервера. Исполнитель стал также MCP-клиентом: он получает
описание инструмента от сервера и передаёт запрос модели этому серверу.

```mermaid
sequenceDiagram
    participant E as Исполнитель и MCP-клиент
    participant M as Qwen через API LM Studio
    participant S as MCP-сервер: отдельный процесс
    participant F as Учебный файл
    E->>S: Запуск фиксированного бинарника с -mcp-server
    E->>S: initialize
    S->>E: Версия протокола и возможности
    E->>S: tools/list
    S->>E: Схема read_project_file
    E->>M: Задание и схема инструмента
    M->>E: tool_call read_project_file
    E->>S: tools/call
    S->>S: Проверка пути и аргументов
    S->>F: Чтение разрешённого файла
    F->>S: Искусственный текст
    S->>E: Результат инструмента
    E->>M: Сообщение tool с результатом
    M->>E: Ответ с маркером
```

## Термины на нашем примере

- **Модель:** Qwen, загруженная в LM Studio. Запрашивает действие, но не открывает файл.
- **Исполнитель:** Go-программа, которая ведёт диалог с моделью и проверяет её запросы.
- **MCP-клиент:** часть исполнителя, которая обнаруживает и вызывает инструменты сервера.
- **MCP-сервер:** отдельный процесс этого же бинарника в режиме `-mcp-server`. Проверяет
  разрешения и читает единственный учебный файл.
- **stdio:** канал между процессами через stdin/stdout. MCP-серверу не требуется порт.
- **API LM Studio:** отдельное HTTP-соединение исполнителя с моделью на
  `http://127.0.0.1:1234`; оно остаётся даже при использовании MCP.

Мы не добавляли сервер в настройки LM Studio и не подключали его к этому чату
Codex. MCP-клиент в этом опыте — наша программа. Jira/GitHub использует координатор
через уже подключённые плагины, локальная модель не получает эти доступы.

MCP стандартизирует обмен описаниями инструментов и их вызовами. Он сам по себе
не создаёт разрешения, изоляцию ОС или автоматическую команду разработчиков.

## Запуск из корня проекта

Нужны загруженная Qwen, работающий сервер LM Studio и Go не ниже 1.25.
В проекте уже использован Go 1.27.5 из `work/go-toolchain/go/`.
Официальный MCP SDK зафиксирован как `github.com/modelcontextprotocol/go-sdk v1.9.0`;
зависимости и контрольные суммы находятся в go.mod/go.sum.

```powershell
$projectRoot = (Get-Location).Path
$env:GOENV = 'off'
$env:GOTOOLCHAIN = 'local'
$env:GOTELEMETRY = 'off'
$env:GOPATH = Join-Path $projectRoot 'work/go-path'
$env:GOCACHE = Join-Path $projectRoot 'work/go-cache'
$env:GOTMPDIR = Join-Path $projectRoot 'work/go-tmp'
New-Item -ItemType Directory -Force $env:GOTMPDIR | Out-Null
& ./work/go-toolchain/go/bin/go.exe -C tools/local-agent test -v ./...
& ./work/go-toolchain/go/bin/go.exe -C tools/local-agent vet ./...
& ./work/go-toolchain/go/bin/go.exe -C tools/local-agent build -o "$projectRoot/work/local-agent.exe" .
$modelId = 'qwen3.5-9b-the-defiant-fable-uncensored-heretic-neo-imatrix-max-mtp'
& ./work/local-agent.exe -mcp -model $modelId
```

Если загружена другая модель, её ID можно получить так:

```powershell
(Invoke-RestMethod http://127.0.0.1:1234/v1/models).data | Select-Object id
```

Не нужно отдельно запускать `-mcp-server`: клиент сам запускает дочерний процесс
и закрывает соединение по окончании опыта. Без `-mcp` работает прямой режим урока 1.

## Результат реального запуска

19 декабря 2026 года локальная Qwen завершила полный цикл. Существенная часть
вывода, без служебных подробностей:

```text
MCP INITIALIZED: 2026-07-28
MCP tools/list: read_project_file
MODEL TOOL REQUEST: read_project_file lessons/01-lm-studio/task.txt
MCP tools/call: read_project_file
EXECUTOR: allowed; read completed
MODEL ANSWER: AGENTIC-LAB-READ-TOOL-01
VERIFIED: tool called, allowlisted file read, marker returned
```

Локальная трасса: ignored `work/lesson-02-mcp-transcript.txt`.
Сборка, go vet и тесты прошли, включая настоящий MCP stdio-обмен с дочерним
процессом, чтение файла, отказ сервера на запрещённый путь и лишние аргументы,
отказ неизвестному инструменту и проверку ошибочного результата.
Прежний тест создания символьной ссылки по-прежнему пропущен из-за прав Windows.

## Разрешения и ограничения

Доступен только `lessons/01-lm-studio/task.txt`, максимум 4 KiB. И клиент, и сервер
проверяют запрос; сервер не доверяет даже вызову, который обошёл проверку клиента.
Модель не выбирает исполняемый файл или аргументы запуска. Запускается текущий
бинарник с фиксированным флагом, без shell. Это не инструмент запуска команд для модели.

MCP-кадры и ответы LM Studio ограничены 1 MiB, весь опыт — 150 секундами;
диалог допускает одно чтение и не более четырёх ответов модели. HTTP LM Studio
ограничен loopback, без прокси и redirect. Stdout серверного процесса предназначен
только для протокола, диагностические сообщения идут в stderr.

Отдельный процесс не является песочницей: у него остаются права текущего пользователя.
Изоляция файловой системы, защита от конкурентной подмены каталогов и безопасное
выполнение команд ещё не реализованы. Учебный каталог нельзя изменять параллельно
опыту. Shell, запись, секреты и выписки через инструменты не предоставлены.

## Официальные источники

- [Go MCP SDK v1.9.0: сервер и клиент stdio](https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/README.md).
- [Клиент обнаружения возможностей](https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/examples/client/listfeatures/main.go).
- [Зависимости и требование Go SDK](https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/go.mod).

Следующий этап команды разработки — отдельно подготовить ограниченную среду для
изменений кода и независимый запуск Codex CLI. Этот урок ещё не реализует эти роли.
