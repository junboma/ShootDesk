# Triage labels

| Canonical role | GitHub label | Meaning |
| --- | --- | --- |
| `needs-triage` | `needs-triage` | 维护者尚需评估 |
| `needs-info` | `needs-info` | 等待报告者补充信息 |
| `ready-for-agent` | `ready-for-agent` | 信息充分，可交给代理实现 |
| `ready-for-human` | `ready-for-human` | 需要人工实现或决策 |
| `wontfix` | `wontfix` | 不予处理 |

These are workflow states. Existing labels such as `bug`, `enhancement`, and `documentation` remain available for issue type and are not replaced. Preserve the existing `wontfix` label and create only the four missing state labels.

When a skill names a canonical role, use the exact corresponding GitHub label. Apply labels to `junboma/ShootDesk` explicitly with `--repo`.
