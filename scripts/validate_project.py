#!/usr/bin/env python3
"""Perform lightweight offline validation of generated project assets."""

from __future__ import annotations

import json
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    yaml_files = sorted((ROOT / "deploy").rglob("*.yaml"))
    document_count = 0
    for path in yaml_files:
        with path.open(encoding="utf-8") as stream:
            documents = [item for item in yaml.safe_load_all(stream) if item is not None]
        if not documents:
            raise ValueError(f"No YAML documents in {path}")
        is_helm_values = ROOT / "deploy" / "helm" in path.parents
        for document in documents:
            if not isinstance(document, dict):
                raise ValueError(f"Invalid YAML mapping in {path}")
            if not is_helm_values and ("apiVersion" not in document or "kind" not in document):
                raise ValueError(f"Invalid Kubernetes document in {path}")
        document_count += len(documents)

    json_files = sorted((ROOT / "deploy").rglob("*.json"))
    for path in json_files:
        json.loads(path.read_text(encoding="utf-8"))

    quality_path = ROOT / "artifacts" / "quality" / "synthetic.json"
    quality = json.loads(quality_path.read_text(encoding="utf-8"))
    if not quality.get("passed"):
        raise ValueError("Synthetic quality gate did not pass")

    print(f"Validated {len(yaml_files)} YAML files ({document_count} documents)")
    print(f"Validated {len(json_files)} JSON files")
    print("Synthetic quality gate: PASS")


if __name__ == "__main__":
    main()
