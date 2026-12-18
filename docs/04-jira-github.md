# Связь Jira и GitHub

Jira: `santey05.atlassian.net`, проект `KAN`.
GitHub: `Santey05/Agentic-Lab`.

## Правила связи

- Название ветки содержит ключ задачи: `codex/KAN-2-jira-github-integration`.
- Сообщение коммита содержит ключ: `KAN-2 docs: describe Jira and GitHub integration`.
- Заголовок Pull Request также содержит `KAN-2`.
- Ссылка в комментарии Jira не заменяет проверку автоматического появления данных в Development.

## Проверка готовности

1. GitHub for Atlassian установлен на сайт Jira.
2. Приложению предоставлен доступ только к согласованному репозиторию.
3. Созданы ветка, коммит и Pull Request с ключом KAN-2.
4. Jira автоматически показывает их в Development задачи KAN-2.
5. Через MCP проверены результаты; в KAN-2 записаны ссылки и итог проверки.

Тестовый Pull Request содержит только документацию и не требует изменений продукта.
Секреты, PDF-выписки и банковские данные не публикуются.

## Границы подключений

Atlassian MCP и GitHub MCP дают координатору инструменты работы с сервисами.
GitHub for Atlassian отдельно передаёт события разработки из GitHub в Jira.
Разрешения этих подключений проверяются независимо.

## Источник

[Официальная инструкция Atlassian](https://support.atlassian.com/jira-cloud-administration/docs/integrate-with-github/).
