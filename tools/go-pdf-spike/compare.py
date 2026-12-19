"""Independent local extraction comparison. Prints counts/booleans, never bank text.

Usage: python compare.py go.json reference.json
reference.json is a list of page strings from pypdf layout extraction.
This is an experiment, not a reusable bank-statement parser.
"""

import json
import re
import sys
from collections import Counter
from decimal import Decimal
from pathlib import Path


DATE = r"\d{2}\.\d{2}\.\d{4}"
MONEY = r"(-?\d+(?:\.\d{2})?)\s+RUB"
RECORD = re.compile(r"^\s*(" + DATE + r")\s+(" + DATE + r")\s+" + r"\s+".join([MONEY] * 3))


def cents(value):
    return int(Decimal(value) * 100)


def text_chars(text):
    return Counter(c for c in text if not c.isspace())


def records(lines):
    return [m.groups() for line in lines if (m := RECORD.match(line))]


def compare(go_path, reference_path):
    pages = json.loads(Path(go_path).read_text(encoding="utf-8-sig"))
    reference = json.loads(Path(reference_path).read_text(encoding="utf-8-sig"))
    go_lines = [[" ".join(t["text"] for t in row["tokens"]) for row in page["rows"]] for page in pages]
    go_records = [records(lines) for lines in go_lines]
    ref_records = [records(text.splitlines()) for text in reference]
    same_page_count = len(pages) == len(reference)
    char_matches = sum(text_chars("".join(lines)) == text_chars(text) for lines, text in zip(go_lines, reference))
    row_matches = sum(a == b and bool(a) for a, b in zip(go_records, ref_records))
    all_records = [record for page in go_records for record in page]
    first = "\n".join(go_lines[0])
    opening = re.search(r"Баланс на начало периода\s+" + MONEY + r"\s+Поступления\s+" + MONEY, first)
    closing = re.search(r"Баланс на конец периода\s+" + MONEY + r"\s+Расходные операции\s+" + MONEY, first)
    totals_found = opening is not None and closing is not None
    income = sum(cents(row[3]) for row in all_records)
    expense = sum(cents(row[4]) for row in all_records)
    valid_directions = all(cents(row[3]) >= 0 and cents(row[4]) <= 0 for row in all_records)
    totals_match = bool(totals_found and income == cents(opening[2]) and -expense == cents(closing[2]))
    balance_match = bool(totals_found and cents(opening[1]) + income + expense == cents(closing[1]))
    replacement_count = sum(line.count("\ufffd") for lines in go_lines for line in lines)
    report = {
        "pages": len(pages),
        "same_page_count": same_page_count,
        "pages_with_equal_nonwhitespace_character_counts": char_matches,
        "pages_with_identical_ordered_dates_and_money_columns": row_matches,
        "operation_rows": len(all_records),
        "reference_operation_rows": sum(map(len, ref_records)),
        "replacement_characters": replacement_count,
        "zero_money_cells": sum(cents(v) == 0 for row in all_records for v in row[2:]),
        "nonzero_kopeck_cells": sum(cents(v) % 100 != 0 for row in all_records for v in row[2:]),
        "directions_valid": valid_directions,
        "header_totals_found": totals_found,
        "income_and_expense_totals_match": totals_match,
        "balance_equation_matches": balance_match,
        "description_to_operation_binding_verified": False,
    }
    report["extraction_checks_pass"] = bool(same_page_count and pages and char_matches == len(pages)
        and row_matches == len(pages) and replacement_count == 0 and totals_match and balance_match and valid_directions)
    return report


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("usage: compare.py go.json reference.json")
    result = compare(sys.argv[1], sys.argv[2])
    print(json.dumps(result, indent=2))
    raise SystemExit(0 if result["extraction_checks_pass"] else 1)
