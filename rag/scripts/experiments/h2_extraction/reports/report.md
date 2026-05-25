# H2 — извлечение текста: результаты

Корпус: 60 материалов (pdf+docx+txt).

## Сводные метрики

- success_rate: **1.000** (порог ≥ 0.9)
- preservation_rate: **0.954** (порог ≥ 0.85)
- H₀ отвергается: **ДА**

## Per-format

| Формат | n | success_rate | preservation_rate |
|---|---|---|---|
| pdf | 20 | 1.0 | 0.9458 |
| docx | 20 | 1.0 | 0.9875 |
| txt | 20 | 1.0 | 0.93 |

## Материалы с проблемами

| material_id | format | attr_score | error_reason |
|---|---|---|---|
| real_01 | pdf | 0.6667 | missing_attrs:object_name |
| real_02 | pdf | 0.75 | missing_attrs:object_name |
| real_03 | pdf | 0.75 | missing_attrs:object_name |
| real_04 | pdf | 0.75 | missing_attrs:object_name |
| real_26 | txt | 0.5 | missing_attrs:object_name |
| real_39 | txt | 0.6 | missing_attrs:object_name,phone |
| real_40 | txt | 0.75 | missing_attrs:object_name |
| real_48 | docx | 0.75 | missing_attrs:object_name |
| real_54 | txt | 0.75 | missing_attrs:object_name |