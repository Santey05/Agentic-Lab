"""Однократная постановка первой задачи в Jira KAN через REST API."""

import base64
import json
import sys
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen

sys.stdout.reconfigure(encoding="utf-8")
ROOT = Path(__file__).resolve().parent.parent
BASE = "https://santey05.atlassian.net/rest/api/3"


def auth():
    values = {}
    for line in (ROOT / "secrets" / ".env").read_text(encoding="utf-8-sig").splitlines():
        if line.strip() and not line.lstrip().startswith("#") and "=" in line:
            key, value = line.split("=", 1)
            values[key.strip()] = value.strip()
    pair = f"{values['JIRA_EMAIL']}:{values['JIRA_API_TOKEN']}".encode("utf-8")
    return "Basic " + base64.b64encode(pair).decode("ascii")


def request(path, authorization, payload=None):
    data = json.dumps(payload, ensure_ascii=False).encode("utf-8") if payload is not None else None
    headers = {"Authorization": authorization, "Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    try:
        with urlopen(Request(BASE + path, data=data, headers=headers), timeout=30) as response:
            return response.status, json.load(response)
    except HTTPError as error:
        print("Jira API error:", error.code, path.split("?")[0])
        raise


def adf(lines):
    return {"type": "doc", "version": 1, "content": [
        {"type": "paragraph", "content": [{"type": "text", "text": line}]}
        for line in lines
    ]}


def create(authorization, summary, lines, issue_type, parent=None):
    fields = {
        "project": {"key": "KAN"},
        "issuetype": {"id": issue_type},
        "summary": summary,
        "description": adf(lines),
    }
    if parent:
        fields["parent"] = {"key": parent}
    _, result = request("/issue", authorization, {"fields": fields})
    print("Created:", result["key"], summary)
    return result["key"]


def main():
    authorization = auth()
    query = urlencode({"jql": "project = KAN ORDER BY created DESC", "fields": "summary,parent", "maxResults": 100})
    _, result = request("/search/jql?" + query, authorization)
    existing = {item["fields"]["summary"]: item["key"] for item in result["issues"]}
    title = "Загрузка и разбор одной PDF-выписки ВТБ"
    if title in existing:
        parent = existing[title]
        print("Existing:", parent, title)
    else:
        parent = create(authorization, title, [
            "Как пользователь, я загружаю одну PDF-выписку ВТБ через локальный веб-интерфейс и вижу извлечённые операции и результат сверки итогов.",
            "Область первой версии: предоставленный текстовый формат PDF ВТБ; сканы/OCR, другие банки, хранение, категории и советы — позже.",
            "Критерий 1: выбираю PDF и запускаю импорт; вижу таблицу операций с датами, суммой, приходом, расходом, описанием, контрагентом при наличии и номером страницы.",
            "Критерий 2: извлекаются все операции со всех страниц; многострочные описания прикреплены к правильным операциям.",
            "Критерий 3: суммы прихода и расхода равны итогам выписки, начальный баланс + приход − расход = конечный баланс; расхождение показано как ошибка проверки.",
            "Критерий 4: корректно разбираются суммы с копейками и запись 0 RUB, направления операций сохранены.",
            "Критерий 5: неподдерживаемый тип, повреждённый PDF и PDF без текстового слоя дают понятную ошибку.",
            "Критерий 6: автоматические тесты используют искусственные данные; реальный образец проверяется только локально, без публикации данных и файла.",
        ], "10008")
    tasks = [
        ("Парсер PDF-выписки ВТБ", [
            "Реализовать извлечение структурированных операций и контрольных итогов из согласованного текстового PDF ВТБ.",
            "Сохранить номер страницы, корректно связать многострочные описания, обработать копейки и 0 RUB.",
            "Проверить баланс и суммы; при расхождении вернуть диагностируемую ошибку. Тесты — на искусственных данных.",
        ]),
        ("Локальный веб-интерфейс загрузки выписки", [
            "Реализовать загрузку одного PDF, таблицу извлечённых операций и вывод результата проверки итогов.",
            "Понятно отображать ошибки типа файла, повреждения и отсутствия текстового слоя.",
            "Не сохранять выписку постоянно и не отправлять её во внешние сервисы.",
        ]),
        ("Независимая проверка импорта PDF", [
            "Codex CLI проверяет критерии приёмки и автоматические тесты на искусственных данных.",
            "Локально проверить предоставленный образец; в Jira записать только результат проверки без персональных и банковских данных.",
        ]),
    ]
    for summary, lines in tasks:
        if summary in existing:
            print("Existing:", existing[summary], summary)
        else:
            create(authorization, summary, lines, "10007", parent)


if __name__ == "__main__":
    main()
