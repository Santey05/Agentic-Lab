"""Проверка доступов к API Jira и GitHub без вывода учётных данных."""

import base64
import json
import sys
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.request import HTTPRedirectHandler, Request, build_opener

sys.stdout.reconfigure(encoding="utf-8")
ROOT = Path(__file__).resolve().parent.parent
SECRETS = ROOT / "secrets" / ".env"
JIRA = "https://santey05.atlassian.net"
GITHUB = "https://api.github.com"
REPO = "Santey05/Agentic-Lab"


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, request, fp, code, msg, headers, newurl):
        return None


def credentials():
    values = {}
    for line in SECRETS.read_text(encoding="utf-8-sig").splitlines():
        line = line.strip()
        if line and not line.startswith("#") and "=" in line:
            key, value = line.split("=", 1)
            values[key.strip()] = value.strip()
    needed = ("JIRA_EMAIL", "JIRA_API_TOKEN", "GITHUB_TOKEN")
    missing = [key for key in needed if not values.get(key)]
    if missing:
        raise ValueError("Не заполнены: " + ", ".join(missing))
    return values


def get_json(url, authorization, github=False):
    headers = {"Accept": "application/json", "Authorization": authorization}
    if github:
        headers.update({"User-Agent": "Agentic-Lab", "X-GitHub-Api-Version": "2022-11-28"})
    request = Request(url, headers=headers)
    try:
        with build_opener(NoRedirect()).open(request, timeout=15) as response:
            return response.status, json.load(response)
    except HTTPError as error:
        return error.code, None
    except URLError:
        return None, None


def main():
    try:
        values = credentials()
    except (OSError, ValueError) as error:
        print(error)
        return 2

    pair = f"{values['JIRA_EMAIL']}:{values['JIRA_API_TOKEN']}".encode("utf-8")
    jira_auth = "Basic " + base64.b64encode(pair).decode("ascii")
    github_auth = "Bearer " + values["GITHUB_TOKEN"]

    jira_user_status, _ = get_json(JIRA + "/rest/api/3/myself", jira_auth)
    jira_project_status, project = get_json(JIRA + "/rest/api/3/project/KAN", jira_auth)
    github_status, repo = get_json(GITHUB + "/repos/" + REPO, github_auth, github=True)

    print("Jira account:", jira_user_status)
    print("Jira project KAN:", jira_project_status, "key verified:", bool(project and project.get("key") == "KAN"))
    print("GitHub repository:", github_status, "name verified:", bool(repo and repo.get("full_name") == REPO))
    return 0 if jira_user_status == jira_project_status == github_status == 200 else 1


if __name__ == "__main__":
    sys.exit(main())

