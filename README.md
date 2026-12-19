# Agentic Lab

Учебный проект по агентской разработке. Первый практический продукт — веб-приложение для анализа банковских PDF-выписок. Требования и технические решения фиксируем по мере постановки задач.

Правила работы агентов: [AGENTS.md](AGENTS.md).

## Статус

Работа с Jira KAN ведётся через Atlassian MCP, с GitHub `Santey05/Agentic-Lab` — через GitHub MCP. Запись и автоматическая связь задач с ветками, коммитами и PR проверены. Первая продуктовая задача — [KAN-4](https://santey05.atlassian.net/browse/KAN-4), подзадачи KAN-5–7.

Согласован стек: React + TypeScript, Go и SQLite. Архитектура и дизайн уточняются в [KAN-9](https://santey05.atlassian.net/browse/KAN-9).

Неиспользуемые Python-скрипты удалены. Go-эксперимент и исторический результат проверки PDF: [tools/go-pdf-spike](tools/go-pdf-spike/README.md).

Первая задача: [загрузка и разбор PDF-выписки](docs/01-first-task.md).

Процесс обучения и роли: [docs/00-workflow.md](docs/00-workflow.md).

## Практические уроки

- [Инструмент чтения через MCP](docs/05-mcp-lesson.md).
- [Ограниченная запись кода через MCP](docs/06-write-lesson.md).
- [Независимое read-only ревью через Codex CLI](docs/07-codex-cli-review.md).
