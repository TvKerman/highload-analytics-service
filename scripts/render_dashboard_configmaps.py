#!/usr/bin/env python3
"""Validate Grafana JSON dashboards and render labeled ConfigMaps."""

from __future__ import annotations

import json
from pathlib import Path
import textwrap

ROOT = Path(__file__).resolve().parents[1]
MONITORING = ROOT / "deploy" / "monitoring"
OUTPUT = MONITORING / "grafana-dashboards.yaml"


def main() -> None:
    documents: list[str] = []
    for source in sorted(MONITORING.glob("grafana-dashboard-*.json")):
        dashboard = json.loads(source.read_text(encoding="utf-8"))
        if not dashboard.get("uid") or not dashboard.get("panels"):
            raise ValueError(f"Dashboard has no UID or panels: {source}")
        rendered_json = json.dumps(dashboard, ensure_ascii=False, indent=2)
        document = f"""apiVersion: v1
kind: ConfigMap
metadata:
  name: {dashboard['uid']}
  namespace: highload
  labels:
    grafana_dashboard: "1"
    app.kubernetes.io/part-of: highload-analytics
data:
  {source.name}: |-
{textwrap.indent(rendered_json, '    ')}
"""
        documents.append(document)
    OUTPUT.write_text("---\n".join(documents), encoding="utf-8")
    print(f"Rendered {len(documents)} dashboards to {OUTPUT}")


if __name__ == "__main__":
    main()
